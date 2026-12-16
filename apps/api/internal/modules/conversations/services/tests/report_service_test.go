package tests

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/conversations/dtos/requests"
	"engflex-api/internal/modules/conversations/services"
)

func reportConversation() *models.Conversation {
	return &models.Conversation{
		ID: "00000000-0000-0000-0000-000000000101", UserID: "user_1",
		Mode: enums.ConversationModeFreeTalk, Status: enums.ConversationStatusLive,
	}
}

func TestCreateReportIdempotentAndOwned(t *testing.T) {
	const convID = "00000000-0000-0000-0000-000000000101"
	const eventID = "00000000-0000-0000-0000-0000000000e1"
	tests := []struct {
		name       string
		conv       *models.Conversation
		convErr    error
		existing   *models.ConversationReport
		usageEvent *models.UsageEvent
		usageErr   error
		wantStatus int
		wantID     string
	}{
		{
			name:   "creates a new report",
			conv:   reportConversation(),
			wantID: "r-new",
		},
		{
			name:     "duplicate client event returns existing",
			existing: &models.ConversationReport{ID: "r1", UserID: "user_1", ClientEventID: eventID},
			wantID:   "r1",
		},
		{
			name: "another user's conversation is 404",
			conv: &models.Conversation{
				ID: convID, UserID: "user_2", Mode: enums.ConversationModeFreeTalk,
				Status: enums.ConversationStatusLive,
			},
			wantStatus: 404,
		},
		{
			name:       "deleted conversation with a usage event is reportable",
			convErr:    gorm.ErrRecordNotFound,
			usageEvent: &models.UsageEvent{UserID: "user_1", RefType: enums.UsageRefTypeConversation, RefID: convID},
			wantID:     "r-new",
		},
		{
			name:       "deleted conversation without a usage event is 404",
			convErr:    gorm.ErrRecordNotFound,
			usageErr:   gorm.ErrRecordNotFound,
			wantStatus: 404,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reports := repomocks.NewMockConversationReportRepository(t)
			convs := repomocks.NewMockConversationRepository(t)
			events := repomocks.NewMockUsageEventRepository(t)
			if tt.existing != nil {
				reports.EXPECT().GetByClientEvent(mock.Anything, "user_1", eventID).Return(tt.existing, nil).Once()
			} else {
				reports.EXPECT().GetByClientEvent(mock.Anything, "user_1", eventID).Return(nil, gorm.ErrRecordNotFound).Once()
				convs.EXPECT().GetByID(mock.Anything, convID).Return(tt.conv, tt.convErr).Once()
				if tt.convErr != nil {
					events.EXPECT().GetByRef(mock.Anything, enums.UsageRefTypeConversation, convID).
						Return(tt.usageEvent, tt.usageErr).Once()
				}
				if tt.wantID != "" {
					reports.EXPECT().Create(mock.Anything, mock.Anything).
						Run(func(_ context.Context, m *models.ConversationReport) { m.ID = "r-new" }).
						Return(nil).Once()
				}
			}
			svc := services.NewConversationReportService(reports, convs, events, &trackingTx{})
			got, err := svc.Create(context.Background(), "user_1", convID, requests.CreateConversationReport{
				Category: enums.ConversationReportCategorySessionError,
				Message:  "no audio", ClientEventID: eventID,
			})
			if tt.wantStatus != 0 {
				appErr := &common.AppError{}
				require.ErrorAs(t, err, &appErr)
				require.Equal(t, tt.wantStatus, appErr.Status)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantID, got.ID)
		})
	}
}

func TestResolveReport(t *testing.T) {
	const reportID = "00000000-0000-0000-0000-0000000000f1"
	const convID = "00000000-0000-0000-0000-000000000101"
	tests := []struct {
		name   string
		status enums.ConversationReportStatus
	}{
		{name: "resolve with note", status: enums.ConversationReportStatusResolved},
		{name: "dismiss with note", status: enums.ConversationReportStatusDismissed},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reports := repomocks.NewMockConversationReportRepository(t)
			row := &models.ConversationReport{ID: reportID, UserID: "user_1", ConversationID: convID, Status: enums.ConversationReportStatusOpen}
			reports.EXPECT().GetByID(mock.Anything, reportID).Return(row, nil).Once()
			reports.EXPECT().WithTx(mock.Anything).Return(reports).Maybe()
			resolved := *row
			resolved.Status = tt.status
			resolved.AdminNote = "checked"
			reports.EXPECT().Resolve(mock.Anything, reportID, tt.status, "checked", "admin_1").Return(&resolved, nil).Once()
			svc := services.NewConversationReportService(reports, repomocks.NewMockConversationRepository(t),
				repomocks.NewMockUsageEventRepository(t), &trackingTx{})
			got, err := svc.Resolve(context.Background(), "admin_1", reportID, requests.ResolveConversationReport{
				Status: tt.status, AdminNote: "checked",
			})
			require.NoError(t, err)
			assert.Equal(t, tt.status, got.Status)
			assert.Equal(t, "checked", got.AdminNote)
		})
	}
}

func TestResolveReportAlreadyResolved(t *testing.T) {
	reports := repomocks.NewMockConversationReportRepository(t)
	reports.EXPECT().GetByID(mock.Anything, "r1").
		Return(&models.ConversationReport{ID: "r1", Status: enums.ConversationReportStatusResolved}, nil).Once()
	svc := services.NewConversationReportService(reports, repomocks.NewMockConversationRepository(t),
		repomocks.NewMockUsageEventRepository(t), &trackingTx{})
	_, err := svc.Resolve(context.Background(), "admin_1", "r1", requests.ResolveConversationReport{
		Status: enums.ConversationReportStatusResolved,
	})
	requireAppError(t, err, 409)
}
