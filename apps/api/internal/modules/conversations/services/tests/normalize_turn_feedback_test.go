package tests

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/modules/conversations/services"
)

func TestNormalizeTurnFeedback(t *testing.T) {
	relevant := models.Relevance{Status: enums.RelevanceRelevant}
	feedback := func(corrected string, spans []models.AnalysisSpan) models.TurnFeedback {
		return models.TurnFeedback{Corrected: corrected, Spans: spans, Relevance: relevant, Tip: "tip"}
	}
	span := func(text string, occurrence int, status enums.SpanStatus, correction string) models.AnalysisSpan {
		return models.AnalysisSpan{
			Text: text, Occurrence: occurrence, Status: status,
			ErrorType: enums.ErrorTypeOther, Correction: correction, Reason: "reason",
		}
	}

	tests := []struct {
		name          string
		fb            models.TurnFeedback
		source        string
		wantStatus    int
		wantSpans     int
		wantCorrected string
	}{
		{
			name: "drops a capitalization-only span and restores the spoken transcript",
			fb: feedback("I'm fine, thank you, and you?", []models.AnalysisSpan{
				span("i'm", 1, enums.SpanStatusIncorrect, "I'm"),
				span("thank you and you", 1, enums.SpanStatusAwkward, "thank you, and you?"),
			}),
			source: "i'm fine, thank you and you", wantSpans: 0,
			wantCorrected: "i'm fine, thank you and you",
		},
		{
			name:   "keeps a span that changes words",
			fb:     feedback("I went yesterday.", []models.AnalysisSpan{span("go", 1, enums.SpanStatusIncorrect, "went")}),
			source: "I go yesterday.", wantSpans: 1, wantCorrected: "I went yesterday.",
		},
		{
			name: "drops a deletion span with empty correction",
			fb: feedback("just i would like medium iced", []models.AnalysisSpan{
				span("and ", 1, enums.SpanStatusIncorrect, ""),
				span("ice", 1, enums.SpanStatusIncorrect, "iced"),
			}),
			source: "just and i would like medium ice", wantSpans: 1,
			wantCorrected: "just i would like medium iced",
		},
		{
			name: "drops an insertion span with empty text",
			fb: feedback("i would like a medium iced", []models.AnalysisSpan{
				span("", 1, enums.SpanStatusIncorrect, "a "),
				span("ice", 1, enums.SpanStatusIncorrect, "iced"),
			}),
			source: "i would like medium ice", wantSpans: 1,
			wantCorrected: "i would like a medium iced",
		},
		{
			name: "nil spans normalize to an empty slice",
			fb:   feedback("I went yesterday.", nil), wantSpans: 0,
		},
		{
			name:       "unknown span status is rejected",
			fb:         feedback("x", []models.AnalysisSpan{span("x", 1, enums.SpanStatus("error"), "y")}),
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:       "occurrence zero is rejected",
			fb:         feedback("x", []models.AnalysisSpan{span("x", 0, enums.SpanStatusIncorrect, "y")}),
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name: "empty corrected is rejected",
			fb:   feedback("", nil), wantStatus: http.StatusBadRequest,
		},
		{
			name: "unknown relevance status is rejected",
			fb: func() models.TurnFeedback {
				f := feedback("I went yesterday.", nil)
				f.Relevance = models.Relevance{}
				return f
			}(),
			wantStatus: http.StatusUnprocessableEntity,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := services.NormalizeTurnFeedback(tt.fb, tt.source)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				assert.Equal(t, models.TurnFeedback{}, got)
				return
			}
			require.NoError(t, err)
			assert.Len(t, got.Spans, tt.wantSpans)
			if tt.wantCorrected != "" {
				assert.Equal(t, tt.wantCorrected, got.Corrected)
			}
		})
	}
}
