package requests

import (
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
)

func TestTranslateBindingLimits(t *testing.T) {
	field, ok := reflect.TypeOf(Translate{}).FieldByName("Text")
	require.True(t, ok, "Translate.Text missing")

	limit := 0
	found := false
	for part := range strings.SplitSeq(field.Tag.Get("binding"), ",") {
		value, ok := strings.CutPrefix(part, "max=")
		if !ok {
			continue
		}
		n, err := strconv.Atoi(value)
		require.NoError(t, err, "unparseable max tag on Translate.Text")
		limit, found = n, true
	}
	require.True(t, found, "Translate.Text has no max binding")
	require.Equal(t, common.TranslateTextMaxLength, limit)
}
