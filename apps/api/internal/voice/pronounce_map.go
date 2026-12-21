package voice

import (
	"encoding/json"
	"math"

	"engflex-api/internal/modules/conversations/dtos/responses"
	"engflex-api/internal/voice/calibration"
)

// maxPronounceCurvePoints caps every contour the panel draws. The container
// returns full-resolution vectors; the wire carries at most this many points.
const maxPronounceCurvePoints = 120

// containerPhone is one misheard phone inside a flagged word. Keys follow the
// container's raw shape (expected/heard), not the wire DTOs.
type containerPhone struct {
	Expected   string  `json:"expected"`
	Heard      string  `json:"heard"`
	Confidence float64 `json:"confidence"`
}

// containerWordError is one entry of the raw differences.errors list.
// Actual is any: the phone path carries a string, the word path carries null
// (or omits the key) — both map to "".
type containerWordError struct {
	Word          string           `json:"word"`
	Expected      string           `json:"expected"`
	Actual        any              `json:"actual"`
	Position      int              `json:"position"`
	PhoneDistance float64          `json:"phone_distance"`
	Confidence    float64          `json:"confidence"`
	Phones        []containerPhone `json:"phones"`
}

type containerDifferences struct {
	PhonemeErrorRate  float64              `json:"phoneme_error_rate"`
	WordErrorRate     float64              `json:"word_error_rate"`
	Errors            []containerWordError `json:"errors"`
	ExpectedVector    []float64            `json:"expected_vector"`
	TranscribedVector []float64            `json:"transcribed_vector"`
	WordsWithErrors   []string             `json:"words_with_errors"`
	ExpectedPhones    [][]string           `json:"expected_phones"`
}

type containerProsody struct {
	F0     []float64 `json:"f0"`
	Energy []float64 `json:"energy"`
}

// containerAssessment is the raw POST /pronunciation reply: no envelope.
type containerAssessment struct {
	AcousticDistance    float64              `json:"acoustic_distance"`
	ReferenceDurationMS int                  `json:"reference_duration_ms"`
	LearnerDurationMS   int                  `json:"learner_duration_ms"`
	Transcribe          string               `json:"transcribe"`
	Differences         containerDifferences `json:"differences"`
	Prosody             containerProsody     `json:"prosody"`
	Feedback            string               `json:"feedback"`
}

// containerPhonemes is the raw POST /phonemes reply: the token each word owns.
type containerPhonemes struct {
	Phonemes []string `json:"phonemes"`
	Words    []string `json:"words"`
}

// ExtractFeatures computes the D11 v1 feature set from the raw assessment.
// Missing fields degrade deterministically to zero; durations absent (old
// containers) make LogLength 0 rather than a panic or an infinite value.
func ExtractFeatures(a containerAssessment) calibration.Features {
	diffs := a.Differences
	words := len(diffs.ExpectedPhones)
	flagged := len(diffs.WordsWithErrors)
	flaggedShare := 0.0
	if words > 0 {
		flaggedShare = float64(flagged) / float64(words)
	}

	// D11 editMean: mean over ALL expected words; unflagged words contribute
	// zero, so one bad word in ten is 0.1 rather than 1.0.
	editTotal := 0.0
	if words > 0 {
		distances := make(map[int]float64, len(diffs.Errors))
		for _, entry := range diffs.Errors {
			distances[entry.Position] = entry.PhoneDistance
		}
		for index, phones := range diffs.ExpectedPhones {
			denom := len(phones)
			if denom < 1 {
				denom = 1
			}
			editTotal += math.Min(1, distances[index]/float64(denom))
		}
	}
	editMean := 0.0
	if words > 0 {
		editMean = editTotal / float64(words)
	}

	confidenceSum := 0.0
	confidenceCount := 0
	for _, entry := range diffs.Errors {
		for _, phone := range entry.Phones {
			if phone.Expected == phone.Heard {
				continue
			}
			confidenceSum += phone.Confidence
			confidenceCount++
		}
	}
	meanWrongConfidence := 0.0
	if confidenceCount > 0 {
		meanWrongConfidence = confidenceSum / float64(confidenceCount)
	}

	acousticNorm := 0.0
	if words > 0 {
		acousticNorm = a.AcousticDistance / float64(words)
	}
	logLength := 0.0
	logLengthKnown := a.ReferenceDurationMS > 0 && a.LearnerDurationMS > 0
	if logLengthKnown {
		logLength = math.Log(float64(a.LearnerDurationMS) / float64(a.ReferenceDurationMS))
	}

	return calibration.Features{
		PhoneErrorRate:      diffs.PhonemeErrorRate,
		WordErrorRate:       diffs.WordErrorRate,
		FlaggedShare:        flaggedShare,
		EditMean:            editMean,
		MeanWrongConfidence: meanWrongConfidence,
		AcousticNorm:        acousticNorm,
		LogLength:           logLength,
		LogLengthKnown:      logLengthKnown,
		UpstreamScore: calibration.UpstreamScore(
			a.AcousticDistance,
			diffs.PhonemeErrorRate,
			diffs.WordErrorRate,
		),
	}
}

