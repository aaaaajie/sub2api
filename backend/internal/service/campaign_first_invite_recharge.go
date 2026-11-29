package service

import (
	"context"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/ent/paymentorder"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/shopspring/decimal"
)

const (
	CampaignTypeFirstInviteRecharge = "first_invite_recharge"
	firstInviteRechargeWindow       = 168 * time.Hour
	firstInviteRechargeMinimum      = 1000 // CNY cents
	firstInviteRechargeReward       = 30   // USD cents per person
)

type firstInviteEnrollment struct {
	campaign     Campaign
	registeredAt time.Time
	inviterID    int64
}

// The current registration path is the only writer of inviter_id. The
// invitation relationship therefore supplies the same attribution as rebates.
func lookupFirstInviteEnrollment(ctx context.Context, client *dbent.Client, userID int64) (*firstInviteEnrollment, error) {
	rows, err := client.QueryContext(ctx, `
		SELECT c.id, c.type, c.name, c.starts_at, c.ends_at, c.published_at, c.stopped_at,
		       invitee.created_at, inviter.id
		FROM secai_campaigns AS c
		JOIN users AS invitee ON invitee.id = $2 AND invitee.deleted_at IS NULL
		JOIN user_affiliates AS a ON a.user_id = invitee.id
		JOIN users AS inviter ON inviter.id = a.inviter_id
		    AND inviter.deleted_at IS NULL AND inviter.created_at < invitee.created_at
		WHERE c.type = $1 AND c.published_at IS NOT NULL
		    AND c.starts_at <= invitee.created_at
		    AND LEAST(c.ends_at, COALESCE(c.stopped_at, c.ends_at)) > invitee.created_at
		ORDER BY c.starts_at DESC, c.id DESC LIMIT 1`, CampaignTypeFirstInviteRecharge, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	if !rows.Next() {
		return nil, rows.Err()
	}
	var enrollment firstInviteEnrollment
	dest := append(campaignScanTargets(&enrollment.campaign), &enrollment.registeredAt, &enrollment.inviterID)
	if err := rows.Scan(dest...); err != nil {
		return nil, err
	}
	return &enrollment, rows.Close()
}

func firstConfirmedRechargeID(ctx context.Context, client *dbent.Client, userID int64) (int64, error) {
	id, err := client.PaymentOrder.Query().Where(
		paymentorder.UserIDEQ(userID),
		paymentorder.OrderTypeEQ(payment.OrderTypeBalance),
		paymentorder.PaidAtNotNil(),
	).Order(paymentorder.ByPaidAt(), paymentorder.ByID()).FirstID(ctx)
	if dbent.IsNotFound(err) {
		return 0, nil
	}
	return id, err
}

func isFirstInviteRechargePayment(order *dbent.PaymentOrder, registeredAt time.Time) bool {
	return order != nil && order.OrderType == payment.OrderTypeBalance &&
		order.PaidAt != nil && !order.PaidAt.Before(registeredAt) &&
		order.PaidAt.Before(registeredAt.Add(firstInviteRechargeWindow)) &&
		PaymentOrderCurrency(order) == "CNY" && isValidProviderAmount(order.PayAmount) &&
		decimal.NewFromFloat(order.PayAmount).GreaterThanOrEqual(decimal.New(firstInviteRechargeMinimum, -2))
}

func firstInviteRechargeAward(ctx context.Context, client *dbent.Client, order *dbent.PaymentOrder) (*campaignAward, error) {
	enrollment, err := lookupFirstInviteEnrollment(ctx, client, order.UserID)
	if err != nil || enrollment == nil {
		return nil, err
	}
	if !isFirstInviteRechargePayment(order, enrollment.registeredAt) {
		return nil, nil
	}
	firstOrderID, err := firstConfirmedRechargeID(ctx, client, order.UserID)
	if err != nil || firstOrderID != order.ID {
		return nil, err
	}
	return &campaignAward{
		campaignID: enrollment.campaign.ID,
		subjectID:  order.UserID,
		recipients: []campaignRecipient{
			{userID: enrollment.inviterID, role: "inviter", amountCents: firstInviteRechargeReward},
			{userID: order.UserID, role: "invitee", amountCents: firstInviteRechargeReward},
		},
	}, nil
}

func shouldRecoverFirstInviteRecharge(order *dbent.PaymentOrder, gatewayRefundAmount float64) bool {
	return order != nil && order.OrderType == payment.OrderTypeBalance &&
		PaymentOrderCurrency(order) == "CNY" && isValidProviderAmount(order.PayAmount) &&
		isValidProviderAmount(gatewayRefundAmount) &&
		decimal.NewFromFloat(order.PayAmount).Sub(decimal.NewFromFloat(gatewayRefundAmount)).
			LessThan(decimal.New(firstInviteRechargeMinimum, -2))
}
