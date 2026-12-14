package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/scenarios/dtos/requests"
	"engflex-api/internal/modules/scenarios/services"
	"gorm.io/gorm"
)

type boomErr struct{}

func (boomErr) Error() string { return "boom" }

func TestScenarioService_List_ForwardsFilters(t *testing.T) {
	scenarios := repomocks.NewMockScenarioRepository(t)
	topics := repomocks.NewMockScenarioTopicRepository(t)
	svc := services.NewScenarioService(scenarios, topics)
	topicID := "topic_1"
	want := repositories.ScenarioFilter{
		TopicID: &topicID, Search: "hotel",
		CEFR: enums.ScenarioDifficultyB2, Status: enums.PublishStatusDraft,
		OnlyPublished: false, Limit: 5, Offset: 5,
	}
	scenarios.On("List", mock.Anything, want).Return([]*models.Scenario{}, nil).Once()
	scenarios.On("Count", mock.Anything, want).Return(int64(0), nil).Once()

	_, _, err := svc.List(context.Background(), requests.ListScenarios{
		ListParams:    common.ListParams{Search: " hotel ", Page: 2, PageSize: 5},
		TopicID:       &topicID,
		PublishStatus: enums.PublishStatusDraft,
		CEFRLevel:     enums.ScenarioDifficultyB2,
	}, true)
	require.NoError(t, err)
}

func requireAppError(t *testing.T, err error, status int) {
	t.Helper()
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	require.Equal(t, status, appErr.Status)
}

func TestScenarioList(t *testing.T) {
	topicID := "99999999-9999-9999-9999-999999999999"
	tests := []struct {
		name      string
		req       requests.ListScenarios
		setup     func(*repomocks.MockScenarioRepository)
		wantItems int
		wantTotal int64
		wantErr   int
	}{
		{
			name: "returns built-in scenarios",
			req:  requests.ListScenarios{ListParams: common.ListParams{Page: 1, PageSize: 20}},
			setup: func(repo *repomocks.MockScenarioRepository) {
				f := repositories.ScenarioFilter{OnlyPublished: true, Limit: 20, Offset: 0}
				repo.On("List", mock.Anything, f).Return([]*models.Scenario{{ID: "a"}}, nil).Once()
				repo.On("Count", mock.Anything, f).Return(int64(1), nil).Once()
			},
			wantItems: 1,
			wantTotal: 1,
		},
		{
			name: "topic filter is passed through",
			req: requests.ListScenarios{
				ListParams: common.ListParams{Page: 1, PageSize: 20},
				TopicID:    &topicID,
			},
			setup: func(repo *repomocks.MockScenarioRepository) {
				f := repositories.ScenarioFilter{TopicID: &topicID, OnlyPublished: true, Limit: 20, Offset: 0}
				repo.On("List", mock.Anything, f).Return([]*models.Scenario{}, nil).Once()
				repo.On("Count", mock.Anything, f).Return(int64(0), nil).Once()
			},
			wantTotal: 0,
		},
		{
			name: "list failure maps to 500",
			req:  requests.ListScenarios{ListParams: common.ListParams{Page: 1, PageSize: 20}},
			setup: func(repo *repomocks.MockScenarioRepository) {
				f := repositories.ScenarioFilter{OnlyPublished: true, Limit: 20, Offset: 0}
				repo.On("List", mock.Anything, f).Return(nil, boomErr{}).Once()
			},
			wantErr: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockScenarioRepository(t)
			tt.setup(repo)
			svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

			items, total, err := svc.List(context.Background(), tt.req, false)

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Len(t, items, tt.wantItems)
			assert.Equal(t, tt.wantTotal, total)
		})
	}
}

// Admin list forwards isAdmin through as onlyPublished=false, so drafts
// from every scenario show up — the mock's exact-args expectation fails if
// the service drops or hardcodes the flag along the way.
func TestScenarioList_AdminSeesDrafts(t *testing.T) {
	repo := repomocks.NewMockScenarioRepository(t)
	f := repositories.ScenarioFilter{OnlyPublished: false, Limit: 20, Offset: 0}
	repo.On("List", mock.Anything, f).
		Return([]*models.Scenario{{ID: "a"}}, nil).Once()
	repo.On("Count", mock.Anything, f).Return(int64(1), nil).Once()
	svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

	items, total, err := svc.List(context.Background(), requests.ListScenarios{ListParams: common.ListParams{Page: 1, PageSize: 20}}, true)

	require.NoError(t, err)
	assert.Len(t, items, 1)
	assert.Equal(t, int64(1), total)
}

