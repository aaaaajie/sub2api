package service

import (
	"testing"
	"time"

	dbent "github.com/Wei-Shaw/sub2api/ent"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/stretchr/testify/require"
)

func TestFirstInviteRechargeCashAndWindow(t *testing.T) {
	registered := time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name      string
		after     time.Duration
		amount    float64
		currency  string
		orderType string
		eligible  bool
	}{
		{"below threshold", time.Hour, 9.99, "CNY", payment.OrderTypeBalance, false},
		{"at threshold", time.Hour, 10, "CNY", payment.OrderTypeBalance, true},
		{"last instant", firstInviteRechargeWindow - time.Microsecond, 10, "CNY", payment.OrderTypeBalance, true},
		{"deadline", firstInviteRechargeWindow, 10, "CNY", payment.OrderTypeBalance, false},
		{"earlier than signup", -time.Second, 10, "CNY", payment.OrderTypeBalance, false},
		{"other currency", time.Hour, 100, "USD", payment.OrderTypeBalance, false},
		{"subscription order", time.Hour, 100, "CNY", payment.OrderTypeSubscription, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			paid := registered.Add(tc.after)
			order := &dbent.PaymentOrder{
				OrderType: tc.orderType, PayAmount: tc.amount, PaidAt: &paid,
				ProviderSnapshot: map[string]any{"currency": tc.currency},
			}
			require.Equal(t, tc.eligible, isFirstInviteRechargePayment(order, registered))
		})
	}
}

func TestFirstInviteRechargeRecoveryUsesGatewayCurrency(t *testing.T) {
	order := &dbent.PaymentOrder{OrderType: payment.OrderTypeBalance, PayAmount: 15}
	require.False(t, shouldRecoverFirstInviteRecharge(order, 5))
	require.True(t, shouldRecoverFirstInviteRecharge(order, 5.01))
	require.True(t, shouldRecoverFirstInviteRecharge(order, 15))
	order.ProviderSnapshot = map[string]any{"currency": "USD"}
	require.False(t, shouldRecoverFirstInviteRecharge(order, 5.01))
}
