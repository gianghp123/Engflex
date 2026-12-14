package tests

import (
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm/schema"

	"engflex-api/internal/database/models"
)

// The FSRS review redesign removed the manual mastered flag and the dead
// scheduling columns; this pins the field set so they cannot silently return
// and the FSRS columns cannot silently disappear.
func TestUserVocabularyFSRSFieldSet(t *testing.T) {
	s, err := schema.Parse(&models.UserVocabulary{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)

	for _, absent := range []string{"mastered", "interval_days", "review_count"} {
		_, ok := s.FieldsByDBName[absent]
		assert.False(t, ok, absent+" column must not exist on user_vocabulary")
	}
	for _, present := range []string{"state", "stability", "difficulty", "reps", "lapses", "srs_due_at", "last_reviewed_at", "remaining_steps"} {
		_, ok := s.FieldsByDBName[present]
		assert.True(t, ok, present+" column must exist on user_vocabulary")
	}
}

// The review log and settings models must keep their table names stable —
// repositories and the seeded schema both assume them.
func TestNewReviewTablesRegistered(t *testing.T) {
	assert.Equal(t, "vocabulary_review_logs", (&models.VocabularyReviewLog{}).TableName())
	assert.Equal(t, "user_settings", (&models.UserSettings{}).TableName())
}

// The FSRS scheduling knobs live on user_settings; the review scheduler reads
// them from there, so the columns are part of the model's contract.
func TestUserSettingsFSRSColumns(t *testing.T) {
	s, err := schema.Parse(&models.UserSettings{}, &sync.Map{}, schema.NamingStrategy{})
	require.NoError(t, err)
	for _, present := range []string{"request_retention", "maximum_interval"} {
		_, ok := s.FieldsByDBName[present]
		assert.True(t, ok, present+" column must exist on user_settings")
	}
}
