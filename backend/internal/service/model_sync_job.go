package service

import (
	"context"
	"log/slog"
	"sync"
	"time"
)

type ModelSyncStatus struct {
	Running    bool    `json:"running"`
	Total      int     `json:"total"`
	Success    int     `json:"success"`
	Partial    []int64 `json:"partial"`
	Failed     []int64 `json:"failed"`
	ListFailed bool    `json:"list_failed"`
}

type modelSyncJob struct {
	mu      sync.Mutex
	status  ModelSyncStatus
	trigger chan struct{}
}

// One worker serves both the schedule and admin requests. A browser disconnect
// must not cancel an in-progress sync.
func (s *AccountTestService) StartModelSync() func() {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.modelSync.trigger = make(chan struct{}, 1)
	go func() {
		defer close(done)
		ticker := time.NewTicker(6 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.ModelSyncStatus(true)
			case <-s.modelSync.trigger:
				s.runModelSync(ctx)
			}
		}
	}()
	s.ModelSyncStatus(true)
	return func() { cancel(); <-done }
}

func (s *AccountTestService) ModelSyncStatus(start bool) ModelSyncStatus {
	j := &s.modelSync
	j.mu.Lock()
	defer j.mu.Unlock()
	if start && !j.status.Running && j.trigger != nil {
		j.status = ModelSyncStatus{Running: true, Partial: []int64{}, Failed: []int64{}}
		j.trigger <- struct{}{}
	}
	return j.status
}

func (s *AccountTestService) runModelSync(ctx context.Context) {
	j := &s.modelSync
	listCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	accounts, err := s.accountRepo.ListAllWithFilters(listCtx, "", "", "", "", 0, "")
	cancel()
	j.mu.Lock()
	j.status.Total = len(accounts)
	j.status.ListFailed = err != nil
	j.mu.Unlock()
	if err == nil {
		for i := range accounts {
			if ctx.Err() != nil {
				break
			}
			a := &accounts[i]
			itemCtx, stop := context.WithTimeout(ctx, 60*time.Second)
			catalog, syncErr := s.SyncUpstreamModelCatalog(itemCtx, a)
			stop()
			j.mu.Lock()
			switch {
			case syncErr != nil || catalog == nil || !catalog.metadataSaved:
				j.status.Failed = append(j.status.Failed, a.ID)
			case len(catalog.Warnings) > 0:
				j.status.Partial = append(j.status.Partial, a.ID)
			default:
				j.status.Success++
			}
			j.mu.Unlock()
		}
	}
	j.mu.Lock()
	result := j.status
	j.status.Running = false
	j.mu.Unlock()
	slog.Info("model_sync_finished", "total", result.Total, "success", result.Success, "partial", result.Partial, "failed", result.Failed, "list_failed", result.ListFailed, "cancelled", ctx.Err() != nil)
}
