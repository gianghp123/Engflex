package tests

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"

	"engflex-api/internal/common/enums"
	"engflex-api/internal/database/models"
	repomocks "engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/llm"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/vocabulary/dtos/requests"
	"engflex-api/internal/modules/vocabulary/dtos/responses"
	"engflex-api/internal/modules/vocabulary/schemas"
	"engflex-api/internal/modules/vocabulary/services"
)

// TestGenerateWordDraft pins the draft endpoint's service contract: the
// engine output is normalized and mapped; engine failure and unusable output
// are both a 503 with nothing written; a blank term never reaches the engine
// or the dictionary.
func TestGenerateWordDraft(t *testing.T) {
	valid := schemas.WordDraft{
		Definition:   "Arriving exactly on time.",
		CEFR:         "B2",
		PartOfSpeech: "adjective",
		Details: schemas.WordDraftDetails{
			Syllables: "punc.tu.al",
			Contexts: []schemas.WordDraftContext{
				{Label: "At work", Quote: "She is always punctual."},
			},
			Collocations: []schemas.WordDraftCollocation{
				{Phrase: "a punctual start", Pattern: "adj + noun", Example: "We had a punctual start."},
			},
			WordForms: []schemas.WordDraftWordForm{
				{FormType: "noun", Forms: []string{"punctuality"}},
			},
		},
	}

	fill := func(out schemas.WordDraft) func(args mock.Arguments) {
		return func(args mock.Arguments) {
			*args.Get(2).(*schemas.WordDraft) = out
		}
	}

	tests := []struct {
		name      string
		req       requests.GenerateWordDraft
		setup     func(*llmmocks.MockLLMClient)
		lookup    bool
		lookupErr error
		wantErr   int
		check     func(t *testing.T, d *responses.WordDraft)
	}{
		{
			name:   "draft is normalized and mapped",
			req:    requests.GenerateWordDraft{Term: "punctual", Context: "She is always punctual."},
			lookup: true,
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, schemas.WordDraftSchemaName, mock.Anything).
					Run(fill(valid)).Return(nil).Once()
			},
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "llm", d.Source)
				require.Empty(t, d.ItemID)
				require.Equal(t, "Arriving exactly on time.", d.Definition)
				require.Equal(t, "B2", d.CEFR)
				require.Equal(t, "adjective", d.PartOfSpeech)
				// The nested slices cross package boundaries (schemas →
				// responses); the conversion must survive non-empty rows.
				// IPA is resolved by the dictionary endpoint, not the draft.
				require.Empty(t, d.Details.IPA)
				require.Equal(t, "punc.tu.al", d.Details.Syllables)
				require.Len(t, d.Details.Contexts, 1)
				require.Equal(t, "At work", d.Details.Contexts[0].Label)
				require.Len(t, d.Details.Collocations, 1)
				require.Len(t, d.Details.WordForms, 1)
			},
		},
		{
			name:    "blank term is a 400",
			req:     requests.GenerateWordDraft{Term: "  "},
			setup:   func(client *llmmocks.MockLLMClient) {},
			wantErr: http.StatusBadRequest,
		},
		{
			name:   "engine failure is a 503",
			req:    requests.GenerateWordDraft{Term: "punctual"},
			lookup: true,
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Return(errors.New("boom")).Once()
			},
			wantErr: http.StatusServiceUnavailable,
		},
		{
			name:   "unusable draft is a 503",
			req:    requests.GenerateWordDraft{Term: "punctual"},
			lookup: true,
			setup: func(client *llmmocks.MockLLMClient) {
				bad := valid
				bad.CEFR = "B1+"
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, mock.Anything, mock.Anything).
					Run(fill(bad)).Return(nil).Once()
			},
			wantErr: http.StatusServiceUnavailable,
		},
		{
			name: "output language vi asks for the vietnamese brief",
			req: requests.GenerateWordDraft{
				LanguageParam: llm.LanguageParam{Language: "vi"},
				Term:          "punctual",
			},
			lookup: true,
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything,
					mock.MatchedBy(func(messages []llm.Message) bool {
						return strings.Contains(messages[0].Content, "Write the explanations in Vietnamese")
					}), mock.Anything, schemas.WordDraftSchemaName, mock.Anything).
					Run(fill(valid)).Return(nil).Once()
			},
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "Arriving exactly on time.", d.Definition)
			},
		},
		{
			name: "output language en keeps the english brief",
			req: requests.GenerateWordDraft{
				LanguageParam: llm.LanguageParam{Language: "en"},
				Term:          "punctual",
			},
			lookup: true,
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything,
					mock.MatchedBy(func(messages []llm.Message) bool {
						return strings.Contains(messages[0].Content, "Write everything in English.")
					}), mock.Anything, schemas.WordDraftSchemaName, mock.Anything).
					Run(fill(valid)).Return(nil).Once()
			},
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "B2", d.CEFR)
			},
		},
		{
			name: "an unassigned language code is a 400",
			req: requests.GenerateWordDraft{
				LanguageParam: llm.LanguageParam{Language: "zz"},
				Term:          "punctual",
			},
			setup:   func(client *llmmocks.MockLLMClient) {},
			wantErr: http.StatusBadRequest,
		},
		{
			name: "a malformed language code is a 400",
			req: requests.GenerateWordDraft{
				LanguageParam: llm.LanguageParam{Language: "not a tag"},
				Term:          "punctual",
			},
			setup:   func(client *llmmocks.MockLLMClient) {},
			wantErr: http.StatusBadRequest,
		},
		{
			name:      "dictionary lookup error falls back to the engine",
			req:       requests.GenerateWordDraft{Term: "punctual"},
			lookup:    true,
			lookupErr: errors.New("db down"),
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, schemas.WordDraftSchemaName, mock.Anything).
					Run(fill(valid)).Return(nil).Once()
			},
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "llm", d.Source)
				require.Equal(t, "Arriving exactly on time.", d.Definition)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := llmmocks.NewMockLLMClient(t)
			tt.setup(client)
			itemRepo := repomocks.NewMockVocabularyItemRepository(t)
			userRepo := repomocks.NewMockUserVocabularyRepository(t)
			if tt.lookup {
				lookupErr := tt.lookupErr
				if lookupErr == nil {
					lookupErr = gorm.ErrRecordNotFound
				}
				itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", mock.Anything).
					Return(nil, lookupErr)
			}
			dictionary := services.NewVocabularyItemService(itemRepo, userRepo)
			svc := services.NewVocabularyWordDraftService(client, dictionary)
			got, err := svc.Generate(context.Background(), "user_1", tt.req)
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				return
			}
			require.NoError(t, err)
			tt.check(t, got)
		})
	}
}

