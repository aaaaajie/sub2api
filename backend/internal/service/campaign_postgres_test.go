//go:build integration

package service

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"entgo.io/ent/dialect"
	entsql "entgo.io/ent/dialect/sql"
	"entgo.io/ent/dialect/sql/schema"
	dbent "github.com/Wei-Shaw/sub2api/ent"
	entmigrate "github.com/Wei-Shaw/sub2api/ent/migrate"
	"github.com/Wei-Shaw/sub2api/internal/payment"
	"github.com/Wei-Shaw/sub2api/migrations"
	"github.com/lib/pq"
	"github.com/stretchr/testify/require"
)

func setupCampaignPostgres(t *testing.T) (*sql.DB, *dbent.Client) {
	t.Helper()
	dsn := os.Getenv("CAMPAIGN_TEST_DSN")
	if dsn == "" {
		t.Skip("CAMPAIGN_TEST_DSN must point to an isolated PostgreSQL test database")
	}
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		var err error
		dsn, err = pq.ParseURL(dsn)
		require.NoError(t, err)
	}
	base, err := sql.Open("postgres", dsn)
	require.NoError(t, err)
	t.Cleanup(func() { _ = base.Close() })
	schema := pq.QuoteIdentifier(fmt.Sprintf("campaign_test_%d", time.Now().UnixNano()))
	_, err = base.Exec("CREATE SCHEMA " + schema)
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = base.Exec("DROP SCHEMA " + schema + " CASCADE") })
	db, err := sql.Open("postgres", dsn+" search_path="+schema)
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	_, err = db.Exec(`
		CREATE TABLE users (
			id bigint PRIMARY KEY, created_at timestamptz NOT NULL, updated_at timestamptz DEFAULT now(),
			balance numeric(20,8) NOT NULL DEFAULT 0, total_recharged numeric(20,8) NOT NULL DEFAULT 0,
			deleted_at timestamptz
		);
		CREATE TABLE user_affiliates (user_id bigint PRIMARY KEY, inviter_id bigint);
		CREATE TABLE payment_orders (id bigint PRIMARY KEY, user_id bigint, order_type text, paid_at timestamptz)`)
	require.NoError(t, err)
	migration, err := migrations.FS.ReadFile("254_secai_campaigns.sql")
	require.NoError(t, err)
	_, err = db.Exec(string(migration))
	require.NoError(t, err)
	return db, dbent.NewClient(dbent.Driver(entsql.OpenDB(dialect.Postgres, db)))
}

func TestCampaignPostgresPublication(t *testing.T) {
	_, client := setupCampaignPostgres(t)
	svc := NewCampaignService(client)
	ctx := context.Background()
	now := time.Now().UTC().Truncate(time.Second)
	draft := CampaignDraft{Type: CampaignTypeFirstInviteRecharge, Name: "Paid invite", StartsAt: now.Add(time.Hour), EndsAt: now.Add(2 * time.Hour)}
	a, err := svc.Create(ctx, draft)
	require.NoError(t, err)
	require.Equal(t, "draft", a.Status)
	b, err := svc.Create(ctx, draft)
	require.NoError(t, err)

	type publication struct {
		c   *Campaign
		err error
	}
	out := make(chan publication, 2)
	for _, id := range []int64{a.ID, b.ID} {
		go func() {
			c, err := svc.Publish(ctx, id)
			out <- publication{c: c, err: err}
		}()
	}
	first, second := <-out, <-out
	if first.err != nil {
		first, second = second, first
	}
	require.NoError(t, first.err)
	require.ErrorIs(t, second.err, ErrCampaignWindowBusy)
	require.Equal(t, "scheduled", first.c.Status)
	_, err = svc.UpdateDraft(ctx, first.c.ID, draft)
	require.ErrorIs(t, err, ErrCampaignNotDraft)
	stopped, err := svc.End(ctx, first.c.ID)
	require.NoError(t, err)
	require.Equal(t, "ended", stopped.Status)

	draft.StartsAt = now.Add(-time.Hour)
	c, err := svc.Create(ctx, draft)
	require.NoError(t, err)
	started, err := svc.Publish(ctx, c.ID)
	require.NoError(t, err)
	require.Equal(t, "active", started.Status)
	require.True(t, started.StartsAt.Equal(*started.PublishedAt))
	ended, err := svc.End(ctx, c.ID)
	require.NoError(t, err)
	require.Equal(t, "settling", ended.Status)
}

