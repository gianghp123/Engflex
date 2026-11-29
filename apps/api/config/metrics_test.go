package config

import (
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLoadMetricsConfig(t *testing.T) {
	tests := []struct {
		name   string
		set    bool
		value  string
		wanted string
	}{
		{name: "unset uses the internal default", set: false, wanted: ":9091"},
		{name: "explicit empty disables the listener", set: true, value: "", wanted: ""},
		{name: "explicit address wins", set: true, value: ":9999", wanted: ":9999"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.set {
				t.Setenv("METRICS_ADDR", tt.value)
			} else {
				t.Setenv("METRICS_ADDR", "placeholder")
				assert.NoError(t, os.Unsetenv("METRICS_ADDR"))
			}

			assert.Equal(t, tt.wanted, LoadMetricsConfig().Addr)
		})
	}
}
