package tests

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/modules/conversations/schemas"
)

func dialogueTurns() []*models.ConversationTurn {
	return []*models.ConversationTurn{
		{Position: 1, Role: enums.TurnRoleAI, Text: "Hi there! What can I get for you today?"},
		{Position: 2, Role: enums.TurnRoleUser, Text: "hello what are the best seller in here"},
		{Position: 3, Role: enums.TurnRoleAI, Text: "A matcha latte coming right up. Small, medium, or large?"},
		{Position: 4, Role: enums.TurnRoleUser, Text: "medium please"},
	}
}

func TestSummarizeSendsFullDialogue(t *testing.T) {
	tests := []struct {
		name   string
		turns  []*models.ConversationTurn
		prompt func(t *testing.T, content string)
	}{
		{
			name:  "partner and learner turns reach the prompt in order",
			turns: dialogueTurns(),
			prompt: func(t *testing.T, content string) {
				first := strings.Index(content, "Partner: Hi there! What can I get for you today?")
				second := strings.Index(content, "Learner: hello what are the best seller in here")
				third := strings.Index(content, "Partner: A matcha latte coming right up. Small, medium, or large?")
				fourth := strings.Index(content, "Learner: medium please")
				require.GreaterOrEqual(t, first, 0)
				require.Greater(t, second, first)
				require.Greater(t, third, second)
				require.Greater(t, fourth, third)
			},
		},
		{
			name: "unknown role is skipped",
			turns: []*models.ConversationTurn{
				{Position: 1, Role: enums.TurnRole(""), Text: "stray line"},
				{Position: 2, Role: enums.TurnRoleUser, Text: "hello"},
			},
			prompt: func(t *testing.T, content string) {
				assert.NotContains(t, content, "stray line")
				assert.Contains(t, content, "Learner: hello")
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turns, llm := newSummaryService(t)
			repo.EXPECT().GetByID(mock.Anything, convID).Return(endedConversation(), nil).Once()
			turns.EXPECT().ListTurnsWithFeedback(mock.Anything, convID).Return(tt.turns, nil).Once()
			var content string
			llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
				Run(func(_ context.Context, messages llmMessages, output any, _ string, _ map[string]any) {
					content = messages[0].Content
					*output.(*schemas.SessionSummaryLLM) = schemas.SessionSummaryLLM{
						Takeaways:  []string{"Clear greeting.", "Ask for the bill next time."},
						Objectives: []schemas.ObjectiveVerdict{{ID: 1, Status: "done", Evidence: "hello"}},
						LevelNote:  "A2 start.",
					}
				}).Return(nil).Once()
			repo.EXPECT().Update(mock.Anything, mock.Anything).Return(nil).Once()

			got, err := svc.Summarize(context.Background(), userID, convID, "en", false)

			require.NoError(t, err)
			require.NotNil(t, got)
			tt.prompt(t, content)
		})
	}
}

func TestSummarizeRejectsNonLearnerDialogue(t *testing.T) {
	partnerReply := schemas.SessionSummaryLLM{
		Takeaways: []string{"Clear greeting.", "Ask for the bill next time."},
		Objectives: []schemas.ObjectiveVerdict{{
			ID:       1,
			Status:   "done",
			Evidence: "Hi there! What can I get for you today?",
		}},
		LevelNote: "A2 start.",
	}
	tests := []struct {
		name       string
		turns      []*models.ConversationTurn
		reply      schemas.SessionSummaryLLM
		wantStatus int
	}{
		{
			name: "evidence quoted from the partner is rejected",
			turns: []*models.ConversationTurn{
				{Position: 1, Role: enums.TurnRoleAI, Text: "Hi there! What can I get for you today?"},
				{Position: 2, Role: enums.TurnRoleUser, Text: "hello"},
			},
			reply:      partnerReply,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name: "partner-only turns cannot be summarized",
			turns: []*models.ConversationTurn{
				{Position: 1, Role: enums.TurnRoleAI, Text: "Hi there! What can I get for you today?"},
			},
			wantStatus: http.StatusUnprocessableEntity,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			svc, repo, turns, llm := newSummaryService(t)
			repo.EXPECT().GetByID(mock.Anything, convID).Return(endedConversation(), nil).Once()
			turns.EXPECT().ListTurnsWithFeedback(mock.Anything, convID).Return(tt.turns, nil).Once()
			if tt.wantStatus == http.StatusServiceUnavailable {
				llm.EXPECT().CompleteStructured(mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Run(func(_ context.Context, _ llmMessages, output any, _ string, _ map[string]any) {
						*output.(*schemas.SessionSummaryLLM) = tt.reply
					}).Return(nil).Once()
			} else {
				llm.AssertNotCalled(t, "CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything)
			}

			got, err := svc.Summarize(context.Background(), userID, convID, "en", false)

			requireAppError(t, err, tt.wantStatus)
			assert.Nil(t, got)
		})
	}
}
