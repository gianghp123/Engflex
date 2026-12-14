package tests

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/services"
	"engflex-api/internal/utils"
)

// utilsMustUUID keeps the repeat helper terse.
func utilsMustUUID(raw string) string {
	return utils.MustUUID(raw).String()
}

type reviewFixture struct {
	svc       services.ReviewService
	userVocab *mocks.MockUserVocabularyRepository
	logs      *mocks.MockVocabularyReviewLogRepository
	settings  *mocks.MockUserSettingsRepository
}

func setupReview(t *testing.T) *reviewFixture {
	t.Helper()
	f := &reviewFixture{
		userVocab: mocks.NewMockUserVocabularyRepository(t),
		logs:      mocks.NewMockVocabularyReviewLogRepository(t),
		settings:  mocks.NewMockUserSettingsRepository(t),
	}
	f.svc = services.NewReviewService(f.userVocab, f.logs, f.settings)
	return f
}

func reviewRow(state enums.CardState, stability, difficulty float64, reps, lapses int) *models.UserVocabulary {
	now := time.Now().UTC()
	due := now.Add(-time.Hour) // overdue: due-queue fodder
	return &models.UserVocabulary{
		UserID: "user-1", ItemID: "11111111-1111-1111-1111-111111111111",
		State: state, Stability: stability, Difficulty: difficulty,
		Reps: reps, Lapses: lapses,
		SRSDueAt: &due,
		Item:     &models.VocabularyItem{ID: "11111111-1111-1111-1111-111111111111", Term: "run"},
	}
}

func defaultSettings() *models.UserSettings {
	return &models.UserSettings{
		UserID:           "user-1",
		NewPerDay:        common.DefaultNewPerDay,
		ReviewsPerDay:    common.DefaultReviewsPerDay,
		RequestRetention: common.DefaultRequestRetention,
		MaximumInterval:  common.DefaultMaximumInterval,
	}
}

