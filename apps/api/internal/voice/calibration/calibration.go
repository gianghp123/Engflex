// Package calibration holds the script-generated score model. It is a leaf:
// voice imports it, never the reverse (pronunciation imports voice).
package calibration

import (
	_ "embed"
	"encoding/json"
	"math"
)

// Feature names are the calibration.json keys.
const (
	PhoneErrorRate      = "phoneErrorRate"
	WordErrorRate       = "wordErrorRate"
	FlaggedShare        = "flaggedShare"
	EditMean            = "editMean"
	MeanWrongConfidence = "meanWrongConfidence"
	AcousticNorm        = "acousticNorm"
	LogLength           = "logLength"
)

// Features is the D11 v1 feature set, computed from the raw /pronunciation
// wire fields our pipeline already carries.
type Features struct {
	PhoneErrorRate      float64
	WordErrorRate       float64
	FlaggedShare        float64
	EditMean            float64
	MeanWrongConfidence float64
	AcousticNorm        float64
	LogLength           float64
	// LogLengthKnown is false for old containers without duration fields; the
	// log-length weight is then skipped instead of treating absence as fast speech.
	LogLengthKnown bool
}

// featureOrder fixes summation order (map iteration made 2-dp rounding drift).
var featureOrder = []string{
	PhoneErrorRate, WordErrorRate, FlaggedShare, EditMean,
	MeanWrongConfidence, AcousticNorm, LogLength,
}

func (f Features) values() map[string]float64 {
	return map[string]float64{
		PhoneErrorRate:      f.PhoneErrorRate,
		WordErrorRate:       f.WordErrorRate,
		FlaggedShare:        f.FlaggedShare,
		EditMean:            f.EditMean,
		MeanWrongConfidence: f.MeanWrongConfidence,
		AcousticNorm:        f.AcousticNorm,
		LogLength:           f.LogLength,
	}
}

// RatingKnot is one point of the piecewise-linear rating→score curve.
type RatingKnot struct {
	Rating float64 `json:"rating"`
	Score  float64 `json:"score"`
}

// Calibration is the script-generated ridge model. A non-fitted file panics at
// startup; the benchmark writes fitted:true only after the held-out gate passes.
type Calibration struct {
	Fitted    bool               `json:"fitted"`
	Intercept float64            `json:"intercept"`
	Weights   map[string]float64 `json:"weights"`
	Means     map[string]float64 `json:"means"`
	SDs       map[string]float64 `json:"sds"`
	Knots     []RatingKnot       `json:"knots"`
}

//go:embed calibration.json
var calibrationJSON []byte

var Default = mustLoad(calibrationJSON)

func mustLoad(raw []byte) Calibration {
	var c Calibration
	if err := json.Unmarshal(raw, &c); err != nil {
		panic("calibration: invalid embedded calibration.json: " + err.Error())
	}
	if !c.Fitted {
		// Fast failure beats silently scoring every learner zero.
		panic("calibration: calibration.json is not fitted; run make benchmark-pronounce")
	}
	return c
}

// Score standardizes each feature, applies the ridge weights, maps the rating
// through the knots, and clips to 0..100. A non-fitted calibration scores 0.
func (c Calibration) Score(f Features) float64 {
	if !c.Fitted || len(c.Knots) == 0 {
		return 0
	}
	rating := c.Intercept
	values := f.values()
	for _, name := range featureOrder {
		if name == LogLength && !f.LogLengthKnown {
			continue
		}
		value := values[name]
		sd := c.SDs[name]
		z := 0.0
		if sd != 0 {
			z = (value - c.Means[name]) / sd
		}
		rating += c.Weights[name] * z
	}
	score := interpolateKnots(c.Knots, rating)
	return math.Round(math.Max(0, math.Min(100, score))*100) / 100
}

func interpolateKnots(knots []RatingKnot, rating float64) float64 {
	if rating <= knots[0].Rating {
		return knots[0].Score
	}
	for i := 1; i < len(knots); i++ {
		if rating <= knots[i].Rating {
			left, right := knots[i-1], knots[i]
			span := right.Rating - left.Rating
			if span == 0 {
				return right.Score
			}
			t := (rating - left.Rating) / span
			return left.Score + t*(right.Score-left.Score)
		}
	}
	return knots[len(knots)-1].Score
}

// CalibratedScore is the production entry point over the embedded model.
func CalibratedScore(f Features) float64 { return Default.Score(f) }
