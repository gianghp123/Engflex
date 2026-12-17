package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	accessservices "engflex-api/internal/modules/access/services"
	accessmocks "engflex-api/internal/modules/access/services/mocks"
	"engflex-api/internal/modules/conversations/dtos/requests"
	"engflex-api/internal/modules/conversations/services"
)

func TestCreateGuard(t *testing.T) {
	const stalePendingID = "33333333-3333-3333-3333-333333333333"
	const staleLiveID = "44444444-4444-4444-4444-444444444444"

	tests := []struct {
		name         string
		isAdmin      bool
		noAccess     bool
		repoStale    []*models.Conversation
		repoActive   *models.Conversation
		repoErr      error
		endErr       error
		releaseErr   error
		wantStatus   int
		wantCode     string
		wantEnded    []string
		wantReleased []string
	}{
		{
			name:       "fresh active conversation conflicts without cleanup",
			repoActive: &models.Conversation{ID: convID, UserID: userID, Status: enums.ConversationStatusLive},
			wantStatus: http.StatusConflict,
			wantCode:   common.CodeActiveConversation,
		},
		{
			name:       "admin with fresh active conversation still conflicts",
			isAdmin:    true,
			repoActive: &models.Conversation{ID: convID, UserID: userID, Status: enums.ConversationStatusPending},
			wantStatus: http.StatusConflict,
			wantCode:   common.CodeActiveConversation,
		},
		{
			name:       "unique-index race sentinel conflicts",
			repoErr:    repositories.ErrConversationActive,
			wantStatus: http.StatusConflict,
			wantCode:   common.CodeActiveConversation,
		},
		{
			name:       "generic repository failure stays internal",
			repoErr:    errors.New("db down"),
			wantStatus: http.StatusInternalServerError,
		},
		{
			name:         "stale pending session ends engine and releases hold",
			repoStale:    []*models.Conversation{{ID: stalePendingID, UserID: userID, Status: enums.ConversationStatusPending, SpeechSessionID: "eng-old"}},
			wantEnded:    []string{"eng-old"},
			wantReleased: []string{"conversation:" + stalePendingID},
		},
		{
			name:      "stale live session ends engine but keeps committed charge",
			repoStale: []*models.Conversation{{ID: staleLiveID, UserID: userID, Status: enums.ConversationStatusLive, SpeechSessionID: "eng-live"}},
			wantEnded: []string{"eng-live"},
		},
		{
			name: "multiple stale rows end all and release only pending",
			repoStale: []*models.Conversation{
				{ID: stalePendingID, UserID: userID, Status: enums.ConversationStatusPending, SpeechSessionID: "eng-pending"},
				{ID: staleLiveID, UserID: userID, Status: enums.ConversationStatusLive, SpeechSessionID: "eng-live"},
			},
			wantEnded:    []string{"eng-pending", "eng-live"},
			wantReleased: []string{"conversation:" + stalePendingID},
		},
		{
			name:         "stale empty-session pending releases hold without engine end",
			repoStale:    []*models.Conversation{{ID: stalePendingID, UserID: userID, Status: enums.ConversationStatusPending}},
			wantReleased: []string{"conversation:" + stalePendingID},
		},
		{
			name:       "engine end failure does not fail create",
			repoStale:  []*models.Conversation{{ID: staleLiveID, UserID: userID, Status: enums.ConversationStatusLive, SpeechSessionID: "eng-down"}},
			endErr:     errors.New("end down"),
			wantEnded:  []string{"eng-down"},
			wantStatus: 0,
		},
		{
			name:         "hold release failure does not fail create",
			repoStale:    []*models.Conversation{{ID: stalePendingID, UserID: userID, Status: enums.ConversationStatusPending, SpeechSessionID: "eng-old"}},
			endErr:       errors.New("end down"),
			releaseErr:   errors.New("usage down"),
			wantEnded:    []string{"eng-old"},
			wantReleased: []string{"conversation:" + stalePendingID},
		},
		{
			name:      "nil access still ends stale engine session",
			noAccess:  true,
			repoStale: []*models.Conversation{{ID: staleLiveID, UserID: userID, Status: enums.ConversationStatusLive, SpeechSessionID: "eng-orphan"}},
			wantEnded: []string{"eng-orphan"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := accessmocks.NewMockPolicyDecider(t)
			usage := accessmocks.NewMockUsageMeter(t)
			var deps *services.AccessDependencies
			if !tt.noAccess {
				policy.EXPECT().Principal(mock.Anything, userID, tt.isAdmin).
					Return(accessservices.Principal{UserID: userID, Plan: enums.PlanKeyFree, IsAdmin: tt.isAdmin}, nil).Once()
				policy.EXPECT().Decide(mock.Anything, userID, tt.isAdmin, accessservices.ActionFreeTalkStart).
					Return(accessservices.Decision{Allow: true}, nil).Once()
				for _, base := range tt.wantReleased {
					usage.EXPECT().ReleaseByBase(mock.Anything, userID, base).Return(tt.releaseErr).Once()
				}
				deps = &services.AccessDependencies{Policy: policy, Usage: usage, Tx: &trackingTx{}}
			}
			conversations := repomocks.NewMockConversationRepository(t)
			var created *models.Conversation
			conversations.EXPECT().CreateGuardingActive(mock.Anything, mock.AnythingOfType("*models.Conversation")).
				Run(func(_ context.Context, m *models.Conversation) {
					created = m
					if tt.repoActive == nil && tt.repoErr == nil {
						created.ID = convID
					}
				}).
				Return(tt.repoStale, tt.repoActive, tt.repoErr).Once()

			var ended []string
			svc := newTestService(t, conversations, repomocks.NewMockUsageEventRepository(t),
				fakeVoice{ended: &ended, endErr: tt.endErr}, deps)

			m, err := svc.Create(context.Background(), userID, tt.isAdmin, requests.StartConversation{Mode: enums.ConversationModeFreeTalk})
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				var appErr *common.AppError
				require.ErrorAs(t, err, &appErr)
				if tt.wantCode != "" {
					assert.Equal(t, tt.wantCode, appErr.Code)
					assert.Equal(t, map[string]any{"code": common.CodeActiveConversation}, appErr.Details)
				} else {
					assert.Empty(t, appErr.Code)
					assert.Nil(t, appErr.Details)
				}
				assert.Empty(t, ended)
				usage.AssertNotCalled(t, "ReleaseByBase", mock.Anything, mock.Anything, mock.Anything)
				assert.Nil(t, m)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, m)
			assert.Equal(t, convID, m.ID)
			assert.Equal(t, tt.wantEnded, ended)
			assert.NotNil(t, created)
			usage.AssertNotCalled(t, "ReleaseByBase", mock.Anything, mock.Anything, "conversation:"+staleLiveID)
		})
	}
}
