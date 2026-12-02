package responses

import "engflex-api/internal/common/enums"

// LandingCatalog is the public marketing read model. It deliberately carries
// only what the landing page renders: published counts, section/unit titles,
// topic names/counts, and the scenario CEFR range. No lesson descriptions,
// scenario details, personas, or AI costs cross this boundary.
type LandingCatalog struct {
	Lessons   LandingLessons   `json:"lessons"`
	Scenarios LandingScenarios `json:"scenarios"`
}

type LandingLessons struct {
	Total     int            `json:"total"`
	Questions int            `json:"questions"`
	Levels    []LandingLevel `json:"levels"`
}

type LandingLevel struct {
	CEFR  enums.CEFR    `json:"cefr"`
	Units []LandingUnit `json:"units"`
}

type LandingUnit struct {
	Slug  string `json:"slug"`
	Title string `json:"title"`
}

type LandingScenarios struct {
	Total  int                        `json:"total"`
	Levels []enums.ScenarioDifficulty `json:"levels"`
	Topics []LandingTopic             `json:"topics"`
}

type LandingTopic struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	ShortName string `json:"shortName"`
	Count     int    `json:"count"`
}
