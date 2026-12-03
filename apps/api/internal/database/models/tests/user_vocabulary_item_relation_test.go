package tests

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"

	"engflex-api/internal/database/models"
)

// The Item relation on UserVocabulary is read-only by construction.
// A bare foreignKey tag makes GORM auto-save the joined item on any update of
// the state row; "-" would unregister the relation and make Joins("Item")
// silently return nil. "->" keeps it readable and non-writable.
func TestUserVocabularyItemRelationIsReadOnly(t *testing.T) {
	s, err := schema.Parse(&models.UserVocabulary{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)

	field, ok := s.FieldsByName["Item"]
	require.True(t, ok, "Item must remain a parsed field")

	t.Run("readable so the join can populate it", func(t *testing.T) {
		assert.True(t, field.Readable)
	})

	t.Run("never saved with the parent row", func(t *testing.T) {
		assert.False(t, field.Creatable)
		assert.False(t, field.Updatable)
	})

	t.Run("registered as a belongs-to on item_id", func(t *testing.T) {
		rel, ok := s.Relationships.Relations["Item"]
		require.True(t, ok)
		require.Len(t, rel.References, 1)
		assert.Equal(t, "id", rel.References[0].PrimaryKey.DBName)
		assert.Equal(t, "item_id", rel.References[0].ForeignKey.DBName)
	})
}