func TestScenarioTopicsPreview(t *testing.T) {
	b2 := "B2"
	tests := []struct {
		name          string
		previewK      int
		difficulty    *string
		search        string
		onlyPublished bool
		setup         func(*repomocks.MockScenarioTopicRepository)
		wantTopics    int
		wantPreviews  []int
		wantShort     []string
		wantErr       int
	}{
		{
			name:     "zero k clamps to three and banners carry topics with previews",
			previewK: 0,
			setup: func(topics *repomocks.MockScenarioTopicRepository) {
				topics.On("ListWithPreview", mock.Anything, repositories.ScenarioTopicPreviewFilter{PreviewK: 3}).
					Return([]*models.ScenarioTopic{
						{
							ID: "t1", Slug: "job-interviews", ShortName: "Job interviews", Position: 1,
							Scenarios: []*models.Scenario{
								{ID: "s1", TopicID: "t1"},
								{ID: "s2", TopicID: "t1"},
							},
						},
						{
							ID: "t2", Slug: "product-pitch", ShortName: "Product pitch", Position: 4,
						},
					}, nil).Once()
			},
			wantTopics:   2,
			wantPreviews: []int{2, 0},
			wantShort:    []string{"Job interviews", "Product pitch"},
		},
		{
			name:       "huge k clamps to six and passes filters through",
			previewK:   999,
			difficulty: &b2,
			search:     "pitch",
			setup: func(topics *repomocks.MockScenarioTopicRepository) {
				topics.On("ListWithPreview", mock.Anything, repositories.ScenarioTopicPreviewFilter{PreviewK: 6, Difficulty: &b2, Search: "pitch"}).
					Return([]*models.ScenarioTopic{}, nil).Once()
			},
			wantTopics:   0,
			wantPreviews: []int{},
			wantShort:    []string{},
		},
		{
			name:          "learner scope forwards onlyPublished",
			previewK:      3,
			onlyPublished: true,
			setup: func(topics *repomocks.MockScenarioTopicRepository) {
				topics.On("ListWithPreview", mock.Anything, repositories.ScenarioTopicPreviewFilter{PreviewK: 3, OnlyPublished: true}).
					Return([]*models.ScenarioTopic{}, nil).Once()
			},
			wantTopics:   0,
			wantPreviews: []int{},
			wantShort:    []string{},
		},
		{
			name:     "repo failure maps to 500",
			previewK: 3,
			setup: func(topics *repomocks.MockScenarioTopicRepository) {
				topics.On("ListWithPreview", mock.Anything, repositories.ScenarioTopicPreviewFilter{PreviewK: 3}).
					Return(nil, boomErr{}).Once()
			},
			wantErr: http.StatusInternalServerError,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			topics := repomocks.NewMockScenarioTopicRepository(t)
			tt.setup(topics)
			svc := services.NewScenarioService(repomocks.NewMockScenarioRepository(t), topics)

			got, err := svc.ListTopicsWithPreview(context.Background(), repositories.ScenarioTopicPreviewFilter{
				PreviewK: tt.previewK, Difficulty: tt.difficulty, Search: tt.search, OnlyPublished: tt.onlyPublished,
			})

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			require.Len(t, got, tt.wantTopics)
			for i, topic := range got {
				assert.Len(t, topic.Scenarios, tt.wantPreviews[i])
				assert.Equal(t, tt.wantShort[i], topic.ShortName)
			}
		})
	}
}

