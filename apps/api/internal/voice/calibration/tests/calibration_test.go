package tests

import (
	"testing"

	"github.com/stretchr/testify/assert"

	"engflex-api/internal/voice/calibration"
)

func TestCalibrationScore(t *testing.T) {
	c := calibration.Calibration{
		Fitted:    true,
		Intercept: 5,
		Weights: map[string]float64{
			calibration.PhoneErrorRate: -2,
			calibration.LogLength:      -1,
			calibration.WordErrorRate:  -3,
		},
		Means: map[string]float64{calibration.PhoneErrorRate: 0.1, calibration.LogLength: 0},
		SDs:   map[string]float64{calibration.PhoneErrorRate: 0.05, calibration.LogLength: 0.2},
		Knots: []calibration.RatingKnot{{Rating: 0, Score: 0}, {Rating: 10, Score: 100}},
	}
	tests := []struct {
		name string
		f    calibration.Features
		want float64
	}{
		{
			name: "standardized ridge then identity knots",
			// zPER=(0.2-0.1)/0.05=2 → -4; zLen=(0.2)/0.2=1 → -1; rating=0.
			f:    calibration.Features{PhoneErrorRate: 0.2, LogLength: 0.2, LogLengthKnown: true},
			want: 0,
		},
		{
			name: "intercept-only rating scales by knots",
			// rating 5 → 50.
			f:    calibration.Features{PhoneErrorRate: 0.1},
			want: 50,
		},
		{
			name: "knots clamp below and above",
			// rating 15 → 100; rating -5 → 0.
			f:    calibration.Features{PhoneErrorRate: -0.15},
			want: 100,
		},
		{
			name: "zero SD contributes nothing",
			// WordErrorRate has a weight but no SD → z=0; rating stays 5.
			f:    calibration.Features{PhoneErrorRate: 0.1, WordErrorRate: 1000},
			want: 50,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.InDelta(t, tt.want, c.Score(tt.f), 0.01)
		})
	}
}

func TestCalibrationAffineModel(t *testing.T) {
	c := calibration.Calibration{
		Fitted:    true,
		Model:     "affine",
		Slope:     0.5,
		Intercept: 20,
		Knots:     []calibration.RatingKnot{{Rating: 0, Score: 0}, {Rating: 10, Score: 100}},
	}
	tests := []struct {
		name string
		f    calibration.Features
		want float64
	}{
		{
			name: "linear upstream score",
			// 0.5*80 + 20 = 60
			f:    calibration.Features{UpstreamScore: 80},
			want: 60,
		},
		{
			name: "clamps high score",
			// 0.5*200 + 20 = 120 -> 100
			f:    calibration.Features{UpstreamScore: 200},
			want: 100,
		},
		{
			name: "clamps low score",
			// 0.5*(-100) + 20 = -30 -> 0
			f:    calibration.Features{UpstreamScore: -100},
			want: 0,
		},
		{
			name: "rounds to two decimals",
			// 0.5*1.234 + 20 = 20.617 -> 20.62
			f:    calibration.Features{UpstreamScore: 1.234},
			want: 20.62,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.InDelta(t, tt.want, c.Score(tt.f), 0.0001)
		})
	}
}

func TestCalibrationNotFittedIsZero(t *testing.T) {
	assert.Zero(t, (calibration.Calibration{}).Score(calibration.Features{PhoneErrorRate: 1}))
	assert.True(t, calibration.Default.Fitted, "the checked-in model is the benchmark-generated fit")
}
