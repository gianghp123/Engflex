package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/modules/conversations/schemas"
)

func TestNormalizeSessionSummaryEvidence(t *testing.T) {
	objs := []models.ScenarioObjective{{ID: 1, Label: "Greet", Hint: "Say hello"}}
	reply := func(evidence string) schemas.SessionSummaryLLM {
		return schemas.SessionSummaryLLM{
			Takeaways: []string{"Clear greeting.", "Say more next time."},
			Objectives: []schemas.ObjectiveVerdict{
				{ID: 1, Status: "done", Evidence: evidence},
			},
			LevelNote: "A2 start.",
		}
	}
	tests := []struct {
		name       string
		transcript string
		evidence   string
		wantErr    bool
	}{
		{
			name:       "exact quote matches",
			transcript: "hello i'm lan\n",
			evidence:   "hello i'm lan",
		},
		{
			name:       "capitalization and punctuation drift still matches",
			transcript: "hello i'm lan\n",
			evidence:   "Hello, I’m Lan.",
		},
		{
			name:       "whitespace drift still matches",
			transcript: "i  would like\ncoffee",
			evidence:   "I would like coffee",
		},
		{
			name:       "paraphrased evidence is rejected",
			transcript: "hello i'm lan\n",
			evidence:   "my name is lan",
			wantErr:    true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := schemas.NormalizeSessionSummary(reply(tt.evidence), objs, tt.transcript)
			if tt.wantErr {
				require.Error(t, err)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.Len(t, got.Objectives, 1)
			assert.Equal(t, tt.evidence, got.Objectives[0].Evidence)
		})
	}
}