func TestScenarioGetByID(t *testing.T) {
	tests := []struct {
		name    string
		id      string
		setup   func(*repomocks.MockScenarioRepository)
		wantID  string
		wantErr int
	}{
		{
			name: "returns the scenario",
			id:   "01b9a032-e2cf-5bb0-8df5-7bf49704bee8",
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetByID", mock.Anything, "01b9a032-e2cf-5bb0-8df5-7bf49704bee8").
					Return(&models.Scenario{ID: "01b9a032-e2cf-5bb0-8df5-7bf49704bee8", Title: "Behavioral questions on leadership"}, nil).Once()
			},
			wantID: "01b9a032-e2cf-5bb0-8df5-7bf49704bee8",
		},
		{
			name: "unknown id maps to 404",
			id:   "00000000-0000-0000-0000-000000000000",
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetByID", mock.Anything, "00000000-0000-0000-0000-000000000000").
					Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantErr: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockScenarioRepository(t)
			tt.setup(repo)
			svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

			got, err := svc.GetByID(context.Background(), tt.id)

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.wantID, got.ID)
		})
	}
}

func TestScenarioGetDetail(t *testing.T) {
	scenarioID := "3a8b3191-c8a3-5855-8e05-0a268cedac3e"
	full := &models.Scenario{
		ID: scenarioID, Title: "Sprint retrospective", Status: enums.PublishStatusPublished,
		Persona: &models.Persona{ID: "473d21cd-6a87-5e3a-b4eb-b9638b9d2bb2", Name: "Tom"},
		Topic:   &models.ScenarioTopic{ID: "9735face-d870-5b51-ae3a-e18768a282fc", ShortName: "Architecture reviews"},
	}
	bare := &models.Scenario{
		ID: scenarioID, Title: "Sprint retrospective", Status: enums.PublishStatusPublished,
		Topic: &models.ScenarioTopic{ID: "9735face-d870-5b51-ae3a-e18768a282fc", ShortName: "Architecture reviews"},
	}
	tests := []struct {
		name        string
		id          string
		setup       func(*repomocks.MockScenarioRepository)
		wantPersona bool
		wantErr     int
	}{
		{
			name: "full detail with persona and topic",
			id:   scenarioID,
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetail", mock.Anything, scenarioID).Return(full, nil).Once()
			},
			wantPersona: true,
		},
		{
			name: "missing persona degrades to nil",
			id:   scenarioID,
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetail", mock.Anything, scenarioID).Return(bare, nil).Once()
			},
			wantPersona: false,
		},
		{
			name: "unknown scenario maps to 404",
			id:   "00000000-0000-0000-0000-000000000000",
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetail", mock.Anything, "00000000-0000-0000-0000-000000000000").
					Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantErr: http.StatusNotFound,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockScenarioRepository(t)
			tt.setup(repo)
			svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

			got, err := svc.GetDetail(context.Background(), tt.id, "user_1", false)

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, scenarioID, got.ID)
			require.NotNil(t, got.Topic)
			assert.Equal(t, "Architecture reviews", got.Topic.ShortName)
			if tt.wantPersona {
				require.NotNil(t, got.Persona)
				assert.Equal(t, "Tom", got.Persona.Name)
			} else {
				assert.Nil(t, got.Persona)
			}
		})
	}
}

// A draft scenario is invisible to non-admins (404) but visible to admins —
// same rule as vocabulary items/decks and video exercises.
func TestScenarioGetDetail_DraftVisibility(t *testing.T) {
	scenarioID := "3a8b3191-c8a3-5855-8e05-0a268cedac3e"
	draft := &models.Scenario{ID: scenarioID, Status: enums.PublishStatusDraft}

	t.Run("hidden from non-admin", func(t *testing.T) {
		repo := repomocks.NewMockScenarioRepository(t)
		repo.On("GetDetail", mock.Anything, scenarioID).Return(draft, nil).Once()
		svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

		got, err := svc.GetDetail(context.Background(), scenarioID, "user_1", false)
		requireAppError(t, err, http.StatusNotFound)
		assert.Nil(t, got)
	})

	t.Run("visible to admin", func(t *testing.T) {
		repo := repomocks.NewMockScenarioRepository(t)
		repo.On("GetDetail", mock.Anything, scenarioID).Return(draft, nil).Once()
		svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

		got, err := svc.GetDetail(context.Background(), scenarioID, "admin_1", true)
		require.NoError(t, err)
		require.NotNil(t, got)
	})
}

