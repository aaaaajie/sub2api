package service

import (
	"context"
	"fmt"
	"log/slog"
	"regexp"
	"time"

	"github.com/Wei-Shaw/sub2api/ent/user"
	infraerrors "github.com/Wei-Shaw/sub2api/internal/pkg/errors"
)

// AmountUSD stays in the gateway's fixed-point NUMERIC(20,8) representation
// through validation, storage, arithmetic and the returned receipt.
type SecAITransfer struct {
	TransferID string `json:"transfer_id"`
	UserID     int64  `json:"user_id"`
	AmountUSD  string `json:"amount_usd"`
}

var (
	secaiTransferID          = regexp.MustCompile(`^[0-9a-f]{32}$`)
	secaiUSD                 = regexp.MustCompile(`^(0|[1-9][0-9]{0,11})\.[0-9]{8}$`)
	ErrSecAITransferConflict = infraerrors.Conflict("SECAI_TRANSFER_CONFLICT", "transfer already recorded with different details")
)

// MatchSecAIRecipient returns the same result for a missing, disabled or mismatched account.
func (s *adminServiceImpl) MatchSecAIRecipient(ctx context.Context, userID int64, email string) (bool, error) {
	return s.entClient.User.Query().Where(
		user.IDEQ(userID), user.StatusEQ(StatusActive), user.DeletedAtIsNil(), user.EmailEqualFold(email),
	).Exist(ctx)
}

func (s *adminServiceImpl) CreditSecAITransfer(ctx context.Context, t SecAITransfer) error {
	if !secaiTransferID.MatchString(t.TransferID) || t.UserID <= 0 ||
		!secaiUSD.MatchString(t.AmountUSD) || t.AmountUSD == "0.00000000" {
		return infraerrors.BadRequest("INVALID_SECAI_TRANSFER", "invalid transfer ID, recipient or amount")
	}

	tx, err := s.entClient.Tx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	db := tx.Client()
	insert, err := db.ExecContext(ctx, `
		INSERT INTO secai_balance_transfers (transfer_id, user_id, amount_usd)
		VALUES ($1, $2, $3) ON CONFLICT (transfer_id) DO NOTHING`, t.TransferID, t.UserID, t.AmountUSD)
	if err != nil {
		return fmt.Errorf("record SecAI transfer: %w", err)
	}
	n, err := insert.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		// A separate READ COMMITTED statement sees a concurrent winner after
		// the unique-index wait. Never re-credit, even if the account changed.
		rows, err := db.QueryContext(ctx, `
			SELECT 1 FROM secai_balance_transfers
			WHERE transfer_id=$1 AND user_id=$2 AND amount_usd=$3`, t.TransferID, t.UserID, t.AmountUSD)
		if err != nil {
			return err
		}
		defer rows.Close()
		if rows.Next() {
			return nil
		}
		if err := rows.Err(); err != nil {
			return err
		}
		return ErrSecAITransferConflict
	}

	update, err := db.ExecContext(ctx, `
		UPDATE users SET balance=balance+$1, total_recharged=total_recharged+$1, updated_at=CURRENT_TIMESTAMP
		WHERE id=$2 AND status='active' AND deleted_at IS NULL`, t.AmountUSD, t.UserID)
	if err != nil {
		return fmt.Errorf("credit SecAI transfer: %w", err)
	}
	n, err = update.RowsAffected()
	if err != nil {
		return err
	}
	if n != 1 {
		return ErrUserNotFound
	}

	// The existing balance history stores adjustments as already-used rows.
	// No redeemable voucher, payment fulfillment or affiliate rebate is created.
	historyID, err := GenerateRedeemCode()
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `
		INSERT INTO redeem_codes (code, type, value, status, used_by, used_at, notes)
		VALUES ($1, $2, $3, 'used', $4, CURRENT_TIMESTAMP, $5)`,
		historyID, AdjustmentTypeAdminBalance, t.AmountUSD, t.UserID, "SecAI 余额转入 "+t.TransferID)
	if err != nil {
		return fmt.Errorf("record SecAI balance history: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return err
	}

	cacheCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if s.authCacheInvalidator != nil {
		s.authCacheInvalidator.InvalidateAuthCacheByUserID(cacheCtx, t.UserID)
	}
	if s.billingCacheService != nil {
		if err := s.billingCacheService.InvalidateUserBalance(cacheCtx, t.UserID); err != nil {
			slog.Error("invalidate SecAI recipient balance cache failed", "user_id", t.UserID, "error", err)
		}
	}
	return nil
}