// TestGenerateWordDraftDictionaryFirst pins the dictionary-first contract:
// a usable visible entry fills the draft without calling the LLM, using the
// requested explanation language; stub entries and lookup misses fall back
// to the model.
func TestGenerateWordDraftDictionaryFirst(t *testing.T) {
	validLLM := schemas.WordDraft{
		Definition:   "LLM fallback definition.",
		CEFR:         "B1",
		PartOfSpeech: "noun",
	}
	fillLLM := func(out schemas.WordDraft) func(args mock.Arguments) {
		return func(args mock.Arguments) {
			*args.Get(2).(*schemas.WordDraft) = out
		}
	}

	cefr := enums.CEFRA2
	pos := enums.VocabularyPartOfSpeechVerb
	work := &models.VocabularyItem{
		ID:           "11111111-1111-1111-1111-111111111111",
		Term:         "work",
		Definition:   "Activity involving mental or physical effort.",
		DefinitionVI: "Làm việc, công việc.",
		CEFR:         &cefr,
		PartOfSpeech: &pos,
		Status:       enums.PublishStatusPublished,
		Details: models.VocabularyDetails{
			IPA:              "wɜːk",
			Syllables:        "work",
			StressTip:        "Stress the only syllable.",
			CommonSlip:       "Do not pronounce the r.",
			LongDefinition:   "Long English definition of work.",
			LongDefinitionVI: "Định nghĩa dài bằng tiếng Việt.",
			Etymology:        "Old English weorc.",
			Contexts: []models.VocabularyContext{
				{Label: "At work", Quote: "I go to work by bus."},
			},
			Collocations: []models.Collocation{
				{Phrase: "go to work", Pattern: "verb + noun", Example: "I go to work by bus."},
			},
			WordForms: []models.WordForm{
				{FormType: "verb", Forms: []string{"work"}},
			},
		},
	}
	stub := &models.VocabularyItem{
		ID:         "22222222-2222-2222-2222-222222222222",
		Term:       "punctual",
		Definition: "",
		Details:    models.VocabularyDetails{Stub: true},
	}
	noCEFR := &models.VocabularyItem{
		ID:         "33333333-3333-3333-3333-333333333333",
		Term:       "punctual",
		Definition: "On time.",
		Status:     enums.PublishStatusPublished,
	}

	tests := []struct {
		name       string
		term       string
		language   string
		item       *models.VocabularyItem
		itemKey    string
		lookupErr  error
		setupLLM   func(*llmmocks.MockLLMClient)
		matchedKey string
		check      func(t *testing.T, d *responses.WordDraft)
	}{
		{
			name:     "dictionary hit in vi fills from definitionVi",
			term:     "work",
			language: "vi",
			item:     work,
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "dictionary", d.Source)
				require.Equal(t, work.ID, d.ItemID)
				require.Equal(t, "Làm việc, công việc.", d.Definition)
				require.Equal(t, "A2", d.CEFR)
				require.Equal(t, "verb", d.PartOfSpeech)
				require.Equal(t, "work", d.Details.Syllables)
				require.Equal(t, "Định nghĩa dài bằng tiếng Việt.", d.Details.LongDefinition)
				require.Equal(t, "wɜːk", d.Details.IPA)
				require.Len(t, d.Details.Contexts, 1)
				require.Len(t, d.Details.Collocations, 1)
				require.Len(t, d.Details.WordForms, 1)
				require.Empty(t, d.MatchedForm)
			},
		},
		{
			name:     "dictionary hit in en uses english definition",
			term:     "work",
			language: "en",
			item:     work,
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "dictionary", d.Source)
				require.Equal(t, "Activity involving mental or physical effort.", d.Definition)
				require.Equal(t, "Long English definition of work.", d.Details.LongDefinition)
			},
		},
		{
			name:     "missing definitionVi falls back to english definition",
			term:     "work",
			language: "vi",
			item: func() *models.VocabularyItem {
				it := *work
				it.DefinitionVI = ""
				it.Details.LongDefinitionVI = ""
				return &it
			}(),
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "dictionary", d.Source)
				require.Equal(t, "Activity involving mental or physical effort.", d.Definition)
				require.Equal(t, "Long English definition of work.", d.Details.LongDefinition)
			},
		},
		{
			name:     "dictionary entry without cefr still fills read-only draft",
			term:     "punctual",
			language: "en",
			item:     noCEFR,
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "dictionary", d.Source)
				require.Equal(t, noCEFR.ID, d.ItemID)
				require.Empty(t, d.CEFR)
				require.Equal(t, "On time.", d.Definition)
				// Sparse dictionary rows must still carry arrays, not null,
				// because the dialog renders the draft details directly.
				require.NotNil(t, d.Details.Contexts)
				require.NotNil(t, d.Details.Collocations)
				require.NotNil(t, d.Details.WordForms)
			},
		},
		{
			name:     "stub entry falls back to the engine",
			term:     "punctual",
			language: "en",
			item:     stub,
			setupLLM: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, schemas.WordDraftSchemaName, mock.Anything).
					Run(fillLLM(validLLM)).Return(nil).Once()
			},
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "llm", d.Source)
				require.Empty(t, d.ItemID)
				require.Equal(t, "LLM fallback definition.", d.Definition)
			},
		},
		{
			name:      "lookup error falls back to the engine",
			term:      "punctual",
			language:  "en",
			lookupErr: errors.New("db down"),
			setupLLM: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything, schemas.WordDraftSchemaName, mock.Anything).
					Run(fillLLM(validLLM)).Return(nil).Once()
			},
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "llm", d.Source)
			},
		},
		{
			name:     "inflected term reports matchedForm for the headword",
			term:     "running",
			language: "en",
			item: &models.VocabularyItem{
				ID:         "44444444-4444-4444-4444-444444444444",
				Term:       "run",
				Definition: "Move quickly on foot.",
				CEFR:       &cefr,
				Status:     enums.PublishStatusPublished,
			},
			matchedKey: "running",
			check: func(t *testing.T, d *responses.WordDraft) {
				require.Equal(t, "dictionary", d.Source)
				require.Equal(t, "running", d.MatchedForm)
				require.Equal(t, "44444444-4444-4444-4444-444444444444", d.ItemID)
				require.Equal(t, "Move quickly on foot.", d.Definition)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := llmmocks.NewMockLLMClient(t)
			if tt.setupLLM != nil {
				tt.setupLLM(client)
			}
			itemRepo := repomocks.NewMockVocabularyItemRepository(t)
			userRepo := repomocks.NewMockUserVocabularyRepository(t)
			if tt.item != nil {
				if tt.matchedKey != "" {
					itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", tt.matchedKey).
						Return(nil, gorm.ErrRecordNotFound).Once()
					itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", "run").
						Return(tt.item, nil).Once()
				} else {
					itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", mock.Anything).
						Return(tt.item, nil).Once()
				}
				userRepo.On("Get", mock.Anything, "user_1", tt.item.ID).
					Return(nil, gorm.ErrRecordNotFound).Once()
			} else {
				itemRepo.On("GetVisibleByTermKey", mock.Anything, "user_1", mock.Anything).
					Return(nil, tt.lookupErr)
				if tt.lookupErr == nil {
					// Lookup stops on the first non-not-found error; a nil error
					// would be a bug in the lookup contract. This case is
					// covered by lookupErr.
					t.Fatal("dictionary-first case needs an item or lookupErr")
				}
			}
			dictionary := services.NewVocabularyItemService(itemRepo, userRepo)
			svc := services.NewVocabularyWordDraftService(client, dictionary)
			got, err := svc.Generate(context.Background(), "user_1", requests.GenerateWordDraft{
				LanguageParam: llm.LanguageParam{Language: tt.language},
				Term:          tt.term,
			})
			require.NoError(t, err)
			tt.check(t, got)
		})
	}
}
