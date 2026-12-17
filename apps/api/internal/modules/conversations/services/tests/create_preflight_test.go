package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	accessservices "engflex-api/internal/modules/access/services"
	accessmocks "engflex-api/internal/modules/access/services/mocks"
	"engflex-api/internal/modules/conversations/dtos/requests"
	"engflex-api/internal/modules/conversations/services"
)

func TestCreatePreflight(t *testing.T) {
	scenarioID := "22222222-2222-2222-2222-222222222222"
	deny := accessservices.Decision{
		Allow: false, Code: common.CodeInsufficientCredits,
		Limit: 20, Used: 20, Remaining: 0,
	}
	tests := []struct {
		name         string
		req          requests.StartConversation
		isAdmin      bool
		principal    accessservices.Principal
		principalErr error
		decision     accessservices.Decision
		wantStatus   int
		wantCreated  bool
	}{
		{
			name:       "free talk denied before insert",
			req:        requests.StartConversation{Mode: enums.ConversationModeFreeTalk},
			principal:  accessservices.Principal{UserID: userID, Plan: enums.PlanKeyFree},
			decision:   deny,
			wantStatus: 429,
		},
		{
			name:       "roleplay denied before insert",
			req:        requests.StartConversation{Mode: enums.ConversationModeRoleplay, ScenarioID: &scenarioID},
			principal:  accessservices.Principal{UserID: userID, Plan: enums.PlanKeyFree},
			decision:   deny,
			wantStatus: 429,
		},
		{
			name:        "admin bypasses a denial",
			req:         requests.StartConversation{Mode: enums.ConversationModeFreeTalk},
			isAdmin:     true,
			principal:   accessservices.Principal{UserID: userID, Plan: enums.PlanKeyFree, IsAdmin: true},
			decision:    deny,
			wantCreated: true,
		},
		{
			name:         "policy outage fails closed",
			req:          requests.StartConversation{Mode: enums.ConversationModeFreeTalk},
			principalErr: common.ServiceUnavailable("policy unavailable"),
			wantStatus:   503,
		},
		{
			name:        "sufficient credits creates",
			req:         requests.StartConversation{Mode: enums.ConversationModeFreeTalk},
			principal:   accessservices.Principal{UserID: userID, Plan: enums.PlanKeyFree},
			decision:    accessservices.Decision{Allow: true},
			wantCreated: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := accessmocks.NewMockPolicyDecider(t)
			policy.EXPECT().Principal(mock.Anything, userID, tt.isAdmin).
				Return(tt.principal, tt.principalErr).Once()
			if tt.principalErr == nil {
				action := accessservices.ActionFreeTalkStart
				if tt.req.Mode == enums.ConversationModeRoleplay {
					action = accessservices.ActionScenarioStart
				}
				policy.EXPECT().Decide(mock.Anything, userID, tt.isAdmin, action).
					Return(tt.decision, nil).Once()
			}

			svc, repo, _, _, _ := newServiceWithAccess(t, &services.AccessDependencies{
				Policy: policy, Tx: &trackingTx{},
			})
			if tt.wantCreated {
				repo.EXPECT().CreateGuardingActive(mock.Anything, mock.MatchedBy(func(m *models.Conversation) bool {
					return m.UserID == userID && m.Status == enums.ConversationStatusPending
				})).Return(nil, nil, nil).Once()
			}

			_, err := svc.Create(context.Background(), userID, tt.isAdmin, tt.req)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				repo.AssertNotCalled(t, "CreateGuardingActive", mock.Anything, mock.Anything)
				return
			}
			require.NoError(t, err)
		})
	}
}
