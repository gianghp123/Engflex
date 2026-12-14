package tests

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/gin-gonic/gin/binding"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
)

func TestVocabularyHubFitsOneServerPage(t *testing.T) {
	if common.MaxUserWords > common.MaxPageSize {
		t.Fatalf("MaxUserWords (%d) exceeds MaxPageSize (%d): the vocabulary hub fetches one unfiltered page, so saved words would silently disappear; move the hub to server-side filters before raising the cap",
			common.MaxUserWords, common.MaxPageSize)
	}
}

func TestSavedNoteBindingLimit(t *testing.T) {
	tests := []struct {
		name     string
		payload  map[string]string
		valid    bool
		wantNote bool
	}{
		{name: "missing field"},
		{name: "empty clears note", payload: map[string]string{"note": ""}, valid: true},
		{name: "whitespace clears note", payload: map[string]string{"note": "  "}, valid: true},
		{name: "maximum length", payload: map[string]string{"note": strings.Repeat("ơ", common.NoteMaxLength)}, valid: true, wantNote: true},
		{name: "over maximum", payload: map[string]string{"note": strings.Repeat("ơ", common.NoteMaxLength+1)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			body, err := json.Marshal(tt.payload)
			require.NoError(t, err)
			var req common.UpdateSavedNote
			err = binding.JSON.BindBody(body, &req)
			if !tt.valid {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.wantNote, req.Normalized() != nil)
		})
	}
}

// The web hub fetches the saved list once (no pager). That only holds while a
// single page can carry every word a user may save; if MaxUserWords grows past
// MaxPageSize, older saved words silently disappear from the hub again.
func TestUserVocabularyFitsOnePage(t *testing.T) {
	tests := []struct {
		name     string
		words    int
		pageSize int
	}{
		{name: "word cap fits the maximum page", words: common.MaxUserWords, pageSize: common.MaxPageSize},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.LessOrEqual(t, tt.words, tt.pageSize)
		})
	}
}

// The review loop's caps must stay sane against the schema CHECKs (the two
// must never drift: the DB and the API disagreeing means one rejects what the
// other accepted) and one served session must fit a page.
func TestReviewLoopLimits(t *testing.T) {
	t.Run("bounds match the user_settings CHECKs", func(t *testing.T) {
		require.LessOrEqual(t, common.MinNewPerDay, common.DefaultNewPerDay)
		require.GreaterOrEqual(t, common.MaxNewPerDay, common.DefaultNewPerDay)
		require.LessOrEqual(t, common.MinReviewsPerDay, common.DefaultReviewsPerDay)
		require.GreaterOrEqual(t, common.MaxReviewsPerDay, common.DefaultReviewsPerDay)
		require.LessOrEqual(t, common.MinRequestRetention, common.DefaultRequestRetention)
		require.GreaterOrEqual(t, common.MaxRequestRetention, common.DefaultRequestRetention)
		require.LessOrEqual(t, common.MinMaximumInterval, common.DefaultMaximumInterval)
		require.GreaterOrEqual(t, common.MaxMaximumInterval, common.DefaultMaximumInterval)
	})
	t.Run("queue cap fits the maximum page", func(t *testing.T) {
		require.LessOrEqual(t, common.MaxReviewQueue, common.MaxPageSize)
	})
}
