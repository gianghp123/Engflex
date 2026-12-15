package responses

import (
	"time"

	"engflex-api/internal/common/enums"
)

type WordGameWorld struct {
	World int `json:"world"`
	First int `json:"first"`
	Count int `json:"count"`
}

type WordGameProgressEntry struct {
	ChapterOrder  int        `json:"order"`
	Stars         *int       `json:"stars"`
	AvgScore      *float64   `json:"avgScore"`
	BestScore     *float64   `json:"bestScore"`
	TotalAttempts int        `json:"attempts"`
	FirstPassedAt *time.Time `json:"firstPassedAt"`
	LastPassedAt  *time.Time `json:"lastPassedAt"`
}

type WordGameMap struct {
	Worlds   []WordGameWorld         `json:"worlds"`
	Total    int                     `json:"total"`
	Progress []WordGameProgressEntry `json:"progress"`
}

type WordGameChapterCard struct {
	Ord  int                       `json:"order"`
	Text string                    `json:"text"`
	Type enums.WordGameChapterType `json:"type"`
}

type WordGameWorldChapters struct {
	World    int                   `json:"world"`
	Chapters []WordGameChapterCard `json:"chapters"`
}

type WordGameExample struct {
	Ordinal  int    `json:"ordinal"`
	Text     string `json:"text"`
	AudioKey string `json:"audioKey"`
}

type WordGameChapter struct {
	Ord          int                       `json:"order"`
	World        int                       `json:"world"`
	Text         string                    `json:"text"`
	Type         enums.WordGameChapterType `json:"type"`
	Ipa          string                    `json:"ipa"`
	Meaning      string                    `json:"meaning"`
	WordAudioKey string                    `json:"wordAudioKey"`
	Examples     []WordGameExample         `json:"examples"`
}

type WordGameRun struct {
	Attempts int `json:"attempts"`
	Correct  int `json:"correct"`
}

type WordGameChapterResponse struct {
	Chapter  WordGameChapter        `json:"chapter"`
	Total    int                    `json:"total"`
	Unlocked bool                   `json:"unlocked"`
	Progress *WordGameProgressEntry `json:"progress,omitempty"`
	Run      WordGameRun            `json:"run"`
}

// PhoneDetail is one mispronounced phone: expected vs heard IPA with confidence
// (wire copy mirroring the lessons/conversations shape).
type PhoneDetail struct {
	Expected   string  `json:"expected"`
	Heard      string  `json:"heard"`
	Confidence float64 `json:"confidence"`
}

// MispronouncedWord is one gated coaching finding (display only, never a pass gate).
type MispronouncedWord struct {
	Word       string        `json:"word"`
	Expected   string        `json:"expected"`
	Heard      string        `json:"heard"`
	Confidence float64       `json:"confidence"`
	Phones     []PhoneDetail `json:"phones"`
	Tip        string        `json:"tip"`
}

type Prosody struct {
	F0     []float64 `json:"f0"`
	Energy []float64 `json:"energy"`
}

type WordGameRunResult struct {
	Stars     int     `json:"stars"`
	AvgScore  float64 `json:"avgScore"`
	BestScore float64 `json:"bestScore"`
	Attempts  int     `json:"attempts"`
}

type WordGameAttemptResponse struct {
	Score           float64                `json:"score"`
	Correct         bool                   `json:"correct"`
	Threshold       float64                `json:"threshold"`
	Findings        []MispronouncedWord    `json:"findings"`
	TotalErrors     int                    `json:"totalErrors"`
	Run             WordGameRun            `json:"run"`
	RunResult       *WordGameRunResult     `json:"runResult,omitempty"`
	NewBest         bool                   `json:"newBest"`
	ChapterProgress *WordGameProgressEntry `json:"chapterProgress,omitempty"`
	PreviousBest    *WordGameProgressEntry `json:"previousBest,omitempty"`
	Prosody         Prosody                `json:"prosody"`
	ModelCurve      []float64              `json:"modelCurve"`
	LearnerCurve    []float64              `json:"learnerCurve"`
}