// Grade expectations are properties, not pinned numbers: the library owns the
// algorithm and may revise constants between FSRS model versions. What the
// service owns — and what these cases pin — is the mapping (grade → fsrs
// rating, fsrs state → enum, log bookkeeping) and the shapes a learner can
// observe: Again re-queues within minutes, Good/Easy grow the interval.
func TestGradeProperties(t *testing.T) {
	cases := []struct {
		name  string
		row   *models.UserVocabulary
		grade string
		check func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog)
	}{
		{
			name:  "again from review re-enters the same-session loop in minutes",
			row:   reviewRow(enums.CardStateReview, 30, 5, 6, 0),
			grade: "again",
			check: func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog) {
				assert.Equal(t, enums.CardStateRelearning, row.State)
				require.NotNil(t, row.SRSDueAt)
				assert.Less(t, time.Until(*row.SRSDueAt), 15*time.Minute, "Again must schedule minutes ahead, not days")
				assert.Equal(t, 1, row.Lapses)
				assert.Equal(t, enums.CardStateReview, log.StateBefore)
				assert.Equal(t, enums.ReviewGradeAgain, log.Grade)
			},
		},
		{
			name:  "good from new starts the learning steps",
			row:   reviewRow(enums.CardStateNew, 0, 0, 0, 0),
			grade: "good",
			check: func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog) {
				assert.NotEqual(t, enums.CardStateNew, row.State)
				require.NotNil(t, row.SRSDueAt)
				assert.Less(t, time.Until(*row.SRSDueAt), time.Hour, "a fresh card's first Good stays inside the session")
				assert.Equal(t, enums.CardStateNew, log.StateBefore)
			},
		},
		{
			name:  "good on a stable review card grows the interval past a day",
			row:   reviewRow(enums.CardStateReview, 30, 5, 6, 0),
			grade: "good",
			check: func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog) {
				assert.Equal(t, enums.CardStateReview, row.State)
				require.NotNil(t, row.SRSDueAt)
				assert.Greater(t, time.Until(*row.SRSDueAt), 24*time.Hour)
				assert.Equal(t, 7, row.Reps)
			},
		},
		{
			name:  "easy schedules further than good",
			row:   reviewRow(enums.CardStateReview, 30, 5, 6, 0),
			grade: "easy",
			check: func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog) {
				require.NotNil(t, row.SRSDueAt)
				assert.Greater(t, time.Until(*row.SRSDueAt), 24*time.Hour)
			},
		},
		{
			name: "again inside the learning steps keeps the card in-session",
			row: func() *models.UserVocabulary {
				row := reviewRow(enums.CardStateLearning, 1, 5, 1, 0)
				row.RemainingSteps = 1 // mid-steps: one sub-step left before graduating
				return row
			}(),
			grade: "again",
			check: func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog) {
				assert.Equal(t, enums.CardStateLearning, row.State, "a learning-step Again must not graduate to review")
				require.NotNil(t, row.SRSDueAt)
				assert.Less(t, time.Until(*row.SRSDueAt), 15*time.Minute)
			},
		},
		{
			name: "again inside the relearning steps keeps the card relearning",
			row: func() *models.UserVocabulary {
				row := reviewRow(enums.CardStateRelearning, 5, 6, 5, 1)
				row.RemainingSteps = 1
				return row
			}(),
			grade: "again",
			check: func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog) {
				assert.Equal(t, enums.CardStateRelearning, row.State, "a relearning-step Again must not graduate to review")
				require.NotNil(t, row.SRSDueAt)
				assert.Less(t, time.Until(*row.SRSDueAt), 15*time.Minute)
			},
		},
		{
			name: "the log pins the interval the card had actually waited on",
			row: func() *models.UserVocabulary {
				row := reviewRow(enums.CardStateReview, 30, 5, 6, 0)
				last := time.Now().UTC().Add(-10 * 24 * time.Hour)
				row.LastReviewedAt = &last
				due := last.Add(30 * 24 * time.Hour)
				row.SRSDueAt = &due
				return row
			}(),
			grade: "good",
			check: func(t *testing.T, row *models.UserVocabulary, log *models.VocabularyReviewLog) {
				assert.Equal(t, 30, log.ScheduledDays, "the log must carry the pre-review scheduled interval, not zero")
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			f := setupReview(t)
			f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
			f.userVocab.EXPECT().Get(gomockAny(), "user-1", tc.row.ItemID).Return(tc.row, nil).Once()
			var captured *models.VocabularyReviewLog
			f.userVocab.EXPECT().ApplyReview(gomockAny(), mock.Anything, mock.Anything).
				Return(nil).Once().
				Run(func(args mock.Arguments) {
					captured = args[2].(*models.VocabularyReviewLog)
				})

			updated, err := f.svc.Grade(context.Background(), "user-1", requests.SubmitReview{
				ItemID: tc.row.ItemID, Grade: enums.ReviewGrade(tc.grade),
			})
			require.NoError(t, err)
			require.NotNil(t, updated)
			require.NotNil(t, captured, "ApplyReview must persist a review log")
			tc.check(t, updated, captured)
		})
	}
}

// A second grade of the same card is a legitimate new review: the log table
// must stay complete, so the service appends rather than upserts.
func TestGradeTwiceAppendsTwoLogs(t *testing.T) {
	f := setupReview(t)
	row := reviewRow(enums.CardStateNew, 0, 0, 0, 0)
	f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Times(2)
	f.userVocab.EXPECT().Get(gomockAny(), "user-1", row.ItemID).Return(row, nil).Times(2)
	var statesBefore []enums.CardState
	f.userVocab.EXPECT().ApplyReview(gomockAny(), mock.Anything, mock.Anything).
		Return(nil).Times(2).
		Run(func(args mock.Arguments) {
			statesBefore = append(statesBefore, args[2].(*models.VocabularyReviewLog).StateBefore)
		})

	_, err := f.svc.Grade(context.Background(), "user-1", requests.SubmitReview{ItemID: row.ItemID, Grade: enums.ReviewGradeGood})
	require.NoError(t, err)
	_, err = f.svc.Grade(context.Background(), "user-1", requests.SubmitReview{ItemID: row.ItemID, Grade: enums.ReviewGradeGood})
	require.NoError(t, err)

	require.Len(t, statesBefore, 2)
	assert.Equal(t, enums.CardStateNew, statesBefore[0])
	assert.Equal(t, enums.CardStateLearning, statesBefore[1], "the second grade sees the state the first one wrote")
}

func TestGradeUnknownCardIs404(t *testing.T) {
	f := setupReview(t)
	f.userVocab.EXPECT().Get(gomockAny(), "user-1", "22222222-2222-2222-2222-222222222222").
		Return(nil, gorm.ErrRecordNotFound).Once()

	_, err := f.svc.Grade(context.Background(), "user-1", requests.SubmitReview{
		ItemID: "22222222-2222-2222-2222-222222222222", Grade: enums.ReviewGradeGood,
	})
	requireAppError(t, err, 404)
}

