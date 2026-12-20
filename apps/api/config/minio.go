package config

import "engflex-api/internal/utils"

// MinioConfig is the object-storage endpoint admin uploads write to. The
// same instance already serves reads via the web app's /api/media proxy
// (see apps/web/src/routes/api/media/$.ts) — this is the write side.
type MinioConfig struct {
	Endpoint  string
	AccessKey string
	SecretKey string
	UseSSL    bool
	// PublicEndpoint is the host a browser can reach, used only when
	// presigning upload URLs (Endpoint is a docker-network-internal alias
	// in production, unreachable from outside). Defaults to Endpoint, which
	// is already browser-reachable in local dev (both point at localhost).
	PublicEndpoint string
}

func LoadMinioConfig() MinioConfig {
	endpoint := utils.GetEnv("MINIO_ENDPOINT", "http://localhost:9000")
	return MinioConfig{
		Endpoint:       endpoint,
		AccessKey:      utils.GetEnv("MINIO_ROOT_USER", ""),
		SecretKey:      utils.GetEnv("MINIO_ROOT_PASSWORD", ""),
		UseSSL:         false,
		PublicEndpoint: utils.GetEnv("MINIO_PUBLIC_ENDPOINT", endpoint),
	}
}
