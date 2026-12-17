package requests

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
)

func tagRule(t *testing.T, typ reflect.Type, field, rule string) int {
	t.Helper()
	sf, ok := typ.FieldByName(field)
	require.True(t, ok, "field %s.%s missing", typ.Name(), field)
	for part := range strings.SplitSeq(sf.Tag.Get("binding"), ",") {
		if value, found := strings.CutPrefix(part, rule+"="); found {
			n, err := strconv.Atoi(value)
			require.NoError(t, err, "unparseable %s tag on %s", rule, field)
			return n
		}
	}
	t.Fatalf("rule %s missing on %s", rule, field)
	return 0
}

func TestAddUserVocabularyWordBindingLimits(t *testing.T) {
	typ := reflect.TypeOf(AddUserVocabularyWord{})
	require.Equal(t, common.TermMaxLength, tagRule(t, typ, "Term", "max"))
	require.Equal(t, common.MeaningMaxLength, tagRule(t, typ, "Definition", "max"))
}

// The relearn batch cap is the binding tag's max; it must stay the common
// constant so the service-side guard and the HTTP guard cannot drift.
func TestRelearnReviewsBindingLimits(t *testing.T) {
	typ := reflect.TypeOf(RelearnReviews{})
	require.Equal(t, common.MaxRelearnWords, tagRule(t, typ, "ItemIDs", "max"))
	require.Equal(t, 1, tagRule(t, typ, "ItemIDs", "min"))
}

func TestWordAudioBindingLimits(t *testing.T) {
	typ := reflect.TypeOf(WordAudio{})
	require.Equal(t, common.TermMaxLength, tagRule(t, typ, "Term", "max"))
}