func TestGradeInvalidGradeIs400(t *testing.T) {
	f := setupReview(t)
	_, err := f.svc.Grade(context.Background(), "user-1", requests.SubmitReview{
		ItemID: "11111111-1111-1111-1111-111111111111", Grade: enums.ReviewGrade("five-star"),
	})
	requireAppError(t, err, 400)
}

func TestQueueCaps(t *testing.T) {
	run := func(
		t *testing.T,
		name string,
		newIntroduced int,
		reviewsDone int,
		lifecycleCounts [3]int64,
		reviewRows []*models.UserVocabulary,
		newRows []*models.UserVocabulary,
		wantServed int,
	) {
		t.Run(name, func(t *testing.T) {
			f := setupReview(t)
			f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
			f.logs.EXPECT().CountByUserSince(gomockAny(), "user-1", mock.Anything).Return(int64(reviewsDone), nil).Once()
			f.logs.EXPECT().CountNewIntroducedSince(gomockAny(), "user-1", mock.Anything).Return(int64(newIntroduced), nil).Once()
			f.userVocab.EXPECT().CountDueByLifecycle(mock.Anything, "user-1", mock.Anything).
				Return(lifecycleCounts[0], lifecycleCounts[1], lifecycleCounts[2], nil).Once()
			// With the day's review budget spent the service serves nothing
			// and must not query either list.
			if reviewsDone < 100 {
				f.userVocab.EXPECT().ListDueReviewState(gomockAny(), "user-1", mock.Anything).Return(reviewRows, nil).Once()
				if newIntroduced < 20 {
					f.userVocab.EXPECT().ListDueNew(gomockAny(), "user-1", mock.Anything).Return(newRows, nil).Once()
				}
			}

			q, err := f.svc.Queue(context.Background(), "user-1", nil, 20)
			require.NoError(t, err)
			assert.Len(t, q.Items, wantServed)
			assert.Equal(t, lifecycleCounts[0], int64(q.Counts.New), "remaining new cards")
			assert.Equal(t, lifecycleCounts[1], int64(q.Counts.Learning), "cards in learning/relearning")
			assert.Equal(t, lifecycleCounts[2], int64(q.Counts.Review), "review cards due")
			assert.Equal(t, 20, q.Limits.NewPerDay)
			assert.Equal(t, 100, q.Limits.ReviewsPerDay)
			for _, card := range q.Items {
				require.NotNil(t, card.Previews)
				assert.Len(t, card.Previews, 4, "every grade button gets its preview due")
			}
		})
	}

	reviewCard := reviewRow(enums.CardStateReview, 30, 5, 6, 0)
	learningCard := reviewRow(enums.CardStateLearning, 1, 5, 1, 0)
	newCard := reviewRow(enums.CardStateNew, 0, 0, 0, 0)

	run(t, "fresh day serves everything", 0, 0, [3]int64{1, 1, 1},
		[]*models.UserVocabulary{reviewCard, learningCard},
		[]*models.UserVocabulary{newCard}, 3)
	run(t, "day's new budget spent still serves the review cards", 20, 0, [3]int64{5, 1, 1},
		[]*models.UserVocabulary{reviewCard}, nil, 1)
	run(t, "day's review budget spent serves nothing", 0, 100, [3]int64{2, 1, 1}, nil, nil, 0)
	// Review Focus 2's starvation shape: many new cards due EARLIER than the
	// review cards must never crowd them out of the served window.
	run(t, "a wall of new cards cannot starve due review cards", 0, 0, [3]int64{45, 1, 1},
		[]*models.UserVocabulary{reviewCard},
		repeatRows(newCard, 45), 20)
}

// repeatRows clones a row n times (distinct item ids) for volume cases.
func repeatRows(tpl *models.UserVocabulary, n int) []*models.UserVocabulary {
	rows := make([]*models.UserVocabulary, n)
	for i := range rows {
		row := *tpl
		row.ItemID = utilsMustUUID(fmt.Sprintf("33333333-3333-3333-3333-%012d", i))
		rows[i] = &row
	}
	return rows
}

