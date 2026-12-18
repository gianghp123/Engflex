package tests

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/voice"
)

func TestExtractFeatures(t *testing.T) {
	tests := []struct {
		name    string
		fixture string
		want    map[string]float64
	}{
		{
			name:    "wrong attempt",
			fixture: "container_pronunciation.json",
			want: map[string]float64{
				"phoneErrorRate": 1.125, "wordErrorRate": 1.4286, "flaggedShare": 1,
				"editMean": 1, "meanWrongConfidence": 0.942125, "acousticNorm": 16.55 / 7, "logLength": 0,
			},
		},
		{
			name:    "v2 fixture carries durations",
			fixture: "container_pronunciation_v2.json",
			want: map[string]float64{
				"phoneErrorRate": 1, "wordErrorRate": 1, "flaggedShare": 1,
				"editMean": 1, "meanWrongConfidence": 0.831875, "acousticNorm": 18.981 / 2,
				"logLength": math.Log(1000.0 / 1500.0),
			},
		},
		{
			name:    "clean attempt",
			fixture: "container_pronunciation_clean.json",
			want: map[string]float64{
				"phoneErrorRate": 0.0417, "wordErrorRate": 0.1429, "flaggedShare": 0,
				"editMean": 0, "meanWrongConfidence": 0, "acousticNorm": 0, "logLength": 0,
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, err := voice.ExtractFeaturesFromJSON(readRecorded(t, tt.fixture))
			require.NoError(t, err)
			assert.Equal(t, tt.fixture == "container_pronunciation_v2.json", f.LogLengthKnown)
			assert.InDelta(t, tt.want["phoneErrorRate"], f.PhoneErrorRate, 1e-9)
			assert.InDelta(t, tt.want["wordErrorRate"], f.WordErrorRate, 1e-9)
			assert.InDelta(t, tt.want["flaggedShare"], f.FlaggedShare, 1e-9)
			assert.InDelta(t, tt.want["editMean"], f.EditMean, 1e-9)
			assert.InDelta(t, tt.want["meanWrongConfidence"], f.MeanWrongConfidence, 1e-9)
			assert.InDelta(t, tt.want["acousticNorm"], f.AcousticNorm, 1e-9)
			assert.InDelta(t, tt.want["logLength"], f.LogLength, 1e-9)
		})
	}
}

func TestExtractUpstreamScore(t *testing.T) {
	body := []byte(`{"acoustic_distance":9,"differences":{"phoneme_error_rate":0.2,"word_error_rate":0.4,"expected_phones":[["a"]],"errors":[]}}`)
	f, err := voice.ExtractFeaturesFromJSON(body)
	require.NoError(t, err)
	// acoustic=100*(1-(9-6)/9)=66.6667; 0.3*66.6667 + 0.4*80 + 0.3*60 = 70
	assert.InDelta(t, 70.0, f.UpstreamScore, 1e-9)
}

func TestExtractFeaturesPartialErrors(t *testing.T) {
	body := []byte(`{"acoustic_distance":1,"differences":{"phoneme_error_rate":0.2,"word_error_rate":0.2,"expected_phones":[["a"],["b"],["c"]],"errors":[{"position":1,"phone_distance":1,"phones":[]}]}}`)
	f, err := voice.ExtractFeaturesFromJSON(body)
	require.NoError(t, err)
	assert.InDelta(t, 1.0/3.0, f.EditMean, 1e-9, "unflagged words contribute zero")
}
