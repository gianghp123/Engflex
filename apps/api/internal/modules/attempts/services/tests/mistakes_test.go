package tests

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/attempts/dtos/requests"
	"engflex-api/internal/modules/attempts/services"
)

func TestErrorStatsService_Mistakes_PaginatesAndFilters(t *testing.T) {
	feedbacks := repomocks.NewMockFeedbackRepository(t)
	attempts := repomocks.NewMockAttemptRepository(t)
	svc := services.NewErrorStatsService(feedbacks, attempts)
	feedbacks.On("ListRecentByUser", mock.Anything, "user_1", 200).Return([]*models.Feedback{
		{
			Payload: models.TurnFeedback{Spans: []models.AnalysisSpan{{
				Text: "go", Correction: "went",
				ErrorType: enums.ErrorTypeVerbTense, Status: enums.SpanStatusIncorrect,
			}}},
			CreatedAt: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC),
		},
	}, nil).Once()
	attempts.On("ListRecentByUser", mock.Anything, "user_1", 50).
		Return([]*models.Attempt{}, nil).Once()

	rows, total, err := svc.Mistakes(context.Background(), "user_1", requests.ListMistakes{
		Page: 1, PageSize: 1, Source: "feedback",
	})
	require.NoError(t, err)
	assert.Equal(t, int64(1), total)
	require.Len(t, rows, 1)
	assert.Equal(t, "feedback", rows[0].Source)
}