// The queue never hands out more than its limit even when more is due.
func TestQueueTruncatesToLimit(t *testing.T) {
	f := setupReview(t)
	rows := repeatRows(reviewRow(enums.CardStateReview, 30, 5, 6, 0), 25)
	f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
	f.logs.EXPECT().CountByUserSince(gomockAny(), "user-1", mock.Anything).Return(int64(0), nil).Once()
	f.logs.EXPECT().CountNewIntroducedSince(gomockAny(), "user-1", mock.Anything).Return(int64(0), nil).Once()
	f.userVocab.EXPECT().ListDueReviewState(gomockAny(), "user-1", mock.Anything).Return(rows, nil).Once()
	f.userVocab.EXPECT().ListDueNew(gomockAny(), "user-1", mock.Anything).Return(nil, nil).Once()
	f.userVocab.EXPECT().CountDueByLifecycle(mock.Anything, "user-1", mock.Anything).Return(int64(0), int64(0), int64(len(rows)), nil).Once()

	q, err := f.svc.Queue(context.Background(), "user-1", nil, 20)
	require.NoError(t, err)
	assert.Len(t, q.Items, 20)
}

func TestQueueDBErrorIsReported(t *testing.T) {
	f := setupReview(t)
	f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
	f.logs.EXPECT().CountByUserSince(gomockAny(), "user-1", mock.Anything).Return(int64(0), nil).Once()
	f.logs.EXPECT().CountNewIntroducedSince(gomockAny(), "user-1", mock.Anything).Return(int64(0), nil).Once()
	f.userVocab.EXPECT().ListDueReviewState(gomockAny(), "user-1", mock.Anything).Return(nil, errors.New("boom")).Once()
	f.userVocab.EXPECT().CountDueByLifecycle(mock.Anything, "user-1", mock.Anything).Return(int64(0), int64(0), int64(0), nil).Once()

	_, err := f.svc.Queue(context.Background(), "user-1", nil, 20)
	requireAppError(t, err, 500)
}

// Forget is the inspector's "re-learn from zero" escape hatch: the card
// returns to the new state, due immediately, memory state wiped — the
// Anki-native way to redo one word without waiting for its interval.
func TestForget(t *testing.T) {
	t.Run("resets a stable review card to a fresh new card", func(t *testing.T) {
		f := setupReview(t)
		row := reviewRow(enums.CardStateReview, 30, 5, 6, 1)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
		f.userVocab.EXPECT().Get(gomockAny(), "user-1", row.ItemID).Return(row, nil).Once()
		f.userVocab.EXPECT().Upsert(gomockAny(), mock.Anything).
			Return(nil).Once().
			Run(func(args mock.Arguments) {
				u := args[1].(*models.UserVocabulary)
				assert.Equal(t, enums.CardStateNew, u.State)
				assert.InDelta(t, 0, u.Stability, 0.0001)
				assert.Equal(t, 0, u.Reps)
				assert.Equal(t, 0, u.Lapses)
				require.NotNil(t, u.SRSDueAt)
				assert.LessOrEqual(t, time.Until(*u.SRSDueAt), time.Minute, "a forgotten card is due immediately")
			})

		updated, err := f.svc.Forget(context.Background(), "user-1", row.ItemID)
		require.NoError(t, err)
		assert.Equal(t, enums.CardStateNew, updated.State)
	})

	t.Run("unknown card is 404", func(t *testing.T) {
		f := setupReview(t)
		f.userVocab.EXPECT().Get(gomockAny(), "user-1", "22222222-2222-2222-2222-222222222222").
			Return(nil, gorm.ErrRecordNotFound).Once()

		_, err := f.svc.Forget(context.Background(), "user-1", "22222222-2222-2222-2222-222222222222")
		requireAppError(t, err, 404)
	})
}

func TestHistory(t *testing.T) {
	f := setupReview(t)
	itemID := "11111111-1111-1111-1111-111111111111"
	f.logs.EXPECT().ListByItem(gomockAny(), "user-1", itemID, 20, 0).Return([]*models.VocabularyReviewLog{}, nil).Once()
	f.logs.EXPECT().CountByItem(gomockAny(), "user-1", itemID).Return(int64(0), nil).Once()

	logs, total, err := f.svc.History(context.Background(), "user-1", itemID, 20, 0)
	require.NoError(t, err)
	assert.Empty(t, logs)
	assert.Zero(t, total)
}

// gomockAny keeps the matcher call sites terse.
func gomockAny() interface{} { return mock.Anything }

