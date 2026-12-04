package tests

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/modules/assist/schemas"
)

func TestNormalizeTranslation(t *testing.T) {
	tests := []struct {
		name    string
		in      schemas.Translation
		want    string
		wantErr bool
	}{
		{name: "trims the answer", in: schemas.Translation{Translation: "  Xin chào  "}, want: "Xin chào"},
		{name: "empty is unusable", in: schemas.Translation{Translation: "   "}, wantErr: true},
		{
			name: "caps a runaway answer",
			in:   schemas.Translation{Translation: strings.Repeat("a", 1200)},
			want: strings.Repeat("a", 1000),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := schemas.NormalizeTranslation(tt.in)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got.Translation)
		})
	}
}
