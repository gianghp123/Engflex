package tests

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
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
)

func TestVocabularyItemService_AddWord(t *testing.T) {
	const user = "user_1"
	const itemID = "33333333-3333-3333-3333-333333333333"
	noun := "noun"

	tests := []struct {
		name             string
		req              requests.AddUserVocabularyWord
		item             *models.VocabularyItem
		itemErr          error
		createErr        error
		created          *models.VocabularyItem
		enrolled         bool
		count            int64
		wantSource       enums.VocabularySource
		wantStatus       int
		wantStub         *bool
		wantEnrolledNote *string
		preNote          *string
		wantNoteFilled   *string
		check            func(t *testing.T, got *models.VocabularyItem, created *models.VocabularyItem)
	}{
		{
			name: "new term creates a private entry and enrols it",
			req: requests.AddUserVocabularyWord{
				Term: "  Give   Up  ", CEFR: "B2", Definition: "to stop trying",
				PartOfSpeech: &noun, SourceType: "lesson",
				Context: "Never give up on a hard bug.",
			},
			itemErr:    gorm.ErrRecordNotFound,
			created:    &models.VocabularyItem{ID: itemID, Term: "Give Up"},
			wantSource: enums.VocabularySourceLesson,
			check: func(t *testing.T, got *models.VocabularyItem, created *models.VocabularyItem) {
				require.NotNil(t, created)
				assert.Equal(t, "Give Up", created.Term, "display case is preserved")
				require.NotNil(t, created.CEFR)
				assert.Equal(t, enums.CEFRB2, *created.CEFR)
				require.NotNil(t, created.CreatedByUserID)
				assert.Equal(t, user, *created.CreatedByUserID)
				assert.Equal(t, enums.PublishStatusPublished, created.Status)
				require.NotNil(t, created.PartOfSpeech)
				assert.Equal(t, enums.VocabularyPartOfSpeechNoun, *created.PartOfSpeech)
				require.NotEmpty(t, created.Details.Contexts, "the learner's sentence is kept")
				assert.Equal(t, "Never give up on a hard bug.", created.Details.Contexts[0].Quote)
			},
		},
		{
			name: "stub create marks details.stub",
			req: requests.AddUserVocabularyWord{
				Term: "flimflam", Definition: "", CEFR: "B1",
				Context: "That flimflam cost me a week.",
			},
			itemErr:    gorm.ErrRecordNotFound,
			created:    &models.VocabularyItem{ID: itemID, Term: "flimflam"},
			wantStub:   boolPtr(true),
			wantSource: enums.VocabularySourceManual,
		},
		{
			name: "normal create is not a stub",
			req: requests.AddUserVocabularyWord{
				Term: "flimflam", Definition: "a swindle", CEFR: "B1",
			},
			itemErr:    gorm.ErrRecordNotFound,
			created:    &models.VocabularyItem{ID: itemID, Term: "flimflam"},
			wantStub:   boolPtr(false),
			wantSource: enums.VocabularySourceManual,
		},
		{
			name: "enroll writes context into note when new",
			req: requests.AddUserVocabularyWord{
				Term: "bank", CEFR: "B1", Context: "She sat on the river bank.",
			},
			item:             &models.VocabularyItem{ID: itemID, Term: "bank"},
			wantEnrolledNote: strPtr("She sat on the river bank."),
		},
		{
			name: "blank context leaves note empty",
			req:  requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1", Context: "   "},
			item: &models.VocabularyItem{ID: itemID, Term: "bank"},
		},
		{
			name:     "enroll fills a NULL note on re-save",
			req:      requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1", Context: "She sat on the river bank."},
			item:     &models.VocabularyItem{ID: itemID, Term: "bank"},
			enrolled: true, preNote: nil, wantNoteFilled: strPtr("She sat on the river bank."),
		},
		{
			name:     "enroll never overwrites an existing note",
			req:      requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1", Context: "different sentence"},
			item:     &models.VocabularyItem{ID: itemID, Term: "bank"},
			enrolled: true, preNote: strPtr("my own note"),
		},
		{
			name:     "personal hit is reused, never rewritten",
			req:      requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1"},
			item:     &models.VocabularyItem{ID: itemID, Term: "bank", CreatedByUserID: strPtr(user)},
			enrolled: true,
		},
		{
			name: "populated details are mapped, sanitized and capped",
			req: requests.AddUserVocabularyWord{
				Term:    "serendipity",
				CEFR:    "B2",
				Context: "Serendipity led to the discovery.",
				Details: &requests.VocabularyDetails{
					LongDefinition: strings.Repeat("z", 500),
					Contexts: []requests.VocabularyContext{
						{Label: "dup", Quote: "Serendipity led to the discovery."},
						{Label: "c1", Quote: "q1"},
						{Label: "c2", Quote: "q2"},
						{Label: "empty", Quote: "   "},
						{Label: "c3", Quote: "q3"},
						{Label: "c4", Quote: "q4"},
					},
					Collocations: []requests.Collocation{
						{Phrase: "p1"}, {Phrase: "p2"}, {Phrase: "p3"},
						{Phrase: "p4"}, {Phrase: "p5"}, {Phrase: "p6"},
						{Phrase: "p7"},
					},
					WordForms: []requests.WordForm{
						{FormType: "f1", Forms: []string{"a"}},
						{FormType: "f2", Forms: []string{"b"}},
						{FormType: "f3", Forms: []string{"c"}},
						{FormType: "f4", Forms: []string{"d"}},
						{FormType: "f5", Forms: []string{"e"}},
					},
				},
			},
			itemErr:    gorm.ErrRecordNotFound,
			created:    &models.VocabularyItem{ID: itemID, Term: "serendipity"},
			wantSource: enums.VocabularySourceManual,
			check: func(t *testing.T, got *models.VocabularyItem, created *models.VocabularyItem) {
				require.NotNil(t, created)
				assert.Len(t, []rune(created.Details.LongDefinition), 400, "over-long fields truncate to the cap")
				require.Len(t, created.Details.Contexts, 4, "contexts cap at 4")
				assert.Equal(t,
					[]string{"Serendipity led to the discovery.", "q1", "q2", "q3"},
					[]string{created.Details.Contexts[0].Quote, created.Details.Contexts[1].Quote, created.Details.Contexts[2].Quote, created.Details.Contexts[3].Quote},
					"learner sentence first and unduplicated; empty quote dropped without consuming a slot; q4 cut by the cap",
				)
				require.Len(t, created.Details.Collocations, 6, "collocations cap at 6")
				assert.Equal(t, "p1", created.Details.Collocations[0].Phrase)
				assert.Equal(t, "p6", created.Details.Collocations[5].Phrase)
				require.Len(t, created.Details.WordForms, 4, "word forms cap at 4")
				assert.Equal(t, "f1", created.Details.WordForms[0].FormType)
				assert.Equal(t, "f4", created.Details.WordForms[3].FormType)
			},
		},
		{
			name:       "curated hit is enrolled, not copied",
			req:        requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1", SourceType: "video", SourceID: strPtr("44444444-4444-4444-4444-444444444444")},
			item:       &models.VocabularyItem{ID: itemID, Term: "bank"},
			wantSource: enums.VocabularySourceVideo,
		},
		{
			name:       "a typed definition for an existing curated word is rejected",
			req:        requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1", Definition: "my own definition"},
			item:       &models.VocabularyItem{ID: itemID, Term: "bank", Definition: "a financial institution"},
			wantStatus: http.StatusConflict,
		},
		{
			name:       "blank term is a 400",
			req:        requests.AddUserVocabularyWord{Term: "   ", CEFR: "B2"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "punctuation-only term is a 400",
			req:        requests.AddUserVocabularyWord{Term: "!!!", CEFR: "B1"},
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "new enrolment over the cap is a 422",
			req:        requests.AddUserVocabularyWord{Term: "serendipity", CEFR: "C1"},
			itemErr:    gorm.ErrRecordNotFound,
			created:    &models.VocabularyItem{ID: itemID, Term: "serendipity"},
			count:      common.MaxUserWords,
			wantStatus: http.StatusUnprocessableEntity,
		},
		{
			name:     "re-adding a saved word is not capped",
			req:      requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1"},
			item:     &models.VocabularyItem{ID: itemID, Term: "bank"},
			enrolled: true,
			count:    common.MaxUserWords,
		},
		{
			name:       "duplicate create race re-reads the winner",
			req:        requests.AddUserVocabularyWord{Term: "bank", CEFR: "B1"},
			itemErr:    gorm.ErrRecordNotFound,
			created:    &models.VocabularyItem{ID: itemID, Term: "bank"},
			createErr:  &pgconn.PgError{Code: "23505"},
			wantSource: enums.VocabularySourceManual,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			itemRepo := mocks.NewMockVocabularyItemRepository(t)
			userRepo := mocks.NewMockUserVocabularyRepository(t)
			svc := services.NewVocabularyItemService(itemRepo, userRepo)

			if tt.wantStatus == http.StatusBadRequest {
				_, err := svc.AddWord(context.Background(), user, tt.req)
				requireAppError(t, err, http.StatusBadRequest)
				return
			}
			if tt.wantStatus == http.StatusConflict {
				itemRepo.On("GetVisibleByTermKey", mock.Anything, user, mock.Anything).
					Return(tt.item, nil).Once()
				_, err := svc.AddWord(context.Background(), user, tt.req)
				requireAppError(t, err, http.StatusConflict)
				return
			}

			itemRepo.On("GetVisibleByTermKey", mock.Anything, user, mock.Anything).
				Return(tt.item, tt.itemErr).Once()
			var created *models.VocabularyItem
			if tt.itemErr == gorm.ErrRecordNotFound {
				itemRepo.On("Create", mock.Anything, mock.Anything).
					Run(func(args mock.Arguments) {
						created = args.Get(1).(*models.VocabularyItem)
						created.ID = itemID
					}).
					Return(tt.createErr).Once()
				if tt.createErr != nil {
					itemRepo.On("GetVisibleByTermKey", mock.Anything, user, mock.Anything).
						Return(tt.created, nil).Once()
				}
			}

			var enrolledRow *models.UserVocabulary
			if tt.enrolled {
				userRepo.On("Get", mock.Anything, user, itemID).
					Return(&models.UserVocabulary{UserID: user, ItemID: itemID, Note: tt.preNote}, nil).Once()
				if tt.wantNoteFilled != nil {
					userRepo.On("FillNoteIfNull", mock.Anything, user, itemID, mock.MatchedBy(func(note *string) bool {
						return note != nil && *note == *tt.wantNoteFilled
					})).Return(nil).Once()
				}
			} else {
				userRepo.On("Get", mock.Anything, user, itemID).
					Return(nil, gorm.ErrRecordNotFound).Once()
				userRepo.On("CountByUser", mock.Anything, user).Return(tt.count, nil).Once()
				if tt.count < common.MaxUserWords {
					userRepo.On("Upsert", mock.Anything, mock.Anything).
						Run(func(args mock.Arguments) {
							enrolledRow = args.Get(1).(*models.UserVocabulary)
						}).
						Return(nil).Once()
				}
			}

			got, err := svc.AddWord(context.Background(), user, tt.req)
			if tt.wantStatus != 0 {
				requireAppError(t, err, tt.wantStatus)
				return
			}
			require.NoError(t, err)
			if tt.wantSource != "" {
				require.NotNil(t, enrolledRow, "expected an enrolment")
				assert.Equal(t, tt.wantSource, enrolledRow.SourceType)
			}
			if tt.wantStub != nil {
				require.NotNil(t, got)
				assert.Equal(t, *tt.wantStub, got.Details.Stub)
			}
			if tt.wantEnrolledNote != nil {
				require.NotNil(t, enrolledRow, "expected an enrolment")
				require.NotNil(t, enrolledRow.Note)
				assert.Equal(t, *tt.wantEnrolledNote, *enrolledRow.Note)
			}
			if tt.check != nil {
				tt.check(t, got, created)
			}
		})
	}
}

func boolPtr(v bool) *bool { return &v }
