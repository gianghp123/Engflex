package services

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"log/slog"
	"strings"

	"engflex-api/internal/common"
	"engflex-api/internal/database/models"
	"engflex-api/internal/database/repositories"
	"engflex-api/internal/logger"
	"engflex-api/internal/voice"
)

// WordAudioStore is the write side of the media bucket (storage.Client).
type WordAudioStore interface {
	Exists(ctx context.Context, bucket, key string) (bool, error)
	Upload(ctx context.Context, bucket, key string, reader io.Reader, size int64, contentType string) error
}

// WordAudioService lazily synthesizes a dictionary word and caches it under
// lesson-audio. Words that already carry details.audioUs (the seeded content
// vocabulary) are returned untouched.
type WordAudioService interface {
	Ensure(ctx context.Context, item *models.VocabularyItem) (string, error)
	EnsureWord(ctx context.Context, term string) (string, error)
}

type wordAudioService struct {
	repo  repositories.VocabularyItemRepository
	tts   voice.TTSClient
	store WordAudioStore
}

const wordAudioBucket = "lesson-audio"

func NewWordAudioService(repo repositories.VocabularyItemRepository, tts voice.TTSClient, store WordAudioStore) WordAudioService {
	return &wordAudioService{repo: repo, tts: tts, store: store}
}

func (s *wordAudioService) Ensure(ctx context.Context, item *models.VocabularyItem) (string, error) {
	if item == nil {
		return "", common.NotFound("vocabulary item not found")
	}
	if s.store == nil {
		err := errors.New("word audio store unavailable")
		logger.Report(ctx, "word audio unavailable", err, "term", item.Term)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	storedKey := item.Details.AudioUS
	if storedKey != "" {
		exists, err := s.store.Exists(ctx, wordAudioBucket, storedKey)
		if err != nil {
			logger.Report(ctx, "word audio stat failed", err, "term", item.Term, "key", storedKey)
			return "", common.ServiceUnavailable("word audio unavailable")
		}
		if exists {
			slog.InfoContext(ctx, "word audio already cached", "term", item.Term, "key", storedKey)
			return storedKey, nil
		}
	}

	fallbackKey := "vocab/tts-" + item.ID + ".wav"
	if fallbackKey != storedKey {
		exists, err := s.store.Exists(ctx, wordAudioBucket, fallbackKey)
		if err != nil {
			logger.Report(ctx, "word audio stat failed", err, "term", item.Term, "key", fallbackKey)
			return "", common.ServiceUnavailable("word audio unavailable")
		}
		if exists {
			if err := s.repo.SetAudioUS(ctx, item.ID, fallbackKey); err != nil {
				logger.Report(ctx, "word audio cache failed", err, "term", item.Term, "key", fallbackKey)
			}
			item.Details.AudioUS = fallbackKey
			slog.InfoContext(ctx, "word audio reused from minio", "term", item.Term, "key", fallbackKey)
			return fallbackKey, nil
		}
	}

	if s.tts == nil {
		err := errors.New("word audio tts unavailable")
		logger.Report(ctx, "word audio unavailable", err, "term", item.Term)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	audio, err := s.tts.TTS(ctx, item.Term, "en")
	if err != nil {
		logger.Report(ctx, "word audio tts failed", err, "term", item.Term)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	if len(bytes.TrimSpace(audio)) == 0 {
		err := errors.New("tts returned empty audio")
		logger.Report(ctx, "word audio tts failed", err, "term", item.Term)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	key := fallbackKey
	if err := s.store.Upload(ctx, wordAudioBucket, key, bytes.NewReader(audio), int64(len(audio)), "audio/wav"); err != nil {
		logger.Report(ctx, "word audio upload failed", err, "term", item.Term, "key", key)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	if err := s.repo.SetAudioUS(ctx, item.ID, key); err != nil {
		logger.Report(ctx, "word audio cache failed", err, "term", item.Term, "key", key)
	}
	item.Details.AudioUS = key
	slog.InfoContext(ctx, "word audio generated", "term", item.Term, "key", key)
	return key, nil
}

// EnsureWord lazily synthesizes an arbitrary term from lesson feedback (read
// aloud words are not vocabulary items) and caches the WAV under lesson-audio,
// keyed by a hash of the normalized term so repeated plays hit MinIO.
func (s *wordAudioService) EnsureWord(ctx context.Context, term string) (string, error) {
	clean := strings.TrimSpace(term)
	if clean == "" {
		return "", common.BadRequest("term is required")
	}
	if len(clean) > common.TermMaxLength {
		return "", common.BadRequest("term is too long")
	}
	if s.store == nil {
		err := errors.New("word audio store unavailable")
		logger.Report(ctx, "word audio unavailable", err, "term", clean)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	sum := sha256.Sum256([]byte(strings.ToLower(clean)))
	key := "vocab/tts-word-" + hex.EncodeToString(sum[:]) + ".wav"
	exists, err := s.store.Exists(ctx, wordAudioBucket, key)
	if err != nil {
		logger.Report(ctx, "word audio stat failed", err, "term", clean, "key", key)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	if exists {
		slog.InfoContext(ctx, "word audio already cached", "term", clean, "key", key)
		return key, nil
	}
	if s.tts == nil {
		err := errors.New("word audio tts unavailable")
		logger.Report(ctx, "word audio unavailable", err, "term", clean)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	audio, err := s.tts.TTS(ctx, clean, "en")
	if err != nil {
		logger.Report(ctx, "word audio tts failed", err, "term", clean)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	if len(bytes.TrimSpace(audio)) == 0 {
		err := errors.New("tts returned empty audio")
		logger.Report(ctx, "word audio tts failed", err, "term", clean)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	if err := s.store.Upload(ctx, wordAudioBucket, key, bytes.NewReader(audio), int64(len(audio)), "audio/wav"); err != nil {
		logger.Report(ctx, "word audio upload failed", err, "term", clean, "key", key)
		return "", common.ServiceUnavailable("word audio unavailable")
	}
	slog.InfoContext(ctx, "word audio generated", "term", clean, "key", key)
	return key, nil
}
