package tests

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories/mocks"
	"engflex-api/internal/modules/vocabulary/services"
)

type fakeTTS struct {
	audio []byte
	err   error
	calls int
	text  string
	lang  string
}

func (f *fakeTTS) TTS(_ context.Context, text, lang string) ([]byte, error) {
	f.calls++
	f.text = text
	f.lang = lang
	return f.audio, f.err
}

type fakeStore struct {
	err         error
	objects     map[string]bool
	statErr     error
	bucket      string
	key         string
	contentType string
	body        []byte
}

func (f *fakeStore) Exists(_ context.Context, _ string, key string) (bool, error) {
	return f.objects[key], f.statErr
}

func (f *fakeStore) Upload(_ context.Context, bucket, key string, reader io.Reader, _ int64, contentType string) error {
	f.bucket = bucket
	f.key = key
	f.contentType = contentType
	f.body, _ = io.ReadAll(reader)
	if f.err == nil && f.objects == nil {
		f.objects = map[string]bool{}
	}
	if f.err == nil {
		f.objects[key] = true
	}
	return f.err
}

func TestWordAudioService_ExistingAudio(t *testing.T) {
	repo := mocks.NewMockVocabularyItemRepository(t)
	tts := &fakeTTS{}
	store := &fakeStore{}
	svc := services.NewWordAudioService(repo, tts, store)
	store.objects = map[string]bool{"vocab/burn.mp3": true}
	item := &models.VocabularyItem{
		ID: "11111111-1111-4111-8111-111111111111", Term: "burn",
		Details: models.VocabularyDetails{AudioUS: "vocab/burn.mp3"},
	}

	key, err := svc.Ensure(context.Background(), item)

	require.NoError(t, err)
	assert.Equal(t, "vocab/burn.mp3", key)
	assert.Zero(t, tts.calls)
	assert.Empty(t, store.key)
}

func TestWordAudioService_ReusesMinIOObjectWhenDBKeyIsStale(t *testing.T) {
	repo := mocks.NewMockVocabularyItemRepository(t)
	itemID := "11111111-1111-4111-8111-111111111111"
	want := "vocab/tts-" + itemID + ".wav"
	tts := &fakeTTS{}
	store := &fakeStore{objects: map[string]bool{want: true}}
	repo.On("SetAudioUS", mock.Anything, itemID, want).Return(nil).Once()
	svc := services.NewWordAudioService(repo, tts, store)
	item := &models.VocabularyItem{
		ID: itemID, Term: "burn",
		Details: models.VocabularyDetails{AudioUS: "vocab/missing.mp3"},
	}

	key, err := svc.Ensure(context.Background(), item)

	require.NoError(t, err)
	assert.Equal(t, want, key)
	assert.Zero(t, tts.calls)
	assert.Equal(t, want, item.Details.AudioUS)
}

func TestWordAudioService_ChecksMinIOBeforeTTS(t *testing.T) {
	repo := mocks.NewMockVocabularyItemRepository(t)
	itemID := "11111111-1111-4111-8111-111111111111"
	tts := &fakeTTS{audio: []byte("wav")}
	store := &fakeStore{}
	repo.On("SetAudioUS", mock.Anything, itemID, "vocab/tts-"+itemID+".wav").Return(nil).Once()
	svc := services.NewWordAudioService(repo, tts, store)
	item := &models.VocabularyItem{ID: itemID, Term: "burn"}

	_, err := svc.Ensure(context.Background(), item)

	require.NoError(t, err)
	assert.Equal(t, 1, tts.calls)
}

func TestWordAudioService_GeneratesAndCaches(t *testing.T) {
	repo := mocks.NewMockVocabularyItemRepository(t)
	itemID := "11111111-1111-4111-8111-111111111111"
	tts := &fakeTTS{audio: []byte("wav")}
	store := &fakeStore{}
	repo.On("SetAudioUS", mock.Anything, itemID, "vocab/tts-"+itemID+".wav").Return(nil).Once()
	svc := services.NewWordAudioService(repo, tts, store)
	item := &models.VocabularyItem{ID: itemID, Term: "burn"}

	key, err := svc.Ensure(context.Background(), item)

	require.NoError(t, err)
	assert.Equal(t, "vocab/tts-"+itemID+".wav", key)
	assert.Equal(t, "burn", tts.text)
	assert.Equal(t, "en", tts.lang)
	assert.Equal(t, "lesson-audio", store.bucket)
	assert.Equal(t, key, store.key)
	assert.Equal(t, "audio/wav", store.contentType)
	assert.Equal(t, []byte("wav"), store.body)
	assert.Equal(t, key, item.Details.AudioUS)
}

func TestWordAudioService_TTSError(t *testing.T) {
	repo := mocks.NewMockVocabularyItemRepository(t)
	tts := &fakeTTS{err: errors.New("tts down")}
	svc := services.NewWordAudioService(repo, tts, &fakeStore{})
	item := &models.VocabularyItem{ID: "11111111-1111-4111-8111-111111111111", Term: "burn"}

	_, err := svc.Ensure(context.Background(), item)

	requireAppError(t, err, http.StatusServiceUnavailable)
}

func TestWordAudioService_UploadError(t *testing.T) {
	repo := mocks.NewMockVocabularyItemRepository(t)
	tts := &fakeTTS{audio: []byte("wav")}
	store := &fakeStore{err: errors.New("minio down")}
	svc := services.NewWordAudioService(repo, tts, store)
	item := &models.VocabularyItem{ID: "11111111-1111-4111-8111-111111111111", Term: "burn"}

	_, err := svc.Ensure(context.Background(), item)

	requireAppError(t, err, http.StatusServiceUnavailable)
}

func TestWordAudioService_EmptyAudioIsRefused(t *testing.T) {
	repo := mocks.NewMockVocabularyItemRepository(t)
	tts := &fakeTTS{audio: []byte(strings.Repeat(" ", 0))}
	svc := services.NewWordAudioService(repo, tts, &fakeStore{})
	item := &models.VocabularyItem{ID: "11111111-1111-4111-8111-111111111111", Term: "burn"}

	_, err := svc.Ensure(context.Background(), item)

	requireAppError(t, err, http.StatusServiceUnavailable)
}
