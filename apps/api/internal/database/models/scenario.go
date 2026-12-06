package models

import (
	"database/sql/driver"
	"time"

	"gorm.io/datatypes"

	"engflex-api/internal/common/enums"
)

// Scenario is a roleplay practice card under a topic banner. Every row is a
// catalog entry: MaxDuration is the fixed session cap in minutes and Details
// carries the rich detail-page content.
//
// Topic and Persona are read-only belongs-to associations filled by
// Joins on list/detail reads. "->" keeps them registered for the join while
// excluding them from create/update, so a read-then-write round-trip cannot
// auto-save the shared catalog rows. Persona stays a pointer: scenarios
// without one come back nil, not zero-valued.
type Scenario struct {
	ID          string                   `gorm:"type:uuid;primaryKey;default:gen_random_uuid()" json:"id"`
	Slug        string                   `gorm:"type:text;not null" json:"slug"`
	TopicID     string                   `gorm:"type:uuid;not null" json:"topicId"`
	PersonaID   *string                  `gorm:"type:uuid" json:"personaId"`
	Title       string                   `gorm:"not null" json:"title"`
	Objective   string                   `gorm:"not null;default:''" json:"objective"`
	CEFRLevel   enums.ScenarioDifficulty `gorm:"column:cefr_level;not null" json:"cefrLevel"`
	MaxDuration int                      `gorm:"column:max_duration;not null" json:"maxDuration"`
	Details     ScenarioDetail           `gorm:"type:jsonb;not null" json:"details"`
	Objectives  datatypes.JSON           `gorm:"type:jsonb;not null;default:'[]'" json:"objectives"`
	Status      enums.PublishStatus      `gorm:"not null;default:draft" json:"status"`
	Topic       *ScenarioTopic           `gorm:"->;foreignKey:TopicID;references:ID" json:"topic,omitempty"`
	Persona     *Persona                 `gorm:"->;foreignKey:PersonaID;references:ID" json:"persona,omitempty"`
	CreatedAt   time.Time                `gorm:"autoCreateTime" json:"createdAt"`
	UpdatedAt   time.Time                `gorm:"autoUpdateTime" json:"updatedAt"`
}

// ScenarioObjective is one roleplay task. ID is the 1-based position, local
// to this scenario only — never referenced across tables. The server assigns
// id = index+1 on write, ignoring any client-sent id.
type ScenarioObjective struct {
	ID    int    `json:"id"`
	Label string `json:"label"`
	Hint  string `json:"hint"`
}

func (Scenario) TableName() string { return "scenarios" }

// DetailOpening is the partner's first line on the detail page.
type DetailOpening struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// ScenarioDetail is the typed view over scenarios.details (jsonb): pure
// scenario substance (context, opening line, terms). It implements
// driver.Valuer/sql.Scanner so GORM reads and writes the column directly.
type ScenarioDetail struct {
	Role             string        `json:"role"`
	InterlocutorRole string        `json:"interlocutor_role"`
	GoalFormat       string        `json:"goal_format"`
	Context          []string      `json:"context"`
	Opening          DetailOpening `json:"opening"`
	Vocab            []string      `json:"vocab"`
}

// GormDataType pins the column type for migrations handled outside GORM.
func (ScenarioDetail) GormDataType() string { return "jsonb" }

// Value marshals the detail for writes.
func (d ScenarioDetail) Value() (driver.Value, error) { return jsonbValue(d) }

// Scan decodes the column on reads. NULL, an empty blob, or malformed JSON
// leaves the zero value, so the detail page always renders instead of failing
// the query.
func (d *ScenarioDetail) Scan(value any) error {
	jsonbScan(value, d)
	return nil
}
