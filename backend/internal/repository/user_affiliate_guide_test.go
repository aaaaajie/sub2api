package repository

import (
	"context"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestUserRepositoryAdvanceAffiliateGuideStep(t *testing.T) {
	repo, client := newUserEntRepo(t)
	ctx := context.Background()
	user, err := client.User.Create().SetEmail("guide@example.com").SetPasswordHash("hash").Save(ctx)
	require.NoError(t, err)
	other, err := client.User.Create().SetEmail("other@example.com").SetPasswordHash("hash").Save(ctx)
	require.NoError(t, err)
	require.Zero(t, user.AffiliateGuideStep)

	for _, update := range []struct{ step, want int }{{1, 1}, {2, 2}, {1, 2}, {2, 2}} {
		require.NoError(t, repo.AdvanceAffiliateGuideStep(ctx, user.ID, update.step))
		got, err := repo.GetByID(ctx, user.ID)
		require.NoError(t, err)
		require.Equal(t, update.want, got.AffiliateGuideStep)
	}

	unchanged, err := repo.GetByID(ctx, other.ID)
	require.NoError(t, err)
	require.Zero(t, unchanged.AffiliateGuideStep)
}