// downsampleCurve keeps short contours whole and strides long ones to at most
// maxPronounceCurvePoints, first frame kept. Never returns nil: the contracts
// say arrays, so JSON must emit [] never null.
func downsampleCurve(values []float64) []float64 {
	out := append([]float64{}, values...)
	if len(out) <= maxPronounceCurvePoints {
		return out
	}
	step := (len(out) + maxPronounceCurvePoints - 1) / maxPronounceCurvePoints
	kept := make([]float64, 0, maxPronounceCurvePoints)
	for i := 0; i < len(out); i += step {
		kept = append(kept, out[i])
	}
	return kept
}

// groupReferencePhones folds /phonemes tokens into one entry per word:
// consecutive runs of the same word merge (same word, same phones is
// display-equivalent), multi-token words concatenate. Never returns nil.
func groupReferencePhones(phonemes, words []string) []responses.ReferencePhone {
	out := []responses.ReferencePhone{}
	for i, word := range words {
		token := ""
		if i < len(phonemes) {
			token = phonemes[i]
		}
		if n := len(out); n > 0 && out[n-1].Word == word {
			out[n-1].Phones += token
			continue
		}
		out = append(out, responses.ReferencePhone{Word: word, Phones: token})
	}
	return out
}

// unrecognizedPhonemeErrorRate is the phone-model mismatch ceiling: at or
// above it the phone recognizer did not actually hear the reference sentence
// (near-total edit distance), so a calibrated score and per-word coaching have
// no meaning. Word-level ASR (word_error_rate) is deliberately NOT part of
// this gate: it is unreliable on learner speech and short sentences, and its
// hallucinations used to hard-zero recognized takes.
const unrecognizedPhonemeErrorRate = 0.8

func isUnrecognized(diffs containerDifferences) bool {
	return len(diffs.ExpectedPhones) == 0 || diffs.PhonemeErrorRate >= unrecognizedPhonemeErrorRate
}

func heardString(v any) string {
	s, _ := v.(string)
	return s
}

// mapContainerAssessment ports the old Python mapper onto the wire DTO. A
// missing differences object yields zero values, never a panic; every list
// stays non-nil so JSON emits [].
func mapContainerAssessment(assessmentRaw, phonemesRaw []byte) (*responses.PronounceResult, error) {
	var assessment containerAssessment
	if err := json.Unmarshal(assessmentRaw, &assessment); err != nil {
		return nil, err
	}
	var phonemes containerPhonemes
	if err := json.Unmarshal(phonemesRaw, &phonemes); err != nil {
		return nil, err
	}

	diffs := assessment.Differences
	unrecognized := isUnrecognized(diffs)
	errors := []responses.MispronouncedWord{}
	feedback := assessment.Feedback
	if !unrecognized {
		for _, entry := range diffs.Errors {
			phones := []responses.PhoneDetail{}
			for _, p := range entry.Phones {
				phones = append(phones, responses.PhoneDetail{
					Expected:   p.Expected,
					Heard:      p.Heard,
					Confidence: p.Confidence,
				})
			}
			errors = append(errors, responses.MispronouncedWord{
				Word:       entry.Word,
				Expected:   entry.Expected,
				Heard:      heardString(entry.Actual),
				Confidence: entry.Confidence,
				Phones:     phones,
			})
		}
	} else {
		feedback = ""
	}

	// Unrecognized takes stay at the floor with no diagnosis: the phone model
	// did not hear the reference, so neither a calibrated score nor per-word
	// errors/tips are meaningful.
	score := 0.0
	if !unrecognized {
		score = calibration.CalibratedScore(ExtractFeatures(assessment))
		// The calibrated model reproduces SpeechOcean762's generous holistic
		// human ratings, so its low tail over-rewards low-match takes (e.g.
		// PER 0.52 -> ~69). Cap the overall score at squared phone accuracy:
		// 90% sounds right -> max 81, 70% -> 49, 50% -> 25. It can never
		// claim more than the phones actually recognized, and the square
		// makes low-match takes land in the low bands. Word-level ASR (WER)
		// is deliberately not used for the cap: it is unreliable on learner
		// speech.
		phoneAccuracy := 100 * (1 - diffs.PhonemeErrorRate)
		maxByPhones := math.Max(0, math.Round(phoneAccuracy*phoneAccuracy)/100)
		if score > maxByPhones {
			score = maxByPhones
		}
	}
	return &responses.PronounceResult{
		Score:            score,
		Unrecognized:     unrecognized,
		Transcription:    assessment.Transcribe,
		PhonemeErrorRate: diffs.PhonemeErrorRate,
		WordErrorRate:    diffs.WordErrorRate,
		AcousticDistance: assessment.AcousticDistance,
		Errors:           errors,
		Prosody: responses.Prosody{
			F0:     downsampleCurve(assessment.Prosody.F0),
			Energy: downsampleCurve(assessment.Prosody.Energy),
		},
		ModelCurve:      downsampleCurve(diffs.ExpectedVector),
		LearnerCurve:    downsampleCurve(diffs.TranscribedVector),
		ReferencePhones: groupReferencePhones(phonemes.Phonemes, phonemes.Words),
		Feedback:        feedback,
	}, nil
}

// ExtractFeaturesFromJSON decodes a recorded /pronunciation reply and extracts
// its features; the fixture tests and benchmarks use this seam.
func ExtractFeaturesFromJSON(raw []byte) (calibration.Features, error) {
	var a containerAssessment
	if err := json.Unmarshal(raw, &a); err != nil {
		return calibration.Features{}, err
	}
	return ExtractFeatures(a), nil
}
