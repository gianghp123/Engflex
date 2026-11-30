package config

import (
	"time"

	"engflex-api/internal/utils"
)

// DictionaryConfig drives the IPA lookup provider. The default is the
// keyless Free Dictionary API; BaseURL is configurable so an Oxford client
// can replace it without touching callers.
type DictionaryConfig struct {
	BaseURL       string
	Timeout       time.Duration
	RatePerMinute int
}

// LoadDictionaryConfig reads the dictionary provider settings.
func LoadDictionaryConfig() DictionaryConfig {
	return DictionaryConfig{
		BaseURL:       utils.GetEnv("DICTIONARY_API_URL", "https://api.dictionaryapi.dev/api/v2/entries/en"),
		Timeout:       time.Duration(utils.GetEnvInt("DICTIONARY_TIMEOUT_MS", 5000)) * time.Millisecond,
		RatePerMinute: utils.GetEnvInt("DICTIONARY_RATE_PER_MINUTE", 30),
	}
}
