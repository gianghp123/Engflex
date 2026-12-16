package common

const (
	DefaultPage     = 1
	DefaultPageSize = 10
	MaxPageSize     = 100

	// Shared wire limits. Binding tags on request DTOs must match these
	// (guarded by a limits_test.go per module).
	NameMaxLength    = 255
	TitleMaxLength   = 255
	TermMaxLength    = 255
	MeaningMaxLength = 1000
	TextMaxLength    = 10000

	// TranslateTextMaxLength caps one selected passage sent to the LLM by
	// POST /assist/translate. The binding tag on requests.Translate must equal
	// it (guarded by assist/dtos/requests/limits_test.go).
	TranslateTextMaxLength = 280

	// MaxTurnsPerBatch bounds one engine turn batch. A 45-minute session stays
	// well under 500 turns; the cap is a guard, not a limit.
	MaxTurnsPerBatch = 500

	// Videos per category on the video hub. The HTTP query requires previewK
	// in 1..VideoPreviewMax (guarded by videos limits_test.go); the default
	// only covers internal callers that pass nothing.
	VideoPreviewDefault = 4
	VideoPreviewMax     = 32

	// Product caps, enforced in services (422) and mirrored by the web's
	// prechecks and limit copy. Values are provisional ("for now"): tune here
	// and both sides follow through the generated contracts.
	MaxUserDecks = 20
	MaxDeckWords = 50
	MaxUserWords = 100

	// MaxExamCommentReplies caps a reply thread on a TOEIC/IELTS exam test
	// comment — these threads see the heaviest traffic, so an unbounded
	// reply count would make the panel unreadable before anyone scrolls.
	// Other comment targets (lessons/videos/stories) are not capped.
	MaxExamCommentReplies = 4

	// Review-loop caps. Defaults apply when the learner has no user_settings
	// row; the bounds are the settings row's CHECK mirrored in the PUT
	// /profiles/settings binding tags. MaxReviewQueue bounds one served
	// session (guarded by common/tests/limits_test.go: must stay ≤
	// MaxPageSize so the queue page logic stays honest).
	MaxReviewQueue = 20
	// MaxRelearnWords bounds one explicit relearn batch from the today list
	// (the binding tag on requests.RelearnReviews mirrors it).
	MaxRelearnWords      = 50
	DefaultNewPerDay     = 20
	DefaultReviewsPerDay = 100
	MinNewPerDay         = 5
	MaxNewPerDay         = 100
	MinReviewsPerDay     = 10
	MaxReviewsPerDay     = 500

	// FSRS scheduling knobs, also per-user settings (user_settings columns
	// added by migration 20261215130000). Bounds mirror the CHECK constraints
	// and the PUT /profiles/settings binding tags; DefaultRequestRetention
	// and DefaultMaximumInterval are go-fsrs's DefaultParam values, so an
	// absent settings row schedules exactly as the library defaults do.
	DefaultRequestRetention = 0.90
	MinRequestRetention     = 0.70
	MaxRequestRetention     = 0.99
	DefaultMaximumInterval  = 36500
	MinMaximumInterval      = 1
	MaxMaximumInterval      = 36500
)