// A published scenario is visible to every caller — content gating is
// removed, so there is no premium 403 on the detail path.
func TestScenarioGetDetail_NoPremiumGating(t *testing.T) {
	scenarioID := "3a8b3191-c8a3-5855-8e05-0a268cedac3e"
	scenario := &models.Scenario{ID: scenarioID, Status: enums.PublishStatusPublished}

	repo := repomocks.NewMockScenarioRepository(t)
	repo.On("GetDetail", mock.Anything, scenarioID).Return(scenario, nil).Once()
	svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

	got, err := svc.GetDetail(context.Background(), scenarioID, "user_1", false)
	require.NoError(t, err)
	require.NotNil(t, got)
}

// Create maps the nested Details document (ScenarioDetailInput ->
// ScenarioDetail) field by field despite the two types having different
// names — copier matches by Go field name, recursing into nested structs
// the same way regardless of the named type. Also pins: Create always
// starts a scenario as draft.
func TestScenarioCreate_MapsDetailsAndStartsDraft(t *testing.T) {
	repo := repomocks.NewMockScenarioRepository(t)
	repo.On("Create", mock.Anything, mock.MatchedBy(func(m *models.Scenario) bool {
		return m.Status == enums.PublishStatusDraft &&
			m.Details.Role == "interviewer" &&
			m.Details.InterlocutorRole == "candidate" &&
			m.Details.GoalFormat == "pass" &&
			assert.ObjectsAreEqual([]string{"a", "b"}, m.Details.Context) &&
			m.Details.Opening.Label == "Hi" &&
			m.Details.Opening.Text == "Hello there" &&
			assert.ObjectsAreEqual([]string{"x", "y"}, m.Details.Vocab)
	})).Return(nil).Once()
	svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

	_, err := svc.Create(context.Background(), requests.CreateScenario{
		TopicID:     "11111111-1111-1111-1111-111111111111",
		Title:       "Test",
		CEFRLevel:   "B2",
		MaxDuration: 10,
		Details: requests.ScenarioDetailInput{
			Role:             "interviewer",
			InterlocutorRole: "candidate",
			GoalFormat:       "pass",
			Context:          []string{"a", "b"},
			Opening:          requests.DetailOpeningInput{Label: "Hi", Text: "Hello there"},
			Vocab:            []string{"x", "y"},
		},
	})

	require.NoError(t, err)
}

// Update only touches Status when the request explicitly sets it.
func TestScenarioUpdate_PublishesOnExplicitStatus(t *testing.T) {
	scenarioID := "3a8b3191-c8a3-5855-8e05-0a268cedac3e"
	repo := repomocks.NewMockScenarioRepository(t)
	repo.On("GetByID", mock.Anything, scenarioID).
		Return(&models.Scenario{ID: scenarioID, Status: enums.PublishStatusDraft}, nil).Once()
	repo.On("Update", mock.Anything, mock.MatchedBy(func(m *models.Scenario) bool {
		return m.Status == enums.PublishStatusPublished
	})).Return(nil).Once()
	svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

	published := enums.PublishStatusPublished
	_, err := svc.Update(context.Background(), scenarioID, requests.UpdateScenario{Status: &published})

	require.NoError(t, err)
}

