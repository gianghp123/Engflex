package tests

import (
	"context"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/require"
	"gorm.io/datatypes"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
)

type schemaFixture struct {
	db         *gorm.DB
	lesson     *models.Lesson
	video      *models.VideoExercise
	transcript *models.VideoTranscript
	story      *models.Story
	exam       *models.ExamTest
	scenario   *models.Scenario
	deck       *models.VocabularyDeck
}

func newSchemaFixture(t *testing.T) *schemaFixture {
	t.Helper()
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
		Slug: uuid.NewString(), Title: "Section", CEFRBand: enums.CEFRB1, Position: 1,
	}
	require.NoError(t, tx.Create(section).Error)
	lesson := &models.Lesson{
		Slug: uuid.NewString(), Title: "Lesson", SectionID: section.ID,
		CEFRLevel: enums.CEFRB1, Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(lesson).Error)

	video := &models.VideoExercise{
		Slug: uuid.NewString(), Title: "Video", VideoURL: "fixture",
		Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(video).Error)
	transcript := &models.VideoTranscript{
		VideoExerciseID: video.ID, Sequence: 1, Content: "Hello",
	}
	require.NoError(t, tx.Create(transcript).Error)

	story := &models.Story{
		Slug: uuid.NewString(), Title: "Story", AudioURL: "fixture",
	}
	require.NoError(t, tx.Create(story).Error)

	category := &models.ExamCategory{
		Slug: uuid.NewString(), Title: "Category", Type: enums.ExamTypeTOEIC,
	}
	require.NoError(t, tx.Create(category).Error)
	exam := &models.ExamTest{
		CategoryID: category.ID, SourceKey: uuid.NewString(), Slug: uuid.NewString(),
		Title: "Exam", Content: datatypes.JSON([]byte(`{}`)),
	}
	require.NoError(t, tx.Create(exam).Error)

	attempt := &models.Attempt{
		UserID: uuid.NewString(), Type: enums.AttemptTypeLesson, LessonID: &lesson.ID,
		Status: enums.AttemptStatusInProgress, Result: datatypes.JSON([]byte(`{}`)),
	}
	require.NoError(t, tx.Create(attempt).Error)

	topic := &models.ScenarioTopic{Slug: uuid.NewString(), Name: "Topic", Position: 1}
	require.NoError(t, tx.Create(topic).Error)
	scenario := &models.Scenario{
		Slug: uuid.NewString(), TopicID: topic.ID, Title: "Scenario",
		CEFRLevel: enums.ScenarioDifficultyB1, MaxDuration: 10,
		Status: enums.PublishStatusPublished,
	}
	require.NoError(t, tx.Create(scenario).Error)

	deck := &models.VocabularyDeck{Name: "Deck", UserID: attempt.UserID}
	require.NoError(t, tx.Create(deck).Error)

	return &schemaFixture{
		db: tx, lesson: lesson, video: video, transcript: transcript,
		story: story, exam: exam, scenario: scenario, deck: deck,
	}
}

func expectStatementError(t *testing.T, db *gorm.DB, wantCode, sql string, args ...any) {
	t.Helper()
	require.NoError(t, db.SavePoint("sp").Error)
	err := db.Exec(sql, args...).Error
	require.Error(t, err)
	var pgErr *pgconn.PgError
	require.ErrorAs(t, err, &pgErr)
	require.Equal(t, wantCode, pgErr.Code)
	require.NoError(t, db.RollbackTo("sp").Error)
}

