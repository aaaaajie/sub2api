//go:build integration

package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func TestSecAITransferPostgres(t *testing.T) {
	dsn := os.Getenv("SECAI_TRANSFER_TEST_DSN")
	if dsn == "" {
		t.Skip("set SECAI_TRANSFER_TEST_DSN to a disposable PostgreSQL database")
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		var err error
		dsn, err = pq.ParseURL(dsn)
		require.NoError(t, err)
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	defer base.Close()
	schema := pq.QuoteIdentifier(fmt.Sprintf("secai_transfer_test_%d", time.Now().UnixNano()))
	_, err = base.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	defer func() {
		_, err := base.Exec("DROP SCHEMA " + schema + " CASCADE")
		require.NoError(t, err)
	}()
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	defer db.Close()
	_, err = db.Exec(`
		CREATE TABLE users (id BIGINT PRIMARY KEY, email TEXT, status TEXT, deleted_at TIMESTAMPTZ,
			balance NUMERIC(20,8) NOT NULL DEFAULT 0, total_recharged NUMERIC(20,8) NOT NULL DEFAULT 0, updated_at TIMESTAMPTZ);
		INSERT INTO users (id,email,status) VALUES
          (1,'test_user@example.invalid','active'),(2,'two@example.invalid','active'),(3,'off@example.invalid','disabled');
		CREATE TABLE redeem_codes (code VARCHAR(32) PRIMARY KEY, type TEXT, value NUMERIC(20,8),
			status TEXT, used_by BIGINT, used_at TIMESTAMPTZ, notes TEXT, CHECK(used_by <> 2))`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("258_secai_balance_transfers.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	ctx := context.Background()
	svc := &adminServiceImpl{entClient: dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))}
	for _, tc := range []struct {
		id    int64
		email string
		want  bool
	}{
		{1, "TEST_user@example.invalid", true},
		{1, "test%er@example.invalid", false},
		{1, "two@example.invalid", false},
		{3, "off@example.invalid", false},
		{4, "absent@example.invalid", false},
	} {
		matched, err := svc.MatchSecAIRecipient(ctx, tc.id, tc.email)
		require.NoError(t, err)
		require.Equal(t, tc.want, matched)
	}
	transfer := SecAITransfer{TransferID: strings.Repeat("a", 32), UserID: 1, AmountUSD: "123456789012.12345678"}
	for _, invalid := range []string{"-1.00000000", "0.00000000", "0.000000001", "1e2", "NaN", "1000000000000.00000000"} {
		bad := transfer
		bad.AmountUSD = invalid
		require.Error(t, svc.CreditSecAITransfer(ctx, bad))
	}

	// A rejected user and a failed history insert must roll back the receipt too.
	for _, id := range []int64{2, 3, 4} {
		bad := transfer
		bad.UserID = id
		require.Error(t, svc.CreditSecAITransfer(ctx, bad))
	}
	results := make(chan error, 8)
	for range cap(results) {
		go func() { results <- svc.CreditSecAITransfer(ctx, transfer) }()
	}
	for range cap(results) {
		require.NoError(t, <-results)
	}
	changed := transfer
	changed.AmountUSD = "123456789012.12345679"
	require.ErrorIs(t, svc.CreditSecAITransfer(ctx, changed), ErrSecAITransferConflict)
	changed = transfer
	changed.UserID = 2
	require.ErrorIs(t, svc.CreditSecAITransfer(ctx, changed), ErrSecAITransferConflict)
	_, err = db.Exec("UPDATE users SET deleted_at=NOW() WHERE id=1")
	require.NoError(t, err)
	matched, err := svc.MatchSecAIRecipient(ctx, 1, "test_user@example.invalid")
	require.NoError(t, err)
	require.False(t, matched)
	require.NoError(t, svc.CreditSecAITransfer(ctx, transfer))
	changed = transfer
	changed.TransferID = strings.Repeat("b", 32)
	require.ErrorIs(t, svc.CreditSecAITransfer(ctx, changed), ErrUserNotFound)

	var balance, total, history string
	var receipts, entries int
	require.NoError(t, db.QueryRow(`
		SELECT sum(balance)::text, sum(total_recharged)::text,
			(SELECT count(*) FROM secai_balance_transfers), (SELECT count(*) FROM redeem_codes),
			(SELECT value::text FROM redeem_codes WHERE type='admin_balance' AND status='used' AND used_by=1)
		FROM users`).Scan(&balance, &total, &receipts, &entries, &history))
	require.Equal(t, 1, receipts)
	require.Equal(t, 1, entries)
	require.Equal(t, transfer.AmountUSD, balance)
	require.Equal(t, transfer.AmountUSD, total)
	require.Equal(t, transfer.AmountUSD, history)
}
