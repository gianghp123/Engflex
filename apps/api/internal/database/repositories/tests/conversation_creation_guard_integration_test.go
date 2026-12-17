//go:build integration

package tests

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
)

func seedGuardConversation(t *testing.T, repo repositories.ConversationRepository, userID string) *models.Conversation {
	t.Helper()
	m := &models.Conversation{UserID: userID, Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusPending}
	require.NoError(t, repo.Create(context.Background(), m))
	return m
}

func backdateGuardConversation(t *testing.T, db *gorm.DB, id string, status enums.ConversationStatus, speechSessionID string, maxDurationSec int, age time.Duration) {
	t.Helper()
	require.NoError(t, db.Exec(
		`UPDATE conversations
		 SET status = ?, speech_session_id = ?, max_duration_sec = ?,
		     updated_at = now() - (? * interval '1 second')
		 WHERE id = ?`,
		status, speechSessionID, maxDurationSec, int(age.Seconds()), id,
	).Error)
}

func TestCreateGuardingActiveLease(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	repo := repositories.NewConversationRepository(db)
	prefix := fmt.Sprintf("it-guard-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		require.NoError(t, db.Exec("DELETE FROM conversations WHERE user_id LIKE ?", prefix+"%").Error)
	})

	tests := []struct {
		name             string
		setup            func(t *testing.T, userID string) *models.Conversation
		wantActive       bool
		wantStale        bool
		wantStaleStatus  enums.ConversationStatus
		wantStaleSession string
		wantOldStatus    enums.ConversationStatus
		wantDeleted      bool
	}{
		{
			name: "fresh pending at 1m50s blocks",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusPending, "", 0, 110*time.Second)
				return m
			},
			wantActive:    true,
			wantOldStatus: enums.ConversationStatusPending,
		},
		{
			name: "fresh live at 14m50s within max plus grace blocks",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusLive, "eng-live", 600, 14*time.Minute+50*time.Second)
				return m
			},
			wantActive:    true,
			wantOldStatus: enums.ConversationStatusLive,
		},
		{
			name: "stale never-started pending at 2m10s is deleted",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusPending, "", 0, 130*time.Second)
				return m
			},
			wantDeleted: true,
		},
		{
			name: "stale empty pending with a turn is ended not deleted",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				require.NoError(t, db.Exec(
					"INSERT INTO conversation_turns (conversation_id, position, role, text) VALUES (?, 1, 'user', 'hello')",
					m.ID,
				).Error)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusPending, "", 0, 130*time.Second)
				return m
			},
			wantStale:        true,
			wantStaleStatus:  enums.ConversationStatusPending,
			wantStaleSession: "",
			wantOldStatus:    enums.ConversationStatusEnded,
		},
		{
			name: "stale started pending at 2m10s is ended and returned",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusPending, "eng-old", 0, 130*time.Second)
				return m
			},
			wantStale:        true,
			wantStaleStatus:  enums.ConversationStatusPending,
			wantStaleSession: "eng-old",
			wantOldStatus:    enums.ConversationStatusEnded,
		},
		{
			name: "stale live at 15m10s past max plus grace is ended and returned",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusLive, "eng-old", 600, 15*time.Minute+10*time.Second)
				return m
			},
			wantStale:        true,
			wantStaleStatus:  enums.ConversationStatusLive,
			wantStaleSession: "eng-old",
			wantOldStatus:    enums.ConversationStatusEnded,
		},
		{
			name: "fresh live with zero max_duration at 64m50s uses hard cap",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusLive, "eng-live", 0, 64*time.Minute+50*time.Second)
				return m
			},
			wantActive:    true,
			wantOldStatus: enums.ConversationStatusLive,
		},
		{
			name: "stale live with zero max_duration at 65m10s uses hard cap",
			setup: func(t *testing.T, userID string) *models.Conversation {
				m := seedGuardConversation(t, repo, userID)
				backdateGuardConversation(t, db, m.ID, enums.ConversationStatusLive, "eng-old", 0, 65*time.Minute+10*time.Second)
				return m
			},
			wantStale:        true,
			wantStaleStatus:  enums.ConversationStatusLive,
			wantStaleSession: "eng-old",
			wantOldStatus:    enums.ConversationStatusEnded,
		},
	}
	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			userID := fmt.Sprintf("%s-%d", prefix, i)
			old := tt.setup(t, userID)
			next := &models.Conversation{UserID: userID, Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusPending}
			stale, active, err := repo.CreateGuardingActive(ctx, next)
			require.NoError(t, err)
			if tt.wantDeleted {
				assert.Nil(t, active)
				assert.Empty(t, stale)
				assert.NotEmpty(t, next.ID)
				var stored models.Conversation
				err := db.First(&stored, "id = ?", old.ID).Error
				assert.ErrorIs(t, err, gorm.ErrRecordNotFound)
				return
			}
			if tt.wantActive {
				require.NotNil(t, active)
				assert.Equal(t, old.ID, active.ID)
				assert.Empty(t, next.ID)
				assert.Empty(t, stale)
			} else {
				assert.Nil(t, active)
				require.Len(t, stale, 1)
				assert.Equal(t, old.ID, stale[0].ID)
				assert.Equal(t, tt.wantStaleStatus, stale[0].Status)
				assert.Equal(t, tt.wantStaleSession, stale[0].SpeechSessionID)
				assert.NotEmpty(t, next.ID)
			}
			var stored models.Conversation
			require.NoError(t, db.First(&stored, "id = ?", old.ID).Error)
			assert.Equal(t, tt.wantOldStatus, stored.Status)
			if tt.wantOldStatus == enums.ConversationStatusEnded {
				assert.NotNil(t, stored.EndedAt)
			}
		})
	}
}