// Today lists the words graded within the study day so the empty session
// can offer fast forgets instead of a dead end. The boundary math itself
// is pinned by TestStudyDayStart; here we pin the wiring.
func TestToday(t *testing.T) {
	t.Run("wires the study-day start from the client offset", func(t *testing.T) {
		f := setupReview(t)
		f.userVocab.EXPECT().ListGradedSince(mock.Anything, "user-1", mock.Anything, mock.Anything).
			Return([]*models.UserVocabulary{}, nil).Once()

		_, err := f.svc.Today(context.Background(), "user-1", ptrInt(420))
		require.NoError(t, err)
	})

	t.Run("db error maps to 500", func(t *testing.T) {
		f := setupReview(t)
		f.userVocab.EXPECT().ListGradedSince(mock.Anything, "user-1", mock.Anything, mock.Anything).
			Return(nil, errors.New("boom")).Once()

		_, err := f.svc.Today(context.Background(), "user-1", nil)
		requireAppError(t, err, 500)
	})
}

// ptrInt keeps table rows terse.
func ptrInt(v int) *int { return &v }

// FSRS scheduling knobs come from the learner's settings row, not hardcoded
// library defaults: a higher desired retention must tighten the next interval,
// and MaximumInterval must cap it.
func TestGradeHonorsFSRSSettings(t *testing.T) {
	gradeGood := func(t *testing.T, settings *models.UserSettings) time.Time {
		t.Helper()
		f := setupReview(t)
		row := reviewRow(enums.CardStateReview, 30, 5, 6, 0)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(settings, nil).Once()
		f.userVocab.EXPECT().Get(gomockAny(), "user-1", row.ItemID).Return(row, nil).Once()
		f.userVocab.EXPECT().ApplyReview(gomockAny(), mock.Anything, mock.Anything).Return(nil).Once()

		updated, err := f.svc.Grade(context.Background(), "user-1", requests.SubmitReview{
			ItemID: row.ItemID, Grade: enums.ReviewGradeGood,
		})
		require.NoError(t, err)
		require.NotNil(t, updated.SRSDueAt)
		return *updated.SRSDueAt
	}

	t.Run("maximum interval caps the next due", func(t *testing.T) {
		settings := defaultSettings()
		settings.MaximumInterval = 1
		due := gradeGood(t, settings)
		assert.LessOrEqual(t, time.Until(due), 24*time.Hour+time.Minute)
	})

	t.Run("higher desired retention schedules sooner", func(t *testing.T) {
		relaxed := defaultSettings()
		relaxed.RequestRetention = 0.70
		strict := defaultSettings()
		strict.RequestRetention = 0.99
		dueRelaxed := gradeGood(t, relaxed)
		dueStrict := gradeGood(t, strict)
		assert.True(t, dueStrict.Before(dueRelaxed),
			"retention 0.99 (%s) must schedule sooner than 0.70 (%s)", dueStrict, dueRelaxed)
	})
}

