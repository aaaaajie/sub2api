package service

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestAPIKeyAuthCacheSubscriptionConcurrencyRoundTrip(t *testing.T) {
	groupID := int64(11)
	key := &APIKey{
		ID: 12, Key: "sk-test-day-pass", GroupID: &groupID, UserID: 13,
		User:  &User{ID: 13},
		Group: &Group{ID: groupID, SubscriptionType: SubscriptionTypeSubscription, SubscriptionConcurrency: 1},
	}
	svc := &APIKeyService{}
	data, err := json.Marshal(APIKeyAuthCacheEntry{Snapshot: svc.snapshotFromAPIKey(context.Background(), key)})
	require.NoError(t, err)
	var entry APIKeyAuthCacheEntry
	require.NoError(t, json.Unmarshal(data, &entry))
	materialized, used, err := svc.applyAuthCacheEntry(key.Key, &entry)
	require.NoError(t, err)
	require.True(t, used)
	require.Equal(t, 1, materialized.Group.SubscriptionConcurrency)
}