func TestExclusiveArcConstraints(t *testing.T) {
	f := newSchemaFixture(t)
	ctx := context.Background()

	t.Run("bookmark requires exactly one target", func(t *testing.T) {
		expectStatementError(t, f.db, "23514", `INSERT INTO bookmarks (user_id) VALUES (?)`, uuid.NewString())
		expectStatementError(t, f.db, "23514",
			`INSERT INTO bookmarks (user_id, lesson_id, story_id) VALUES (?, ?, ?)`,
			uuid.NewString(), f.lesson.ID, f.story.ID)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO bookmarks (user_id, lesson_id) VALUES (?, ?)`,
			uuid.NewString(), f.lesson.ID).Error)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO bookmarks (user_id, video_exercise_id) VALUES (?, ?)`,
			uuid.NewString(), f.video.ID).Error)
	})

	t.Run("comment requires exactly one target", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO comments (user_id, body) VALUES (?, ?)`,
			uuid.NewString(), "hello")
		expectStatementError(t, f.db, "23514",
			`INSERT INTO comments (user_id, body, lesson_id, story_id) VALUES (?, ?, ?, ?)`,
			uuid.NewString(), "hello", f.lesson.ID, f.story.ID)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO comments (user_id, body, exam_test_id) VALUES (?, ?, ?)`,
			uuid.NewString(), "hello", f.exam.ID).Error)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO comments (user_id, body, lesson_id) VALUES (?, ?, ?)`,
			uuid.NewString(), "hello", f.lesson.ID).Error)
	})
}

func TestHistoryTargetConstraints(t *testing.T) {
	f := newSchemaFixture(t)
	ctx := context.Background()

	t.Run("lesson attempt needs a lesson", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO attempts (user_id, type, status) VALUES (?, 'lesson', 'in_progress')`,
			uuid.NewString())
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO attempts (user_id, type, status, lesson_id) VALUES (?, 'lesson', 'in_progress', ?)`,
			uuid.NewString(), f.lesson.ID).Error)
	})

	t.Run("dictation needs a video; reading may be targetless", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO attempts (user_id, type, status) VALUES (?, 'dictation', 'in_progress')`,
			uuid.NewString())
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO attempts (user_id, type, status) VALUES (?, 'reading', 'in_progress')`,
			uuid.NewString()).Error)
	})

	t.Run("exam attempt needs its exam fields", func(t *testing.T) {
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO attempts (user_id, type, status, exam_test_id, mode, selected_parts, started_at)
			 VALUES (?, 'exam', 'in_progress', ?, 'practice', '{1}'::smallint[], now())`,
			uuid.NewString(), f.exam.ID).Error)
	})

	t.Run("free talk has no scenario; roleplay needs one", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO conversations (user_id, mode, status, scenario_id) VALUES (?, 'free_talk', 'pending', ?)`,
			uuid.NewString(), f.scenario.ID)
		expectStatementError(t, f.db, "23514",
			`INSERT INTO conversations (user_id, mode, status) VALUES (?, 'roleplay', 'pending')`,
			uuid.NewString())
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO conversations (user_id, mode, status, scenario_id) VALUES (?, 'roleplay', 'pending', ?)`,
			uuid.NewString(), f.scenario.ID).Error)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO conversations (user_id, mode, status) VALUES (?, 'free_talk', 'pending')`,
			uuid.NewString()).Error)
	})
}

func TestHistoryDeleteActions(t *testing.T) {
	f := newSchemaFixture(t)
	ctx := context.Background()

	t.Run("deleting a lesson with an attempt is restricted", func(t *testing.T) {
		expectStatementError(t, f.db, "23503", `DELETE FROM lessons WHERE id = ?`, f.lesson.ID)
	})

	t.Run("deleting a scenario with a conversation is restricted", func(t *testing.T) {
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO conversations (user_id, mode, status, scenario_id) VALUES (?, 'roleplay', 'pending', ?)`,
			uuid.NewString(), f.scenario.ID).Error)
		expectStatementError(t, f.db, "23503", `DELETE FROM scenarios WHERE id = ?`, f.scenario.ID)
	})

	t.Run("deleting a story cascades its bookmark and comment", func(t *testing.T) {
		userID := uuid.NewString()
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO bookmarks (user_id, story_id) VALUES (?, ?)`, userID, f.story.ID).Error)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO comments (user_id, body, story_id) VALUES (?, ?, ?)`, userID, "hi", f.story.ID).Error)
		require.NoError(t, f.db.WithContext(ctx).Exec(`DELETE FROM stories WHERE id = ?`, f.story.ID).Error)
		var bookmarks, comments int64
		require.NoError(t, f.db.Table("bookmarks").Where("story_id = ?", f.story.ID).Count(&bookmarks).Error)
		require.NoError(t, f.db.Table("comments").Where("story_id = ?", f.story.ID).Count(&comments).Error)
		require.Zero(t, bookmarks)
		require.Zero(t, comments)
	})
}

func TestVocabularyDeckItemConstraints(t *testing.T) {
	f := newSchemaFixture(t)
	ctx := context.Background()

	t.Run("vocabulary item has at most one source", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO vocabulary_deck_items
			 (deck_id, video_exercise_id, video_transcript_id, phrase, normalized_phrase, meaning)
			 VALUES (?, ?, ?, 'hi', 'hi', 'chao')`,
			f.deck.ID, f.video.ID, f.transcript.ID)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO vocabulary_deck_items
			 (deck_id, phrase, normalized_phrase, meaning)
			 VALUES (?, 'hi', 'hi', 'chao')`,
			f.deck.ID).Error)
		require.NoError(t, f.db.WithContext(ctx).Exec(
			`INSERT INTO vocabulary_deck_items
			 (deck_id, video_exercise_id, phrase, normalized_phrase, meaning)
			 VALUES (?, ?, 'hi', 'hi', 'chao')`,
			f.deck.ID, f.video.ID).Error)
	})
}

func TestExamAIRemovedFromSchema(t *testing.T) {
	f := newSchemaFixture(t)

	t.Run("ai_outputs table is absent", func(t *testing.T) {
		var reg *string
		require.NoError(t, f.db.Raw(`SELECT to_regclass('public.ai_outputs')`).Scan(&reg).Error)
		require.Nil(t, reg)
	})
	t.Run("action credit costs reject exam actions", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO action_credit_costs (action, credits) VALUES ('exam_ai_review', 1)`)
		expectStatementError(t, f.db, "23514",
			`INSERT INTO action_credit_costs (action, credits) VALUES ('study_plan', 1)`)
	})
	t.Run("usage events reject exam actions", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO usage_events (reservation_id, user_id, counter_key, period_key, action, amount, status, idempotency_key, ref_type)
			 VALUES (gen_random_uuid(), 'u', 'ai_credit', '2026-12', 'exam_ai_review', 1, 'reserved', ?, 'conversation')`,
			uuid.NewString())
		expectStatementError(t, f.db, "23514",
			`INSERT INTO usage_events (reservation_id, user_id, counter_key, period_key, action, amount, status, idempotency_key, ref_type)
			 VALUES (gen_random_uuid(), 'u', 'ai_credit', '2026-12', 'study_plan', 1, 'reserved', ?, 'conversation')`,
			uuid.NewString())
	})
	t.Run("usage events reject exam_attempt ref type", func(t *testing.T) {
		expectStatementError(t, f.db, "23514",
			`INSERT INTO usage_events (reservation_id, user_id, counter_key, period_key, action, amount, status, idempotency_key, ref_type)
			 VALUES (gen_random_uuid(), 'u', 'ai_credit', '2026-12', 'scenario_start', 1, 'reserved', ?, 'exam_attempt')`,
			uuid.NewString())
	})
}