func TestCampaignPostgresAwardsAndRecoversBothBalances(t *testing.T) {
	db, client := setupCampaignPostgres(t)
	ctx := context.Background()
	svc := NewCampaignService(client)
	now := time.Now().UTC().Truncate(time.Second)
	registered := now.Add(-48 * time.Hour)
	_, err := db.Exec(`
		INSERT INTO secai_campaigns(id,type,name,starts_at,ends_at,published_at)
		VALUES (1,$1,'Ended campaign',$2,$3,$2)`,
		CampaignTypeFirstInviteRecharge, registered.Add(-time.Hour), registered.Add(time.Hour))
	require.NoError(t, err)
	_, err = db.Exec(`
		INSERT INTO users(id,created_at,total_recharged) VALUES (1,$1,7),(2,$2,10),(3,$2,20),(4,$2,10);
		`, registered.Add(-30*time.Minute), registered)
	require.NoError(t, err)
	_, err = db.Exec(`INSERT INTO user_affiliates(user_id, inviter_id) VALUES (2,1),(3,1),(4,1)`)
	require.NoError(t, err)

	overview, err := svc.UserCampaigns(ctx, 2)
	require.NoError(t, err)
	require.Nil(t, overview.Campaign)
	require.Equal(t, "settling", overview.EligibleCampaign.Status)
	require.True(t, registered.Add(firstInviteRechargeWindow).Equal(*overview.EligibleUntil))

	paid := registered.Add(2 * time.Hour)
	// A subscription and a pending balance order do not occupy the first paid
	// balance order. A confirmed balance payment at the same timestamp is
	// resolved by the ID tie breaker even if the larger payment fulfills first.
	_, err = db.Exec(`
		INSERT INTO payment_orders(id,user_id,order_type,paid_at)
		VALUES (1,2,'subscription',$1),(2,2,'balance',NULL),(3,2,'balance',$2),
		       (4,3,'balance',$2),(5,3,'balance',$2),(6,4,'balance',$2)
	`, registered, paid)
	require.NoError(t, err)
	apply := func(orderID, userID int64, payAmount float64) ([]int64, error) {
		tx, err := client.Tx(ctx)
		if err != nil {
			return nil, err
		}
		defer func() { _ = tx.Rollback() }()
		ids, err := svc.ApplyRecharge(ctx, tx.Client(),
			&dbent.PaymentOrder{ID: orderID, UserID: userID, OrderType: payment.OrderTypeBalance, PaidAt: &paid, PayAmount: payAmount})
		if err != nil {
			return nil, err
		}
		return ids, tx.Commit()
	}

	ids, err := apply(5, 3, 20)
	require.NoError(t, err)
	require.Empty(t, ids)
	ids, err = apply(4, 3, 9.99)
	require.NoError(t, err)
	require.Empty(t, ids)
	ids, err = apply(3, 2, 15)
	require.NoError(t, err)
	require.Equal(t, []int64{1, 2}, ids)
	ids, err = apply(3, 2, 15)
	require.NoError(t, err)
	require.Empty(t, ids)
	requireCampaignBalance(t, db, 1, 0.30, 7)
	requireCampaignBalance(t, db, 2, 0.30, 10)
	overview, err = svc.UserCampaigns(ctx, 1)
	require.NoError(t, err)
	require.Len(t, overview.Rewards, 1)
	require.Equal(t, "inviter", overview.Rewards[0].Role)
	require.Zero(t, overview.Rewards[0].InviteeID)
	require.Zero(t, overview.Rewards[0].OrderID)

	_, err = db.Exec("ALTER TABLE secai_campaign_reward_entries ADD CHECK (user_id <> 4)")
	require.NoError(t, err)
	_, err = apply(6, 4, 10)
	require.Error(t, err)
	requireCampaignBalance(t, db, 1, 0.30, 7)
	requireCampaignBalance(t, db, 4, 0, 10)
	whenEmpty, total, err := svc.ListRewards(ctx, 1, 6, 1, 100)
	require.NoError(t, err)
	require.Zero(t, total)
	require.Empty(t, whenEmpty)

	order := &dbent.PaymentOrder{ID: 3, UserID: 2, OrderType: payment.OrderTypeBalance, PayAmount: 15}
	require.NoError(t, svc.QueueRefundRecovery(ctx, client, order, 5))
	ids, err = svc.RecoverRefunds(ctx, 3, 100)
	require.NoError(t, err)
	require.Empty(t, ids)
	_, err = db.Exec("UPDATE users SET balance=0.12345678 WHERE id=1")
	require.NoError(t, err)
	require.NoError(t, svc.QueueRefundRecovery(ctx, client, order, 5.01))
	rewards, total, err := svc.ListRewards(ctx, 1, 3, 1, 100)
	require.NoError(t, err)
	require.EqualValues(t, 2, total)
	require.Equal(t, "recovery_pending", rewards[0].Status)

	_, err = db.Exec("ALTER TABLE secai_campaign_reward_entries ADD CONSTRAINT fail_test_recovery CHECK (user_id <> 2 OR recovered_usd=0)")
	require.NoError(t, err)
	ids, err = svc.RecoverRefunds(ctx, 3, 100)
	require.Error(t, err)
	require.Empty(t, ids)
	requireCampaignBalance(t, db, 1, 0.12345678, 7)
	requireCampaignBalance(t, db, 2, 0.30, 10)
	_, err = db.Exec("ALTER TABLE secai_campaign_reward_entries DROP CONSTRAINT fail_test_recovery")
	require.NoError(t, err)

	var wg sync.WaitGroup
	var results [2][]int64
	var faults [2]error
	for i := range results {
		wg.Add(1)
		go func() {
			defer wg.Done()
			results[i], faults[i] = svc.RecoverRefunds(ctx, 3, 100)
		}()
	}
	wg.Wait()
	require.NoError(t, faults[0])
	require.NoError(t, faults[1])
	require.ElementsMatch(t, []int64{1, 2}, append(results[0], results[1]...))
	requireCampaignBalance(t, db, 1, 0, 7)
	requireCampaignBalance(t, db, 2, 0, 10)
	rewards, _, err = svc.ListRewards(ctx, 1, 3, 1, 100)
	require.NoError(t, err)
	require.Equal(t, "recovered", rewards[0].Status)
	require.Equal(t, 0.30, rewards[0].RecoveredUSD)
	require.Equal(t, "recovery_shortfall", rewards[1].Status)
	require.Equal(t, 0.12345678, rewards[1].RecoveredUSD)
	require.Equal(t, 0.17654322, rewards[1].UnrecoveredUSD)
	require.NoError(t, svc.QueueRefundRecovery(ctx, client, order, 15))
	ids, err = svc.RecoverRefunds(ctx, 0, 100)
	require.NoError(t, err)
	require.Empty(t, ids)
}

