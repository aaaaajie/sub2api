package service

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type modelSyncRepo struct {
	AccountRepository
	calls   chan struct{}
	release chan struct{}
}

func (r *modelSyncRepo) ListAllWithFilters(ctx context.Context, platform, kind, status, search string, group int64, privacy string) ([]Account, error) {
	if platform+kind+status+search+privacy != "" || group != 0 {
		return nil, context.Canceled
	}
	select {
	case r.calls <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	select {
	case <-r.release:
		return []Account{{ID: 1, Platform: "unsupported"}, {ID: 2, Platform: "unsupported"}}, nil
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}
func TestModelSyncJob(t *testing.T) {
	repo := &modelSyncRepo{calls: make(chan struct{}, 2), release: make(chan struct{}, 2)}
	s := &AccountTestService{accountRepo: repo}
	stop := s.StartModelSync()
	defer stop()
	for i := 0; i < 2; i++ {
		if i == 1 {
			require.True(t, s.ModelSyncStatus(true).Running)
		}
		select {
		case <-repo.calls:
		case <-time.After(time.Second):
			t.Fatal("sync did not start")
		}
		require.True(t, s.ModelSyncStatus(true).Running)
		repo.release <- struct{}{}
		require.Eventually(t, func() bool { return !s.ModelSyncStatus(false).Running }, time.Second, time.Millisecond)
		result := s.ModelSyncStatus(false)
		require.Equal(t, 2, result.Total)
		require.Equal(t, []int64{1, 2}, result.Failed)
		require.Empty(t, repo.calls)
	}
}
