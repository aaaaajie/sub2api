//go:build integration

package service

import (
	"bufio"
	"context"
	"database/sql"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/google/uuid"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestAdminUserMailPostgresReusesSessionAndPausesAfterAuthenticationFailure(t *testing.T) {
	db := setupUserMailPostgres(t)
	db.SetMaxOpenConns(1)
	smtp := startUserMailSMTP(t)
	settings := &userMailSMTPSettings{values: map[string]string{
		SettingKeySMTPHost:     "127.0.0.1",
		SettingKeySMTPPort:     strconv.Itoa(smtp.listener.Addr().(*net.TCPAddr).Port),
		SettingKeySMTPUsername: "sender@example.test",
		SettingKeySMTPPassword: "test-mail-password",
		SettingKeySMTPFrom:     "sender@example.test",
	}}
	ctx := t.Context()
	addresses := []string{
		"first@example.test", "second@example.test", "uncertain@example.test",
		"fourth@example.test", "other-job@example.test",
	}
	var recipients []AdminUserMailRecipient
	for i, address := range addresses {
		id := int64(i + 1)
		_, err := db.ExecContext(ctx, `INSERT INTO users (id,email) VALUES ($1,$2)`, id, address)
		require.NoError(t, err)
		recipients = append(recipients, AdminUserMailRecipient{UserID: id, Email: address})
	}

	firstID, nextID := uuid.New(), uuid.New()
	seed := &AdminUserMailService{db: db}
	require.NoError(t, seed.insertJob(ctx, 99, firstID, "First job", "<p>First body</p>", false, recipients[:4]))
	require.NoError(t, seed.insertJob(ctx, 99, nextID, "Next job", "<p>Next body</p>", false, recipients[4:]))
	_, err := db.ExecContext(ctx, `UPDATE admin_user_mail_jobs SET created_at = now() - interval '1 second' WHERE id = $1`, firstID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO settings (key,value,updated_at) VALUES ($1,'stopped-worker',now()-interval '4 minutes')`, adminUserMailLeaseKey)
	require.NoError(t, err)

	start := func() *AdminUserMailService {
		worker := ProvideAdminUserMailService(db, nil, NewEmailService(settings, nil), nil)
		t.Cleanup(func() {
			stopCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			require.NoError(t, worker.Stop(stopCtx))
		})
		return worker
	}
	worker := start()
	peer := start()
	require.Eventually(t, func() bool {
		state, err := worker.QueueStatus(ctx)
		return err == nil && state.Paused
	}, 12*time.Second, 50*time.Millisecond)

	first, err := worker.Get(ctx, firstID)
	require.NoError(t, err)
	require.Equal(t, []string{"accepted", "accepted", "pending", "pending"}, userMailStatuses(first))
	next, err := worker.Get(ctx, nextID)
	require.NoError(t, err)
	require.Equal(t, []string{"pending"}, userMailStatuses(next))
	var noLease bool
	require.NoError(t, db.QueryRowContext(ctx, `SELECT started_at IS NULL
		FROM admin_user_mail_recipients WHERE job_id=$1 AND user_id=3`, firstID).Scan(&noLease))
	require.True(t, noLease, "authentication failure must release the recipient's sending lease")
	require.EqualValues(t, 2, smtp.authCount.Load(), "one AUTH sent the first two messages, and the next AUTH returned 535")
	require.Equal(t, addresses[:2], smtp.submittedAddresses())

	stopCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	require.NoError(t, worker.Stop(stopCtx))
	require.NoError(t, peer.Stop(stopCtx))
	cancel()
	worker = start()
	paused, err := worker.QueueStatus(ctx)
	require.NoError(t, err)
	require.True(t, paused.Paused)
	require.Never(t, func() bool { return smtp.authCount.Load() != 2 }, 2250*time.Millisecond, 50*time.Millisecond)
	paused, err = worker.Resume(ctx)
	require.Error(t, err)
	require.True(t, paused.Paused)
	require.Equal(t, addresses[:2], smtp.submittedAddresses())

	smtp.allowReconnect.Store(true)
	resumed, err := worker.Resume(ctx)
	require.NoError(t, err)
	require.False(t, resumed.Paused)
	require.Eventually(t, func() bool {
		first, err := worker.Get(ctx, firstID)
		if err != nil {
			return false
		}
		next, err := worker.Get(ctx, nextID)
		return err == nil && first.Pending == 0 && next.Pending == 0
	}, 12*time.Second, 50*time.Millisecond)
	first, err = worker.Get(ctx, firstID)
	require.NoError(t, err)
	require.Equal(t, []string{"accepted", "accepted", "uncertain", "accepted"}, userMailStatuses(first))
	require.Equal(t, "smtp_confirmation", first.Recipients[2].Reason)
	next, err = worker.Get(ctx, nextID)
	require.NoError(t, err)
	require.Equal(t, []string{"accepted"}, userMailStatuses(next))

	submissions := smtp.submissions()
	require.Len(t, submissions, len(addresses))
	for i, submission := range submissions {
		require.Equal(t, addresses[i], submission.recipient)
		require.Contains(t, submission.body, "To: <"+submission.recipient+">\r\n")
		for _, other := range addresses {
			if other != submission.recipient {
				require.NotContains(t, submission.body, other)
			}
		}
	}
}

func TestAdminUserMailPostgresRetriesOnlyFailedRecipientsInSelectedJob(t *testing.T) {
	db := setupUserMailPostgres(t)
	ctx := t.Context()
	service := &AdminUserMailService{db: db}
	jobID, otherID := uuid.New(), uuid.New()
	initial := []string{"accepted", "failed", "uncertain", "skipped", "pending", "sending", "failed"}
	recipients := make([]AdminUserMailRecipient, 0, len(initial))
	for i := range initial {
		id := int64(i + 1)
		recipients = append(recipients, AdminUserMailRecipient{UserID: id, Email: fmt.Sprintf("user%d@example.test", id)})
	}
	require.NoError(t, service.insertJob(ctx, 99, jobID, "Selected job", "<p>First</p>", false, recipients))
	require.NoError(t, service.insertJob(ctx, 99, otherID, "Other job", "<p>Second</p>", false, recipients[:1]))
	for i, status := range initial {
		_, err := db.ExecContext(ctx, `UPDATE admin_user_mail_recipients
			SET status = $3, started_at = now(), reason = 'previous_outcome' WHERE job_id = $1 AND user_id = $2`,
			jobID, recipients[i].UserID, status)
		require.NoError(t, err)
	}
	_, err := db.ExecContext(ctx, `UPDATE admin_user_mail_recipients SET status = 'failed' WHERE job_id = $1`, otherID)
	require.NoError(t, err)
	_, err = db.ExecContext(ctx, `INSERT INTO settings (key,value) VALUES ($1,'535')`, adminUserMailPauseKey)
	require.NoError(t, err)

	job, err := service.RetryFailed(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, []string{"accepted", "pending", "uncertain", "skipped", "pending", "sending", "pending"}, userMailStatuses(job))
	require.Zero(t, job.Failed)
	require.EqualValues(t, 4, job.Pending)
	require.Empty(t, job.Recipients[1].Reason)
	require.Equal(t, "previous_outcome", job.Recipients[2].Reason)
	var resetCount int
	require.NoError(t, db.QueryRowContext(ctx, `SELECT count(*) FROM admin_user_mail_recipients
		WHERE job_id = $1 AND started_at IS NULL`, jobID).Scan(&resetCount))
	require.Equal(t, 2, resetCount)

	repeated, err := service.RetryFailed(ctx, jobID)
	require.NoError(t, err)
	require.Equal(t, job, repeated)
	other, err := service.Get(ctx, otherID)
	require.NoError(t, err)
	require.Equal(t, []string{"failed"}, userMailStatuses(other))
	attempt, err := service.claim(ctx)
	require.NoError(t, err)
	require.Nil(t, attempt, "paused queue must leave retried recipients pending")
}

func userMailStatuses(detail AdminUserMailJobDetail) []string {
	statuses := make([]string, len(detail.Recipients))
	for i, recipient := range detail.Recipients {
		statuses[i] = recipient.Status
	}
	return statuses
}

func setupUserMailPostgres(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("ADMIN_USER_MAIL_TEST_DSN")
	if dsn == "" {
		t.Skip("ADMIN_USER_MAIL_TEST_DSN must point to an isolated PostgreSQL test database")
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		var err error
		dsn, err = pq.ParseURL(dsn)
		require.NoError(t, err)
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = base.Close() })
	schema := fmt.Sprintf("admin_user_mail_test_%d", time.Now().UnixNano())
	_, err = base.ExecContext(t.Context(), "CREATE SCHEMA "+pq.QuoteIdentifier(schema))
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec("DROP SCHEMA " + pq.QuoteIdentifier(schema) + " CASCADE") })
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.ExecContext(t.Context(), `
		CREATE TABLE users (id bigint PRIMARY KEY, email text NOT NULL, deleted_at timestamptz);
		CREATE TABLE settings (key text PRIMARY KEY, value text NOT NULL, updated_at timestamptz NOT NULL DEFAULT now())`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("253_secai_admin_user_mail.sql")
	require.NoError(t, err)
	_, err = db.ExecContext(t.Context(), string(migration))
	require.NoError(t, err)
	return db
}

type userMailSMTPSettings struct {
	SettingRepository
	values map[string]string
}

func (s *userMailSMTPSettings) GetMultiple(context.Context, []string) (map[string]string, error) {
	return s.values, nil
}

type userMailSubmission struct {
	recipient string
	body      string
}

type userMailSMTP struct {
	listener       net.Listener
	authCount      atomic.Int64
	allowReconnect atomic.Bool
	mu             sync.Mutex
	received       []userMailSubmission
}

func startUserMailSMTP(t *testing.T) *userMailSMTP {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &userMailSMTP{listener: listener}
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		for {
			conn, err := listener.Accept()
			if err != nil {
				return
			}
			go server.serve(conn)
		}
	}()
	return server
}

func (s *userMailSMTP) submittedAddresses() []string {
	submissions := s.submissions()
	addresses := make([]string, 0, len(submissions))
	for _, submission := range submissions {
		addresses = append(addresses, submission.recipient)
	}
	return addresses
}

func (s *userMailSMTP) submissions() []userMailSubmission {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]userMailSubmission(nil), s.received...)
}

func (s *userMailSMTP) serve(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(20 * time.Second))
	reader := bufio.NewReader(conn)
	reply := func(line string) bool {
		_, err := fmt.Fprint(conn, line+"\r\n")
		return err == nil
	}
	if !reply("220 fake.test ESMTP ready") {
		return
	}
	var recipient string
	var authenticated bool
	for {
		line, err := reader.ReadString('\n')
		if err != nil {
			return
		}
		command := strings.TrimSpace(line)
		var ok bool
		switch {
		case strings.HasPrefix(command, "EHLO "):
			ok = reply("250-fake.test\r\n250 AUTH PLAIN")
		case strings.HasPrefix(command, "AUTH PLAIN "):
			attempt := s.authCount.Add(1)
			if attempt > 1 && !s.allowReconnect.Load() {
				ok = reply("535 5.7.8 authentication rejected")
			} else {
				authenticated = true
				ok = reply("235 2.7.0 authentication successful")
			}
		case strings.HasPrefix(command, "MAIL FROM:") && authenticated:
			recipient = ""
			ok = reply("250 sender accepted")
		case strings.HasPrefix(command, "RCPT TO:<") && recipient == "" && authenticated:
			recipient = strings.TrimSuffix(strings.TrimPrefix(command, "RCPT TO:<"), ">")
			ok = reply("250 recipient accepted")
		case command == "DATA" && recipient != "":
			if !reply("354 go ahead") {
				return
			}
			var body strings.Builder
			for {
				line, err := reader.ReadString('\n')
				if err != nil {
					return
				}
				if line == ".\r\n" {
					break
				}
				body.WriteString(line)
			}
			s.mu.Lock()
			s.received = append(s.received, userMailSubmission{recipient, body.String()})
			count := len(s.received)
			s.mu.Unlock()
			if recipient == "uncertain@example.test" {
				return // SMTP acceptance is unknown when the final reply is lost.
			}
			ok = reply("250 message accepted")
			if count == 2 {
				return // Force the worker to open a new SMTP session.
			}
		case command == "RSET", command == "NOOP":
			ok = reply("250 ok")
		case command == "QUIT":
			reply("221 goodbye")
			return
		default:
			ok = reply("500 unexpected SMTP command")
		}
		if !ok {
			return
		}
	}
}