func requireCampaignBalance(t *testing.T, db *sql.DB, userID int64, expectedBalance, expectedRecharge float64) {
	t.Helper()
	var balance, totalRecharge float64
	require.NoError(t, db.QueryRow("SELECT balance,total_recharged FROM users WHERE id=$1", userID).Scan(&balance, &totalRecharge))
	require.Equal(t, expectedBalance, balance)
	require.Equal(t, expectedRecharge, totalRecharge)
}

func TestCampaignPostgresPendingRefundFinalization(t *testing.T) {
	db, client := setupCampaignPostgres(t)
	ctx := context.Background()
	_, err := db.Exec("DROP TABLE payment_orders")
	require.NoError(t, err)
	ordersTable := *entmigrate.PaymentOrdersTable
	ordersTable.ForeignKeys = nil
	require.NoError(t, entmigrate.Create(ctx, client.Schema,
		[]*schema.Table{&ordersTable, entmigrate.PaymentAuditLogsTable}))
	_, err = db.Exec(`
		INSERT INTO users(id,created_at,total_recharged) VALUES (1,NOW(),0),(2,NOW(),2);
		INSERT INTO secai_campaigns(id,type,name,starts_at,ends_at,published_at)
		VALUES (1,'first_invite_recharge','Test refunds',NOW()-INTERVAL '1 day',NOW()+INTERVAL '1 day',NOW()-INTERVAL '1 day')`)
	require.NoError(t, err)

	order, err := client.PaymentOrder.Create().
		SetUserID(2).
		SetUserEmail("invitee@example.com").
		SetUserName("invitee").
		SetAmount(2).
		SetPayAmount(10).
		SetRechargeCode("campaign-pending").
		SetOutTradeNo("campaign-pending").
		SetPaymentType(payment.TypeAlipay).
		SetPaymentTradeNo("local-payment").
		SetOrderType(payment.OrderTypeBalance).
		SetStatus(OrderStatusRefundPending).
		SetRefundAmount(2).
		SetExpiresAt(time.Now().Add(time.Hour)).
		SetPaidAt(time.Now()).
		SetClientIP("127.0.0.1").
		SetSrcHost("localhost").
		Save(ctx)
	require.NoError(t, err)

	// A gateway-pending refund has already held the principal. Only the
	// campaign credit remains in the invitee's balance when it settles.
	tx, err := client.Tx(ctx)
	require.NoError(t, err)
	defer func() { _ = tx.Rollback() }()
	_, err = recordCampaignAward(ctx, tx.Client(), order.ID, &campaignAward{
		campaignID: 1,
		subjectID:  2,
		recipients: []campaignRecipient{
			{userID: 1, role: "inviter", amountCents: 30},
			{userID: 2, role: "invitee", amountCents: 30},
		},
	})
	require.NoError(t, err)
	require.NoError(t, tx.Commit())

	campaigns := NewCampaignService(client)
	svc := &PaymentService{entClient: client, campaignService: campaigns}
	plan := svc.refundFinalizePlan(order)
	plan.deductionHeld = true
	result, err := svc.finalizePendingRefundSuccess(ctx, plan)
	require.NoError(t, err)
	require.True(t, result.Success)
	reloaded, err := client.PaymentOrder.Get(ctx, order.ID)
	require.NoError(t, err)
	require.Equal(t, OrderStatusRefunded, reloaded.Status)
	requireCampaignBalance(t, db, 1, 0, 0)
	requireCampaignBalance(t, db, 2, 0, 2)
	rewards, count, err := campaigns.ListRewards(ctx, 1, order.ID, 1, 20)
	require.NoError(t, err)
	require.EqualValues(t, 2, count)
	for _, reward := range rewards {
		require.Equal(t, "recovered", reward.Status)
		require.Equal(t, 0.30, reward.RecoveredUSD)
	}
	_, err = svc.finalizePendingRefundSuccess(ctx, plan)
	require.Error(t, err)
	ids, err := campaigns.RecoverRefunds(ctx, order.ID, 10)
	require.NoError(t, err)
	require.Empty(t, ids)
}
