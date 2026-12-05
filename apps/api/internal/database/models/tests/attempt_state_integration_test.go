package tests

import (
	"errors"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

func TestAttemptStateSchema(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL required")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	tx := db.Begin()
	require.NoError(t, tx.Error)
	t.Cleanup(func() { require.NoError(t, tx.Rollback().Error) })

	section := &models.LessonSection{
		Slug: uuid.NewString(), Title: "State section", CEFRBand: enums.CEFRB1, Position: 1,
	}
	require.NoError(t, tx.Create(section).Error)
	lesson := &models.Lesson{
		Slug: uuid.NewString(), Title: "State lesson", SectionID: section.ID,
		CEFRLevel: enums.CEFRB1, Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(lesson).Error)
	activity := &models.LessonActivity{
		LessonID: lesson.ID, PartNumber: 1, Type: enums.ActivityTypeSpeaking,
		Title: "Speaking", Config: datatypes.JSON([]byte(`{"items":[{"text":"hello","modelAudioKey":"k","modelVoice":"v"}]}`)),
	}
	require.NoError(t, tx.Create(activity).Error)

	userID := uuid.NewString()
	first := &models.Attempt{
		UserID: userID, LessonID: &lesson.ID, Type: enums.AttemptTypeLesson,
		Status: enums.AttemptStatusInProgress, Result: datatypes.JSON([]byte(`{}`)),
		CurrentActivityID: &activity.ID,
	}
	require.NoError(t, tx.Create(first).Error)

	// The partial unique index allows only one open lesson run per user+lesson.
	// The expected violation aborts the Postgres transaction, so assert it
	// inside a savepoint and roll back to keep the outer tx usable.
	second := &models.Attempt{
		UserID: userID, LessonID: &lesson.ID, Type: enums.AttemptTypeLesson,
		Status: enums.AttemptStatusInProgress, Result: datatypes.JSON([]byte(`{}`)),
	}
	require.NoError(t, tx.SavePoint("sp_second_open").Error)
	err = tx.Create(second).Error
	var pgErr *pgconn.PgError
	require.True(t, errors.As(err, &pgErr))
	assert.Equal(t, "23505", pgErr.Code)
	assert.Equal(t, "uq_attempts_one_open_lesson", pgErr.ConstraintName)
	require.NoError(t, tx.RollbackTo("sp_second_open").Error)

	state := &models.AttemptActivityState{
		AttemptID: first.ID, ActivityID: activity.ID,
		State: datatypes.JSON([]byte(`{"itemIndex":0}`)),
	}
	require.NoError(t, tx.Create(state).Error)
	require.NoError(t, tx.Model(state).Update("state", datatypes.JSON([]byte(`{"itemIndex":1}`))).Error)
	var got models.AttemptActivityState
	require.NoError(t, tx.First(&got, "attempt_id = ? AND activity_id = ?", first.ID, activity.ID).Error)
	assert.JSONEq(t, `{"itemIndex":1}`, string(got.State))

	// Activity deletion nulls current_activity_id and cascades the state row.
	require.NoError(t, tx.Delete(activity).Error)
	var after models.Attempt
	require.NoError(t, tx.First(&after, "id = ?", first.ID).Error)
	assert.Nil(t, after.CurrentActivityID)
	var count int64
	require.NoError(t, tx.Model(&models.AttemptActivityState{}).
		Where("attempt_id = ?", first.ID).Count(&count).Error)
	assert.Zero(t, count)
}
