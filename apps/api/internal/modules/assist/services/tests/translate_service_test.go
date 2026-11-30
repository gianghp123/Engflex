package tests

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/common"
	llmmocks "engflex-api/internal/llm/mocks"
	"engflex-api/internal/modules/assist/dtos/requests"
	"engflex-api/internal/modules/assist/schemas"
	"engflex-api/internal/modules/assist/services"
)

func TestTranslateService_Translate(t *testing.T) {
	fill := func(out schemas.Translation) func(args mock.Arguments) {
		return func(args mock.Arguments) {
			*args.Get(2).(*schemas.Translation) = out
		}
	}

	tests := []struct {
		name    string
		req     requests.Translate
		setup   func(*llmmocks.MockLLMClient)
		want    string
		wantErr int
	}{
		{
			name: "translates and trims",
			req:  requests.Translate{Text: "give up", Language: "vi"},
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything,
					schemas.TranslationSchemaName, mock.Anything).
					Run(fill(schemas.Translation{Translation: "  từ bỏ  "})).Return(nil).Once()
			},
			want: "từ bỏ",
		},
		{
			name:    "blank text is a 400",
			req:     requests.Translate{Text: "   ", Language: "vi"},
			setup:   func(*llmmocks.MockLLMClient) {},
			wantErr: http.StatusBadRequest,
		},
		{
			name:    "missing language is a 400",
			req:     requests.Translate{Text: "give up"},
			setup:   func(*llmmocks.MockLLMClient) {},
			wantErr: http.StatusBadRequest,
		},
		{
			name:    "unassigned language is a 400",
			req:     requests.Translate{Text: "give up", Language: "zz"},
			setup:   func(*llmmocks.MockLLMClient) {},
			wantErr: http.StatusBadRequest,
		},
		{
			name: "engine failure is a 503",
			req:  requests.Translate{Text: "give up", Language: "vi"},
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything,
					mock.Anything, mock.Anything).Return(errors.New("boom")).Once()
			},
			wantErr: http.StatusServiceUnavailable,
		},
		{
			name: "empty output is a 503",
			req:  requests.Translate{Text: "give up", Language: "vi"},
			setup: func(client *llmmocks.MockLLMClient) {
				client.On("CompleteStructured", mock.Anything, mock.Anything, mock.Anything,
					mock.Anything, mock.Anything).
					Run(fill(schemas.Translation{Translation: "  "})).Return(nil).Once()
			},
			wantErr: http.StatusServiceUnavailable,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			client := llmmocks.NewMockLLMClient(t)
			tt.setup(client)
			svc := services.NewTranslateService(client)

			got, err := svc.Translate(context.Background(), tt.req)
			if tt.wantErr != 0 {
				requireAppError(t, err, tt.wantErr)
				assert.Nil(t, got)
				return
			}
			require.NoError(t, err)
			require.NotNil(t, got)
			assert.Equal(t, tt.want, got.Translation)
		})
	}
}

func requireAppError(t *testing.T, err error, want int) *common.AppError {
	t.Helper()
	require.Error(t, err)
	var appErr *common.AppError
	require.ErrorAs(t, err, &appErr)
	assert.Equal(t, want, appErr.Status)
	return appErr
}
