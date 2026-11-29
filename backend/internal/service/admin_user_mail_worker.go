package service

import (
	"context"
	"errors"
	"log/slog"
	"net/textproto"
	"time"

	"github.com/google/uuid"
)

func (s *AdminUserMailService) run(ctx context.Context) {
	defer close(s.done)
	ticker := time.NewTicker(2 * time.Second)
	defer ticker.Stop()

	owner := uuid.NewString()
	var session *smtpSession
	var sessionJobID uuid.UUID
	var ownsLease bool
	var pendingPause *adminUserMailAttempt
	releaseQueue := func() {
		closeAdminMailSession(&session)
		if ownsLease {
			s.releaseMailLease(owner)
			ownsLease = false
		}
	}
	defer releaseQueue()

	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			leaseCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			acquired, err := s.acquireMailLease(leaseCtx, owner, pendingPause != nil)
			cancel()
			if err != nil && ctx.Err() == nil {
				slog.Warn("admin user email delivery lease failed", "error", err)
			}
			if !acquired {
				releaseQueue()
				continue
			}
			ownsLease = true

			if pendingPause == nil {
				lookup, cancel := context.WithTimeout(ctx, 10*time.Second)
				attempt, err := s.claim(lookup)
				cancel()
				if err != nil && ctx.Err() == nil {
					slog.Warn("admin user email claim failed", "error", err)
				}
				if err != nil || attempt == nil {
					releaseQueue()
					continue
				}
				if sessionJobID != attempt.JobID {
					closeAdminMailSession(&session)
					sessionJobID = attempt.JobID
				}
				if s.deliver(ctx, *attempt, &session) {
					pendingPause = attempt
				}
				ticker.Reset(2 * time.Second)
			}

			// If persisting the pause fails, this worker retries only the
			// database write. It does not claim mail or authenticate again.
			if pendingPause != nil {
				if err := s.pauseAfterSMTPAuthRejection(ctx, *pendingPause); err != nil {
					slog.Error("admin user email queue pause persistence failed", "error", err)
					continue
				}
				pendingPause = nil
				releaseQueue()
				slog.Warn("admin user email queue paused after SMTP authentication was rejected")
			}
		}
	}
}

func closeAdminMailSession(session **smtpSession) {
	if *session != nil {
		(*session).close()
		*session = nil
	}
}

// deliver reports whether the queue must be paused before any more mail is claimed.
func (s *AdminUserMailService) deliver(ctx context.Context, attempt adminUserMailAttempt, session **smtpSession) bool {
	lookup, cancel := context.WithTimeout(ctx, 10*time.Second)
	var current bool
	err := s.db.QueryRowContext(lookup, `SELECT EXISTS(
		SELECT 1 FROM users WHERE id = $1 AND deleted_at IS NULL AND btrim(email) = $2
	)`, attempt.UserID, attempt.Email).Scan(&current)
	cancel()
	status, reason := "accepted", ""
	switch {
	case ctx.Err() != nil:
		status = "pending"
	case err != nil:
		status, reason = "failed", "recipient_lookup"
	case !current:
		status, reason = "skipped", "recipient_changed"
	default:
		err := s.sendWithReconnect(ctx, attempt, session)
		if errors.Is(err, errSMTPAuthRejected) {
			return true
		}
		status, reason = adminUserMailDeliveryResult(err)
		if errors.Is(err, context.Canceled) && ctx.Err() != nil {
			status, reason = "pending", ""
		}
	}
	// Record the SMTP outcome even if graceful shutdown has begun.
	update, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if _, err := s.db.ExecContext(update, `UPDATE admin_user_mail_recipients SET status = $4, reason = $5,
		started_at = CASE WHEN $4 = 'pending' THEN NULL ELSE started_at END
		WHERE job_id = $1 AND user_id = $2 AND started_at = $3 AND status = 'sending'`,
		attempt.JobID, attempt.UserID, attempt.Started, status, reason); err != nil {
		slog.Error("admin user email outcome persistence failed", "job_id", attempt.JobID, "user_id", attempt.UserID)
	}
	return false
}

func (s *AdminUserMailService) sendWithReconnect(ctx context.Context, attempt adminUserMailAttempt, session **smtpSession) error {
	for retry := 0; ; retry++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		if *session == nil {
			config, err := s.loadMailSMTPConfig(ctx)
			if err != nil {
				return err
			}
			*session, err = s.email.openSMTPSession(config)
			if err != nil {
				return err
			}
		}
		err := (*session).send(attempt.Email, attempt.Subject, attempt.HTML)
		if err == nil {
			return nil
		}
		closeAdminMailSession(session)
		if !errors.Is(err, errSMTPReconnect) || retry != 0 {
			return err
		}
	}
}

func adminUserMailDeliveryResult(err error) (string, string) {
	if err == nil {
		return "accepted", ""
	}
	if errors.Is(err, errSMTPAcceptanceUnknown) {
		return "uncertain", "smtp_confirmation"
	}
	var smtpError *textproto.Error
	if errors.As(err, &smtpError) {
		return "failed", "smtp_rejected"
	}
	return "failed", "smtp_connection"
}
