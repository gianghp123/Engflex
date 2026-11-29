package config

import "os"

// MetricsConfig holds the internal Prometheus listener settings.
// The API port is publicly routed, so metrics MUST NOT share it.
type MetricsConfig struct {
	// Addr is the listen address for the internal /metrics server
	// (e.g. ":9091"). An empty value disables the listener.
	Addr string
}

// LoadMetricsConfig reads METRICS_ADDR (default ":9091"). An explicitly empty
// value disables the listener, so this uses LookupEnv rather than GetEnv
// (which treats empty as unset).
func LoadMetricsConfig() MetricsConfig {
	addr, ok := os.LookupEnv("METRICS_ADDR")
	if !ok {
		addr = ":9091"
	}
	return MetricsConfig{Addr: addr}
}
