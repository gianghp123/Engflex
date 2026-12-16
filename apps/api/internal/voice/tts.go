package voice

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// TTSClient synthesizes a short reference utterance for a dictionary word.
// It is separate from PronounceEngine because audio generation and scoring are
// independent container calls.
type TTSClient interface {
	TTS(ctx context.Context, text, lang string) ([]byte, error)
}

type httpTTSClient struct {
	baseURL string
	http    *http.Client
	timeout time.Duration
}

func NewHTTPTTSClient(serviceURL string, timeout time.Duration) TTSClient {
	return &httpTTSClient{
		baseURL: serviceURL,
		http:    &http.Client{},
		timeout: timeout,
	}
}

func (c *httpTTSClient) TTS(ctx context.Context, text, lang string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()

	form := url.Values{"text": {text}, "lang": {lang}}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/tts", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &TranscriptStatusError{Path: "/tts", Status: resp.StatusCode, Body: raw}
	}
	return raw, nil
}
