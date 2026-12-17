//go:build integration

package tests

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

// TestConversationsOneActivePerUserIndex pins the partial unique index that
// makes two non-terminal conversations for one user impossible even if the
// application-level advisory lock is bypassed.
func TestConversationsOneActivePerUserIndex(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	tests := []struct {
		name         string
		secondStatus enums.ConversationStatus
		wantUnique   bool
	}{
		{name: "pending duplicate rejected", secondStatus: enums.ConversationStatusPending, wantUnique: true},
		{name: "live duplicate rejected", secondStatus: enums.ConversationStatusLive, wantUnique: true},
		{name: "ended row allowed", secondStatus: enums.ConversationStatusEnded},
		{name: "failed row allowed", secondStatus: enums.ConversationStatusFailed},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userID := fmt.Sprintf("it-guard-index-%d-%d", time.Now().UnixNano(), i)
			t.Cleanup(func() {
				require.NoError(t, db.WithContext(ctx).Where("user_id = ?", userID).Delete(&models.Conversation{}).Error)
			})
			first := &models.Conversation{UserID: userID, Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusPending}
			require.NoError(t, db.WithContext(ctx).Create(first).Error)
			second := &models.Conversation{UserID: userID, Mode: enums.ConversationModeFreeTalk, Status: tt.secondStatus}
			err := db.WithContext(ctx).Create(second).Error
			if tt.wantUnique {
				require.Error(t, err)
				assert.True(t, common.IsUniqueViolation(err))
				return
			}
			require.NoError(t, err)
		})
	}
}
