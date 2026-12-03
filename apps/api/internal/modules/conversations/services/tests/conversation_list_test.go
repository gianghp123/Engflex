package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/conversations/dtos/requests"
)

func TestListConversations(t *testing.T) {
	scenarioID := "22222222-2222-2222-2222-222222222222"
	from := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	ended := &models.Conversation{
		ID: convID, UserID: userID,
		Mode: enums.ConversationModeRoleplay, Status: enums.ConversationStatusEnded,
		ScenarioID: &scenarioID,
	}
	free := &models.Conversation{
		ID: "33333333-3333-3333-3333-333333333333", UserID: userID,
		Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusEnded,
	}

	tests := []struct {
		name       string
		req        requests.ListConversations
		wantFilter repositories.ConversationHistoryFilter
		setup      func(*repomocks.MockConversationRepository)
		wantLen    int
		wantTotal  int64
		wantStatus int // 0 = success
	}{
		{
			name:       "lists the caller's finished conversations with the total",
			req:        requests.ListConversations{ListParams: common.ListParams{Page: 1, PageSize: 20}},
			wantFilter: repositories.ConversationHistoryFilter{Limit: 20, Offset: 0},
			setup: func(repo *repomocks.MockConversationRepository) {
				repo.On("ListByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{Limit: 20, Offset: 0}).
					Return([]*models.Conversation{ended, free}, nil).Once()
				repo.On("CountByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{Limit: 20, Offset: 0}).
					Return(int64(2), nil).Once()
			},
			wantLen:   2,
			wantTotal: 2,
		},
		{
			name: "passes the scenario filter through unchanged",
			req: requests.ListConversations{
				ListParams: common.ListParams{Page: 1, PageSize: 20},
				ScenarioID: &scenarioID,
			},
			wantFilter: repositories.ConversationHistoryFilter{ScenarioID: &scenarioID, Limit: 20, Offset: 0},
			setup: func(repo *repomocks.MockConversationRepository) {
				repo.On("ListByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{ScenarioID: &scenarioID, Limit: 20, Offset: 0}).
					Return([]*models.Conversation{ended}, nil).Once()
				repo.On("CountByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{ScenarioID: &scenarioID, Limit: 20, Offset: 0}).
					Return(int64(1), nil).Once()
			},
			wantLen:   1,
			wantTotal: 1,
		},
		{
			name: "passes mode and date through",
			req: requests.ListConversations{
				ListParams: common.ListParams{Page: 1, PageSize: 20},
				Mode:       enums.ConversationModeFreeTalk,
				From:       from.Format(time.RFC3339),
			},
			wantFilter: repositories.ConversationHistoryFilter{
				Mode: enums.ConversationModeFreeTalk, From: &from, Limit: 20, Offset: 0,
			},
			setup: func(repo *repomocks.MockConversationRepository) {
				repo.On("ListByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{
					Mode: enums.ConversationModeFreeTalk, From: &from, Limit: 20, Offset: 0,
				}).Return([]*models.Conversation{free}, nil).Once()
				repo.On("CountByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{
					Mode: enums.ConversationModeFreeTalk, From: &from, Limit: 20, Offset: 0,
				}).Return(int64(1), nil).Once()
			},
			wantLen:   1,
			wantTotal: 1,
		},
		{
			name: "list failure is a hidden 500",
			req:  requests.ListConversations{ListParams: common.ListParams{Page: 1, PageSize: 20}},
			setup: func(repo *repomocks.MockConversationRepository) {
				repo.On("ListByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{Limit: 20, Offset: 0}).
					Return(nil, errors.New("boom")).Once()
			},
			wantStatus: http.StatusInternalServerError,
		},
		{
			name: "count failure is a hidden 500",
			req:  requests.ListConversations{ListParams: common.ListParams{Page: 1, PageSize: 20}},
			setup: func(repo *repomocks.MockConversationRepository) {
				repo.On("ListByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{Limit: 20, Offset: 0}).
					Return(nil, nil).Once()
				repo.On("CountByUser", mock.Anything, userID, repositories.ConversationHistoryFilter{Limit: 20, Offset: 0}).
					Return(int64(0), errors.New("boom")).Once()
			},
			wantStatus: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, _, _, _ := newService(t)
			tt.setup(repo)

			got, total, err := svc.List(context.Background(), userID, tt.req)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, tt.wantLen)
			require.Equal(t, tt.wantTotal, total)
		})
	}
}
