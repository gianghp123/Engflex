package tests

import (
	"testing"

	"github.com/stretchr/testify/require"

	"engflex-api/internal/utils"
)

func TestParseOptionalTime(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantNil bool
		wantErr bool
	}{
		{name: "empty", raw: "", wantNil: true},
		{name: "valid", raw: "2026-12-01T00:00:00Z"},
		{name: "invalid", raw: "2026-12-01", wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := utils.ParseOptionalTime(tt.raw)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			if tt.wantNil {
				require.Nil(t, got)
				return
			}
			require.NotNil(t, got)
		})
	}
}