// Relearn is the today list's multi-select: forget every chosen card and
// answer with a ready-to-serve scoped session payload (cards + previews +
// a trio seeded with every chosen word as new). It bypasses the daily caps:
// an explicit selection must never be swallowed by a spent cap.
func TestRelearn(t *testing.T) {
	const idA = "11111111-1111-1111-1111-111111111111"
	const idB = "44444444-4444-4444-4444-444444444444"
	makeRow := func(id string, state enums.CardState) *models.UserVocabulary {
		row := reviewRow(state, 30, 5, 6, 1)
		row.ItemID = id
		row.Item = &models.VocabularyItem{ID: id, Term: "word-" + id[:4]}
		return row
	}

	t.Run("forgets each chosen card and returns a session in request order", func(t *testing.T) {
		f := setupReview(t)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
		f.userVocab.EXPECT().ListByItemIDs(gomockAny(), "user-1", []string{idB, idA}).
			Return([]*models.UserVocabulary{makeRow(idA, enums.CardStateReview), makeRow(idB, enums.CardStateLearning)}, nil).Once()
		f.userVocab.EXPECT().Upsert(gomockAny(), mock.Anything).Return(nil).Times(2).
			Run(func(args mock.Arguments) {
				u := args[1].(*models.UserVocabulary)
				assert.Equal(t, enums.CardStateNew, u.State)
				assert.Equal(t, 0, u.Reps)
				assert.Equal(t, 0, u.Lapses)
				require.NotNil(t, u.SRSDueAt)
				assert.LessOrEqual(t, time.Until(*u.SRSDueAt), time.Minute, "a relearned card is due immediately")
			})

		q, err := f.svc.Relearn(context.Background(), "user-1", []string{idB, idA})
		require.NoError(t, err)
		require.Len(t, q.Items, 2)
		assert.Equal(t, idB, q.Items[0].Item.ID)
		assert.Equal(t, idA, q.Items[1].Item.ID)
		for _, card := range q.Items {
			assert.Len(t, card.Previews, 4, "every grade button gets its preview due")
			assert.Equal(t, enums.CardStateNew, card.State.State)
		}
		assert.Equal(t, 2, q.Counts.New)
		assert.Zero(t, q.Counts.Learning)
		assert.Zero(t, q.Counts.Review)
		assert.Equal(t, 20, q.Limits.NewPerDay)
	})

	t.Run("duplicate ids collapse to one card", func(t *testing.T) {
		f := setupReview(t)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
		f.userVocab.EXPECT().ListByItemIDs(gomockAny(), "user-1", []string{idA}).
			Return([]*models.UserVocabulary{makeRow(idA, enums.CardStateReview)}, nil).Once()
		f.userVocab.EXPECT().Upsert(gomockAny(), mock.Anything).Return(nil).Once()

		q, err := f.svc.Relearn(context.Background(), "user-1", []string{idA, idA})
		require.NoError(t, err)
		assert.Len(t, q.Items, 1)
		assert.Equal(t, 1, q.Counts.New)
	})

	t.Run("compact payload drops no preview and keeps the item joined", func(t *testing.T) {
		// Guard: the returned card carries Item + State (the controller maps
		// both), and every grade key exists with a non-zero due.
		f := setupReview(t)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
		f.userVocab.EXPECT().ListByItemIDs(gomockAny(), "user-1", []string{idA}).
			Return([]*models.UserVocabulary{makeRow(idA, enums.CardStateReview)}, nil).Once()
		f.userVocab.EXPECT().Upsert(gomockAny(), mock.Anything).Return(nil).Once()

		q, err := f.svc.Relearn(context.Background(), "user-1", []string{idA})
		require.NoError(t, err)
		require.Len(t, q.Items, 1)
		for _, grade := range []enums.ReviewGrade{enums.ReviewGradeAgain, enums.ReviewGradeHard, enums.ReviewGradeGood, enums.ReviewGradeEasy} {
			due, ok := q.Items[0].Previews[grade]
			require.True(t, ok, "grade %s preview missing", grade)
			assert.False(t, due.IsZero())
		}
	})

	t.Run("a missing card is 404 before any write", func(t *testing.T) {
		f := setupReview(t)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
		f.userVocab.EXPECT().ListByItemIDs(gomockAny(), "user-1", []string{idA, idB}).
			Return([]*models.UserVocabulary{makeRow(idA, enums.CardStateReview)}, nil).Once()

		_, err := f.svc.Relearn(context.Background(), "user-1", []string{idA, idB})
		requireAppError(t, err, 404)
	})

	t.Run("empty selection is 400", func(t *testing.T) {
		f := setupReview(t)
		_, err := f.svc.Relearn(context.Background(), "user-1", nil)
		requireAppError(t, err, 400)
	})

	t.Run("malformed id is 400", func(t *testing.T) {
		f := setupReview(t)
		_, err := f.svc.Relearn(context.Background(), "user-1", []string{"nope"})
		requireAppError(t, err, 400)
	})

	t.Run("repo error maps to 500", func(t *testing.T) {
		f := setupReview(t)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
		f.userVocab.EXPECT().ListByItemIDs(gomockAny(), "user-1", []string{idA}).
			Return(nil, errors.New("boom")).Once()

		_, err := f.svc.Relearn(context.Background(), "user-1", []string{idA})
		requireAppError(t, err, 500)
	})

	t.Run("upsert error maps to 500", func(t *testing.T) {
		f := setupReview(t)
		f.settings.EXPECT().Get(gomockAny(), "user-1").Return(defaultSettings(), nil).Once()
		f.userVocab.EXPECT().ListByItemIDs(gomockAny(), "user-1", []string{idA}).
			Return([]*models.UserVocabulary{makeRow(idA, enums.CardStateReview)}, nil).Once()
		f.userVocab.EXPECT().Upsert(gomockAny(), mock.Anything).Return(errors.New("boom")).Once()

		_, err := f.svc.Relearn(context.Background(), "user-1", []string{idA})
		requireAppError(t, err, 500)
	})
}
