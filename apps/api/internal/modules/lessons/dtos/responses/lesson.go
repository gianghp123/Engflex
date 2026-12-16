package responses

import (
	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
)

// LessonDetails mirrors lessons.details (jsonb).
type LessonDetails struct {
	EstimatedDurationMin *int                `json:"estimatedDurationMin"`
	AcousticTargetPct    *int                `json:"acousticTargetPct"`
	CoverImageURL        string              `json:"coverImageUrl"`
	Skill                *enums.ActivityType `json:"skill"`
}

// Section is a lesson_sections row: the titled, ordered path group.
type Section struct {
	ID          string     `json:"id"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	CEFRBand    enums.CEFR `json:"cefrBand"`
	Position    int        `json:"position"`
}

// LessonActivityRef is one ordered activity reference on a unit card: the
// identity a learner needs to render order and entry points without a
// per-card detail fetch. Full payloads stay in LessonDetail.Activities.
type LessonActivityRef struct {
	ID         string             `json:"id"`
	PartNumber int                `json:"partNumber"`
	Type       enums.ActivityType `json:"type"`
}

// Lesson is a unit card and the unit detail header. Section repeats per
// unit so a card renders without wrapper context; the hub groups on it.
// List reads carry a live activity summary (count + ordered refs); full
// payloads remain detail-only. Mutation responses leave the summary empty.
type Lesson struct {
	ID          string              `json:"id"`
	Slug        string              `json:"slug"`
	Title       string              `json:"title"`
	Section     *Section            `json:"section"`
	CEFRLevel   enums.CEFR          `json:"cefrLevel"`
	Description string              `json:"description"`
	Details     LessonDetails       `json:"details"`
	Status      enums.PublishStatus `json:"status"`
	PartsTotal  int                 `json:"partsTotal"`
	Activities  []LessonActivityRef `json:"activities"`
}

// UnitSection mirrors models.LessonSection field for field, with Units
// nested the same way, so one utils.MapSlice copies the whole hub.
type UnitSection struct {
	ID          string     `json:"id"`
	Slug        string     `json:"slug"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	CEFRBand    enums.CEFR `json:"cefrBand"`
	Position    int        `json:"position"`
	Units       []Lesson   `json:"units"`
}

// LessonDetail is the GET /lessons/:id shape: header + section + ordered
// activities. No Progress in v1 (attempts stays outside the module). Usage
// is set only for an admin caller — it is the delete-impact block, not
// something a learner's fetch needs to pay the extra count queries for.
type LessonDetail struct {
	ID          string              `json:"id"`
	Slug        string              `json:"slug"`
	Title       string              `json:"title"`
	Section     *Section            `json:"section"`
	CEFRLevel   enums.CEFR          `json:"cefrLevel"`
	Description string              `json:"description"`
	Details     LessonDetails       `json:"details"`
	Status      enums.PublishStatus `json:"status"`
	Activities  []Activity          `json:"activities"`
	Usage       []common.UsageItem  `json:"usage,omitempty"`
}
