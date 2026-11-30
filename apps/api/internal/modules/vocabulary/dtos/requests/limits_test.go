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

func TestVocabularySourceBindingCoversEveryMember(t *testing.T) {
	sf, ok := reflect.TypeOf(SaveUserVocabulary{}).FieldByName("SourceType")
	require.True(t, ok)
	tag := sf.Tag.Get("binding")
	for _, member := range []string{"lesson", "conversation", "video", "manual", "story"} {
		require.Contains(t, tag, member, "SaveUserVocabulary.SourceType must accept %s", member)
	}
	addSf, ok := reflect.TypeOf(AddUserVocabularyWord{}).FieldByName("SourceType")
	require.True(t, ok)
	addTag := addSf.Tag.Get("binding")
	for _, member := range []string{"lesson", "conversation", "video", "manual", "story"} {
		require.Contains(t, addTag, member, "AddUserVocabularyWord.SourceType must accept %s", member)
	}
}
