package services

import (
	"context"
	"log/slog"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/modules/marketing/dtos/responses"
)

// LandingService composes the public marketing catalog from published
// content. It is read-only and has no user-specific branch.
type LandingService struct {
	sections   repositories.LessonSectionRepository
	activities repositories.LessonActivityRepository
	topics     repositories.ScenarioTopicRepository
	scenarios  repositories.ScenarioRepository
}

func NewLandingService(
	sections repositories.LessonSectionRepository,
	activities repositories.LessonActivityRepository,
	topics repositories.ScenarioTopicRepository,
	scenarios repositories.ScenarioRepository,
) *LandingService {
	return &LandingService{sections: sections, activities: activities, topics: topics, scenarios: scenarios}
}

func (s *LandingService) Get(ctx context.Context) (*responses.LandingCatalog, error) {
	sections, err := s.sections.ListWithUnits(ctx, repositories.LessonUnitFilter{}, false)
	if err != nil {
		return nil, s.fail(ctx, "lesson sections", err)
	}
	questions, err := s.activities.CountCheckableQuestions(ctx)
	if err != nil {
		return nil, s.fail(ctx, "question count", err)
	}
	topics, err := s.topics.ListWithCounts(ctx)
	if err != nil {
		return nil, s.fail(ctx, "scenario topics", err)
	}
	levels, err := s.scenarios.ListPublishedLevels(ctx)
	if err != nil {
		return nil, s.fail(ctx, "scenario levels", err)
	}

	out := &responses.LandingCatalog{
		Lessons: responses.LandingLessons{
			Questions: int(questions),
			Levels:    make([]responses.LandingLevel, 0, len(sections)),
		},
		Scenarios: responses.LandingScenarios{
			Levels: levels,
			Topics: make([]responses.LandingTopic, 0, len(topics)),
		},
	}
	if out.Scenarios.Levels == nil {
		out.Scenarios.Levels = []enums.ScenarioDifficulty{}
	}

	for _, section := range sections {
		units := make([]responses.LandingUnit, 0, len(section.Units))
		for _, unit := range section.Units {
			units = append(units, responses.LandingUnit{Slug: unit.Slug, Title: unit.Title})
		}
		out.Lessons.Total += len(units)
		out.Lessons.Levels = append(out.Lessons.Levels, responses.LandingLevel{
			CEFR:  section.CEFRBand,
			Units: units,
		})
	}

	for _, topic := range topics {
		if topic.ScenarioCount == 0 {
			continue
		}
		out.Scenarios.Topics = append(out.Scenarios.Topics, responses.LandingTopic{
			Slug: topic.Slug, Name: topic.Name, ShortName: topic.ShortName,
			Count: int(topic.ScenarioCount),
		})
		out.Scenarios.Total += int(topic.ScenarioCount)
	}

	slog.InfoContext(ctx, "landing catalog composed",
		"lessons", out.Lessons.Total, "questions", out.Lessons.Questions,
		"scenarios", out.Scenarios.Total, "topics", len(out.Scenarios.Topics))
	return out, nil
}

func (s *LandingService) fail(ctx context.Context, dependency string, err error) error {
	appErr := common.ServiceUnavailable("catalog unavailable")
	logger.Report(ctx, "landing catalog read failed", appErr, "dependency", dependency, "error", err)
	return appErr
}
