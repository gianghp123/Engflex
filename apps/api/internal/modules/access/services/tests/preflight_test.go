package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	accessservices "engflex-api/internal/modules/access/services"
	accessmocks "engflex-api/internal/modules/access/services/mocks"
)

func TestPreflight(t *testing.T) {
	action := accessservices.ActionFreeTalkStart
	tests := []struct {
		name         string
		principal    accessservices.Principal
		principalErr error
		decision     accessservices.Decision
		decideErr    error
		wantStatus   int
	}{
		{
			name:      "allowed",
			principal: accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree},
			decision:  accessservices.Decision{Allow: true},
		},
		{
			name:      "denied insufficient credits",
			principal: accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree},
			decision: accessservices.Decision{
				Allow: false, Code: common.CodeInsufficientCredits,
				Limit: 20, Used: 20, Remaining: 0,
			},
			wantStatus: 429,
		},
		{
			name:      "admin bypasses a denial-shaped decision",
			principal: accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree, IsAdmin: true},
			decision:  accessservices.Decision{Allow: false, Code: common.CodeInsufficientCredits},
		},
		{
			name:         "principal outage fails closed",
			principalErr: common.ServiceUnavailable("policy unavailable"),
			wantStatus:   503,
		},
		{
			name:       "decide outage fails closed",
			principal:  accessservices.Principal{UserID: "user_1", Plan: enums.PlanKeyFree},
			decideErr:  common.ServiceUnavailable("policy unavailable"),
			wantStatus: 503,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := accessmocks.NewMockPolicyDecider(t)
			policy.EXPECT().Principal(mock.Anything, "user_1", false).
				Return(tt.principal, tt.principalErr).Once()
			if tt.principalErr == nil {
				policy.EXPECT().Decide(mock.Anything, "user_1", false, action).
					Return(tt.decision, tt.decideErr).Once()
			}
			err := accessservices.Preflight(context.Background(), policy, "user_1", false, action)
			if tt.wantStatus != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.wantStatus, appErr.Status)
				return
			}
			require.NoError(t, err)
		})
	}

	// A nil policy is a wiring/test shortcut: the consuming mutation still
	// enforces at Reserve, so the preflight is a no-op rather than a crash.
	require.NoError(t, accessservices.Preflight(context.Background(), nil, "user_1", false, action))
}
