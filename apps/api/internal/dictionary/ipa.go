// Package dictionary resolves IPA from a dictionary provider. It is
// deliberately separate from the pronunciation assessment engine: this is a
// lexical lookup, not a model's guess.
package dictionary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"engflex-api/config"
)

// ErrNoIPA means the provider answered successfully but has no IPA for the
// term (a phrase, a proper noun, or a sparse dictionary entry).
var ErrNoIPA = errors.New("no ipa")

// Client resolves the IPA transcription of a term.
type Client interface {
	IPA(ctx context.Context, term string) (string, error)
}

type freeEntry struct {
	Phonetic  string `json:"phonetic"`
	Phonetics []struct {
		Text string `json:"text"`
	} `json:"phonetics"`
}

type freeClient struct {
	baseURL string
	http    *http.Client
	limiter *rate.Limiter
}

// NewFreeClient builds the keyless Free Dictionary API client. Every server
// process shares one limiter because the upstream sees a single IP.
func NewFreeClient(cfg config.DictionaryConfig) Client {
	limit := rate.Inf
	if cfg.RatePerMinute > 0 {
		limit = rate.Every(time.Minute / time.Duration(cfg.RatePerMinute))
	}
	return &freeClient{
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		http:    &http.Client{Timeout: cfg.Timeout},
		limiter: rate.NewLimiter(limit, 1),
	}
}

func (c *freeClient) IPA(ctx context.Context, term string) (string, error) {
	term = strings.TrimSpace(term)
	if term == "" {
		return "", ErrNoIPA
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/"+url.PathEscape(term), nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", ErrNoIPA
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return "", fmt.Errorf("dictionary status %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var entries []freeEntry
	if err := json.NewDecoder(resp.Body).Decode(&entries); err != nil {
		return "", err
	}
	for _, e := range entries {
		if ipa := NormalizeIPA(e.Phonetic); ipa != "" {
			return ipa, nil
		}
		for _, p := range e.Phonetics {
			if ipa := NormalizeIPA(p.Text); ipa != "" {
				return ipa, nil
			}
		}
	}
	return "", ErrNoIPA
}

// NormalizeIPA strips the dictionary's wrapping slashes/brackets and
// collapses whitespace. Stored form has no slashes; the UI adds them.
func NormalizeIPA(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "/[]")
	s = strings.Join(strings.Fields(s), " ")
	return s
}