func TestCreateGuardingActiveCreatedRowIsFresh(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	repo := repositories.NewConversationRepository(db)
	userID := fmt.Sprintf("it-guard-fresh-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		require.NoError(t, db.Exec("DELETE FROM conversations WHERE user_id = ?", userID).Error)
	})

	first := &models.Conversation{UserID: userID, Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusPending}
	stale, active, err := repo.CreateGuardingActive(ctx, first)
	require.NoError(t, err)
	assert.Empty(t, stale)
	assert.Nil(t, active)
	require.NotEmpty(t, first.ID)

	// An immediate second create must be blocked by the freshly inserted row.
	second := &models.Conversation{UserID: userID, Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusPending}
	stale, active, err = repo.CreateGuardingActive(ctx, second)
	require.NoError(t, err)
	require.NotNil(t, active)
	assert.Equal(t, first.ID, active.ID)
	assert.Empty(t, second.ID)
	assert.Empty(t, stale)

	// The row's lease timestamp must come from the DB clock.
	var fresh bool
	require.NoError(t, db.Raw(
		"SELECT updated_at > now() - interval '5 seconds' FROM conversations WHERE id = ?",
		first.ID,
	).Scan(&fresh).Error)
	assert.True(t, fresh, "new pending row must carry the DB clock for lease freshness")
}

func TestCreateGuardingActiveConcurrent(t *testing.T) {
	db := newIntegrationDB(t)
	ctx := context.Background()
	repo := repositories.NewConversationRepository(db)
	userID := fmt.Sprintf("it-guard-race-%d", time.Now().UnixNano())
	t.Cleanup(func() {
		require.NoError(t, db.Exec("DELETE FROM conversations WHERE user_id = ?", userID).Error)
	})
	const n = 2
	start := make(chan struct{})
	errs := make([]error, n)
	actives := make([]*models.Conversation, n)
	candidates := make([]*models.Conversation, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			m := &models.Conversation{UserID: userID, Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusPending}
			candidates[i] = m
			<-start
			_, active, err := repo.CreateGuardingActive(ctx, m)
			actives[i], errs[i] = active, err
		}(i)
	}
	close(start)
	wg.Wait()
	createdCount, conflictCount := 0, 0
	for i := 0; i < n; i++ {
		require.NoError(t, errs[i])
		if actives[i] != nil {
			conflictCount++
			assert.Empty(t, candidates[i].ID)
		} else {
			createdCount++
			assert.NotEmpty(t, candidates[i].ID)
		}
	}
	assert.Equal(t, 1, createdCount)
	assert.Equal(t, 1, conflictCount)
	var activeCount int64
	require.NoError(t, db.Model(&models.Conversation{}).
		Where("user_id = ? AND status IN ?", userID, []enums.ConversationStatus{enums.ConversationStatusPending, enums.ConversationStatusLive}).
		Count(&activeCount).Error)
	assert.Equal(t, int64(1), activeCount)
}