// Objectives are a full replace when present, server-assigning 1-based ids,
// and untouched when the request omits them (publish/unpublish sends only
// status).
func TestScenarioUpdate_Objectives(t *testing.T) {
	scenarioID := "3a8b3191-c8a3-5855-8e05-0a268cedac3e"
	existing := `[{"id":1,"label":"Keep me","hint":""}]`

	t.Run("replace assigns ids", func(t *testing.T) {
		repo := repomocks.NewMockScenarioRepository(t)
		repo.On("GetByID", mock.Anything, scenarioID).
			Return(&models.Scenario{ID: scenarioID, Objectives: []byte(existing)}, nil).Once()
		repo.On("Update", mock.Anything, mock.MatchedBy(func(m *models.Scenario) bool {
			var objs []models.ScenarioObjective
			if err := json.Unmarshal(m.Objectives, &objs); err != nil {
				return false
			}
			return len(objs) == 2 &&
				objs[0].ID == 1 && objs[0].Label == "Greet" &&
				objs[1].ID == 2 && objs[1].Label == "Order" && objs[1].Hint == "Ask for one drink"
		})).Return(nil).Once()
		svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

		_, err := svc.Update(context.Background(), scenarioID, requests.UpdateScenario{
			Objectives: []requests.ScenarioObjectiveInput{
				{Label: "Greet"},
				{Label: "Order", Hint: "Ask for one drink"},
			},
		})

		require.NoError(t, err)
	})

	t.Run("omitted objectives keep the stored value", func(t *testing.T) {
		repo := repomocks.NewMockScenarioRepository(t)
		repo.On("GetByID", mock.Anything, scenarioID).
			Return(&models.Scenario{ID: scenarioID, Objectives: []byte(existing)}, nil).Once()
		repo.On("Update", mock.Anything, mock.MatchedBy(func(m *models.Scenario) bool {
			return string(m.Objectives) == existing
		})).Return(nil).Once()
		svc := services.NewScenarioService(repo, repomocks.NewMockScenarioTopicRepository(t))

		published := enums.PublishStatusPublished
		_, err := svc.Update(context.Background(), scenarioID, requests.UpdateScenario{Status: &published})

		require.NoError(t, err)
	})
}

func TestScenarioGetDetailBySlug(t *testing.T) {
	full := &models.Scenario{
		ID:     "3a8b3191-c8a3-5855-8e05-0a268cedac3e",
		Slug:   "ordering-coffee-to-go",
		Title:  "Ordering coffee to go",
		Status: enums.PublishStatusPublished,
		Persona: &models.Persona{
			ID:   "473d21cd-6a87-5e3a-b4eb-b9638b9d2bb2",
			Name: "Maya",
		},
		Topic: &models.ScenarioTopic{
			ID:        "9735face-d870-5b51-ae3a-e18768a282fc",
			ShortName: "Food & drink",
		},
	}
	draft := &models.Scenario{
		ID:     "4b9c42a2-d9b4-6966-9f16-1b379dfebd4f",
		Slug:   "draft-scenario",
		Status: enums.PublishStatusDraft,
	}
	free := &models.Scenario{
		ID:     "5c0d53b3-eac5-7077-a027-2c48ae0fce50",
		Slug:   "free-scenario",
		Status: enums.PublishStatusPublished,
	}

	tests := []struct {
		name      string
		slug      string
		isAdmin   bool
		setup     func(*repomocks.MockScenarioRepository)
		wantErr   int
		wantTopic bool
	}{
		{
			name: "found: returns topic and persona",
			slug: "ordering-coffee-to-go",
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetailBySlug", mock.Anything, "ordering-coffee-to-go").Return(full, nil).Once()
			},
			wantTopic: true,
		},
		{
			name: "unknown slug returns 404",
			slug: "no-such-scenario",
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetailBySlug", mock.Anything, "no-such-scenario").Return(nil, gorm.ErrRecordNotFound).Once()
			},
			wantErr: http.StatusNotFound,
		},
		{
			name: "draft hidden from non-admin",
			slug: "draft-scenario",
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetailBySlug", mock.Anything, "draft-scenario").Return(draft, nil).Once()
			},
			wantErr: http.StatusNotFound,
		},
		{
			name:    "draft visible to admin",
			slug:    "draft-scenario",
			isAdmin: true,
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetailBySlug", mock.Anything, "draft-scenario").Return(draft, nil).Once()
			},
		},
		{
			name: "published scenario visible to every caller",
			slug: "free-scenario",
			setup: func(repo *repomocks.MockScenarioRepository) {
				repo.On("GetDetailBySlug", mock.Anything, "free-scenario").Return(free, nil).Once()
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := repomocks.NewMockScenarioRepository(t)
			tt.setup(repo)
			svc := services.NewScenarioService(
				repo,
				repomocks.NewMockScenarioTopicRepository(t),
			)

			got, err := svc.GetDetailBySlug(context.Background(), tt.slug, "user_1", tt.isAdmin)

			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, tt.slug, got.Slug)
			if tt.wantTopic {
				require.NotNil(t, got.Topic)
				require.NotNil(t, got.Persona)
			}
		})
	}
}
