package requests

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
)

func tagMax(t *testing.T, typ reflect.Type, field, rule string) int {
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

func TestVoiceSettingsBindingMatchesConstants(t *testing.T) {
	typ := reflect.TypeOf(UpdateVoiceSettings{})
	require.Equal(t, common.MaxFreeTalkDurationMin, tagMax(t, typ, "FreeTalkMaxDurationMin", "max"))
}

func TestScenarioDurationBindingMatchesConstants(t *testing.T) {
	create := reflect.TypeOf(CreateScenario{})
	require.Equal(t, common.MaxScenarioDurationMin, tagMax(t, create, "MaxDuration", "max"))

	update := reflect.TypeOf(UpdateScenario{})
	require.Equal(t, common.MaxScenarioDurationMin, tagMax(t, update, "MaxDuration", "max"))
}
