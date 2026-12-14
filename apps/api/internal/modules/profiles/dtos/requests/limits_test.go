package requests

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
)

func tagRuleInt(t *testing.T, typ reflect.Type, field, rule string) int {
	t.Helper()
	raw := tagRuleRaw(t, typ, field, rule)
	n, err := strconv.Atoi(raw)
	require.NoError(t, err, "unparseable %s tag on %s", rule, field)
	return n
}

func tagRuleFloat(t *testing.T, typ reflect.Type, field, rule string) float64 {
	t.Helper()
	raw := tagRuleRaw(t, typ, field, rule)
	n, err := strconv.ParseFloat(raw, 64)
	require.NoError(t, err, "unparseable %s tag on %s", rule, field)
	return n
}

func tagRuleRaw(t *testing.T, typ reflect.Type, field, rule string) string {
	t.Helper()
	sf, ok := typ.FieldByName(field)
	require.True(t, ok, "field %s.%s missing", typ.Name(), field)
	for part := range strings.SplitSeq(sf.Tag.Get("binding"), ",") {
		if value, found := strings.CutPrefix(part, rule+"="); found {
			return value
		}
	}
	t.Fatalf("rule %s missing on %s", rule, field)
	return ""
}

// The user_settings CHECK constraints, the common constants and the HTTP
// binding tags are three copies of the same bounds; this pins the tags to
// the constants so they cannot drift.
func TestUpdateUserSettingsBindingLimits(t *testing.T) {
	typ := reflect.TypeOf(UpdateUserSettings{})
	require.Equal(t, common.MinNewPerDay, tagRuleInt(t, typ, "NewPerDay", "min"))
	require.Equal(t, common.MaxNewPerDay, tagRuleInt(t, typ, "NewPerDay", "max"))
	require.Equal(t, common.MinReviewsPerDay, tagRuleInt(t, typ, "ReviewsPerDay", "min"))
	require.Equal(t, common.MaxReviewsPerDay, tagRuleInt(t, typ, "ReviewsPerDay", "max"))
	require.Equal(t, common.MinRequestRetention, tagRuleFloat(t, typ, "RequestRetention", "min"))
	require.Equal(t, common.MaxRequestRetention, tagRuleFloat(t, typ, "RequestRetention", "max"))
	require.Equal(t, common.MinMaximumInterval, tagRuleInt(t, typ, "MaximumInterval", "min"))
	require.Equal(t, common.MaxMaximumInterval, tagRuleInt(t, typ, "MaximumInterval", "max"))
}
