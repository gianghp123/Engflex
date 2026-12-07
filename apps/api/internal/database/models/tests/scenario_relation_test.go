package tests

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"

	"engflex-api/internal/database/models"
)

// Scenario list reads now join Topic and Persona. Both are shared catalog
// rows, so a read-then-write round-trip must never let GORM auto-save them.
// "->" keeps the relations registered for the join while excluding them from
// create/update; the same barrier as Conversation.Scenario and
// Lesson.Activities.
func TestScenarioRelationsAreReadOnly(t *testing.T) {
	s, err := schema.Parse(&models.Scenario{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)

	tests := []struct {
		name string
		fk   string
	}{
		{name: "Topic", fk: "topic_id"},
		{name: "Persona", fk: "persona_id"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			field, ok := s.FieldsByName[tt.name]
			require.True(t, ok, "%s must remain a parsed field", tt.name)
			assert.True(t, field.Readable,
				"Readable must stay true or Joins stops scanning into %s", tt.name)
			assert.False(t, field.Creatable,
				"a creatable %s makes GORM auto-save the shared catalog row", tt.name)
			assert.False(t, field.Updatable,
				"an updatable %s makes GORM auto-save on update too", tt.name)

			rel, ok := s.Relationships.Relations[tt.name]
			require.True(t, ok,
				"%s must stay registered or Joins silently degrades", tt.name)
			require.Len(t, rel.References, 1)
			assert.False(t, rel.References[0].OwnPrimaryKey)
			assert.Equal(t, "id", rel.References[0].PrimaryKey.DBName)
			assert.Equal(t, tt.fk, rel.References[0].ForeignKey.DBName)
		})
	}
}
