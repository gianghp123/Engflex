package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/google/uuid"
	"gorm.io/datatypes"
	"gorm.io/gorm"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/lessons/activityconfig"
)

const maxDraftRunes = 10000

// SaveCurrentActivity updates the resume pointer. It is a targeted column
// update so it cannot overwrite a concurrently attached result.
func (s *lessonActivityService) SaveCurrentActivity(ctx context.Context, userID, lessonID, attemptID, activityID string) error {
	if _, err := uuid.Parse(lessonID); err != nil {
		return common.BadRequest("invalid lesson id")
	}
	if _, err := uuid.Parse(attemptID); err != nil {
		return common.BadRequest("invalid attempt id")
	}
	am, err := s.loadOwnedAttempt(ctx, userID, attemptID)
	if err != nil {
		return err
	}
	if am.LessonID == nil || *am.LessonID != lessonID {
		return common.NotFound("attempt not found")
	}
	a, err := s.loadActivity(ctx, activityID)
	if err != nil {
		return err
	}
	if a.LessonID != lessonID {
		return common.BadRequest("activity does not belong to lesson")
	}
	if err := s.attempts.SetCurrentActivity(ctx, attemptID, activityID); err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return common.Conflict("attempt is closed")
		}
		appErr := common.FromDBError(err, "attempt")
		logger.Report(ctx, "save current activity failed", appErr, "attemptID", attemptID)
		return appErr
	}
	slog.InfoContext(ctx, "lesson current activity saved", "attemptID", attemptID, "activityID", activityID)
	return nil
}

// SaveActivityState validates one type-specific state document and replaces
// the activity's row. Presence here never marks the part complete.
func (s *lessonActivityService) SaveActivityState(ctx context.Context, userID, activityID, attemptID string, raw json.RawMessage) error {
	a, err := s.loadActivity(ctx, activityID)
	if err != nil {
		return err
	}
	am, err := s.loadOwnedAttempt(ctx, userID, attemptID)
	if err != nil {
		return err
	}
	if am.LessonID == nil || *am.LessonID != a.LessonID {
		return common.NotFound("attempt not found")
	}
	state, err := validateActivityState(a, raw)
	if err != nil {
		return common.BadRequest(err.Error())
	}
	m := &models.AttemptActivityState{AttemptID: am.ID, ActivityID: a.ID, State: state}
	if err := s.states.Upsert(ctx, m); err != nil {
		appErr := common.FromDBError(err, "attempt state")
		logger.Report(ctx, "save activity state failed", appErr, "attemptID", attemptID, "activityID", activityID)
		return appErr
	}
	slog.InfoContext(ctx, "lesson activity state saved", "attemptID", attemptID, "activityID", activityID)
	return nil
}

func validateActivityState(a *models.LessonActivity, raw json.RawMessage) (datatypes.JSON, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	switch a.Type {
	case enums.ActivityTypeReading, enums.ActivityTypeListening:
		var st struct {
			QuestionIndex *int              `json:"questionIndex"`
			Answers       map[string]string `json:"answers"`
		}
		if err := dec.Decode(&st); err != nil {
			return nil, err
		}
		questions, err := activityconfig.QuestionsFor(a.Type, a.Config)
		if err != nil {
			return nil, err
		}
		if st.QuestionIndex != nil && (*st.QuestionIndex < 0 || *st.QuestionIndex >= len(questions)) {
			return nil, fmt.Errorf("questionIndex out of range")
		}
		for key, option := range st.Answers {
			idx, err := strconv.Atoi(key)
			if err != nil || idx < 0 || idx >= len(questions) {
				return nil, fmt.Errorf("answer index out of range")
			}
			valid := false
			for _, candidate := range questions[idx].Options {
				if candidate.Key == option {
					valid = true
					break
				}
			}
			if !valid {
				return nil, fmt.Errorf("unknown option %q for question %d", option, idx)
			}
		}
		return json.Marshal(st)
	case enums.ActivityTypeWriting:
		var st struct {
			Draft *string `json:"draft"`
		}
		if err := dec.Decode(&st); err != nil {
			return nil, err
		}
		if st.Draft != nil && len([]rune(*st.Draft)) > maxDraftRunes {
			return nil, fmt.Errorf("draft too long")
		}
		return json.Marshal(st)
	case enums.ActivityTypeSpeaking:
		var st struct {
			ItemIndex *int `json:"itemIndex"`
		}
		if err := dec.Decode(&st); err != nil {
			return nil, err
		}
		cfg, err := activityconfig.ParseSpeakingConfig(a.Config)
		if err != nil {
			return nil, err
		}
		if st.ItemIndex != nil && (*st.ItemIndex < 0 || *st.ItemIndex >= len(cfg.Items)) {
			return nil, fmt.Errorf("itemIndex out of range")
		}
		return json.Marshal(st)
	default:
		return nil, fmt.Errorf("state is not supported for %q", a.Type)
	}
}
