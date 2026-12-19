// Package llm is the Go-side OpenAI-compatible chat client for text-only
// scoring. Strategy is strict json_schema first with a tolerant
// extract-and-repair fallback: proxies may accept response_format and still
// answer in markdown (observed on the voice path).
package llm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"engflex-api/config"
	"github.com/kaptinlin/jsonrepair"
	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"
	"github.com/openai/openai-go/v3/shared"
)

// Message is one chat message. Role is "system", "user" or "assistant".
type Message struct {
	Role    string
	Content string
}

// ErrRefused means the model explicitly refused to answer. Callers map it to
// 422 and must not retry — a reminder cannot un-refuse.
var ErrRefused = errors.New("llm refused to answer")

// ClientOption configures the SDK handle (headers, transport). It is a
// function (not an interface alias) so mockery does not try to mock the SDK's
// internal RequestOption interface.
type ClientOption func(*[]option.RequestOption)

// WithHeader adds one request header (e.g. the analyze session marker).
func WithHeader(key, value string) ClientOption {
	return func(opts *[]option.RequestOption) {
		*opts = append(*opts, option.WithHeader(key, value))
	}
}

// LLMClient talks to an OpenAI-compatible chat endpoint.
type LLMClient interface {
	CompleteText(ctx context.Context, prompt string) (string, error)
	CompleteStructured(ctx context.Context, messages []Message, output any, schemaName string, schema map[string]any) error
}

type httpLLMClient struct {
	sdk     *openai.Client
	model   string
	timeout time.Duration
}

// NewHTTPLLMClient builds the client over the shared SDK handle.
func NewHTTPLLMClient(cfg config.LLMConfig, opts ...ClientOption) LLMClient {
	userAgent := cfg.UserAgent
	if userAgent == "" {
		userAgent = "engflex-voice/0.1"
	}
	base := []option.RequestOption{
		option.WithAPIKey(cfg.APIKey),
		option.WithBaseURL(cfg.BaseURL),
		option.WithHeader("User-Agent", userAgent),
	}
	for _, apply := range opts {
		apply(&base)
	}
	sdk := openai.NewClient(base...)
	return &httpLLMClient{sdk: &sdk, model: cfg.Model, timeout: cfg.Timeout}
}

func (c *httpLLMClient) CompleteText(ctx context.Context, prompt string) (string, error) {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.sdk.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model:       openai.ChatModel(c.model),
		Messages:    []openai.ChatCompletionMessageParamUnion{openai.UserMessage(prompt)},
		Temperature: openai.Float(0.2),
	})
	status := "ok"
	if err != nil {
		status = "error"
		slog.InfoContext(ctx, "llm call",
			"model", c.model, "op", "complete_text",
			"prompt_hash", promptHash(prompt), "prompt_len", len(prompt),
			"latency_ms", time.Since(start).Milliseconds(), "status", status)
		return "", err
	}
	if len(resp.Choices) == 0 {
		slog.InfoContext(ctx, "llm call", "model", c.model, "op", "complete_text",
			"prompt_hash", promptHash(prompt), "prompt_len", len(prompt),
			"latency_ms", time.Since(start).Milliseconds(), "status", "empty_choices")
		return "", fmt.Errorf("no completion choices returned")
	}
	slog.InfoContext(ctx, "llm call",
		"model", c.model, "op", "complete_text",
		"prompt_hash", promptHash(prompt), "prompt_len", len(prompt),
		"prompt_tokens", resp.Usage.PromptTokens, "completion_tokens", resp.Usage.CompletionTokens,
		"latency_ms", time.Since(start).Milliseconds(), "status", status)
	return resp.Choices[0].Message.Content, nil
}

func (c *httpLLMClient) CompleteStructured(ctx context.Context, messages []Message, output any, schemaName string, schema map[string]any) error {
	start := time.Now()
	ctx, cancel := context.WithTimeout(ctx, c.timeout)
	defer cancel()
	resp, err := c.sdk.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model:    openai.ChatModel(c.model),
		Messages: chatMessages(messages),
		ResponseFormat: openai.ChatCompletionNewParamsResponseFormatUnion{
			OfJSONSchema: &shared.ResponseFormatJSONSchemaParam{
				Type: "json_schema",
				JSONSchema: shared.ResponseFormatJSONSchemaJSONSchemaParam{
					Name:   schemaName,
					Schema: schema,
					Strict: openai.Bool(true),
				},
			},
		},
		Temperature: openai.Float(0.2),
	})
	if err != nil {
		slog.InfoContext(ctx, "llm call", append([]any{
			"model", c.model, "op", "complete_structured", "schema", schemaName,
			"prompt_hash", messagesHash(messages), "prompt_len", messagesLen(messages),
			"latency_ms", time.Since(start).Milliseconds(), "status", "error",
		}, apiErrorAttrs(err)...)...)
		return err
	}
	if len(resp.Choices) == 0 {
		slog.InfoContext(ctx, "llm call",
			"model", c.model, "op", "complete_structured", "schema", schemaName,
			"prompt_hash", messagesHash(messages), "prompt_len", messagesLen(messages),
			"latency_ms", time.Since(start).Milliseconds(), "status", "empty_choices")
		return fmt.Errorf("no completion choices returned")
	}
	if refusal := resp.Choices[0].Message.Refusal; refusal != "" {
		// Never log the refusal text: it can quote learner content.
		slog.InfoContext(ctx, "llm call",
			"model", c.model, "op", "complete_structured", "schema", schemaName,
			"prompt_hash", messagesHash(messages), "prompt_len", messagesLen(messages),
			"latency_ms", time.Since(start).Milliseconds(), "status", "refused")
		return ErrRefused
	}
	content := resp.Choices[0].Message.Content
	logArgs := []any{
		"model", c.model, "op", "complete_structured", "schema", schemaName,
		"prompt_hash", messagesHash(messages), "prompt_len", messagesLen(messages),
		"prompt_tokens", resp.Usage.PromptTokens, "completion_tokens", resp.Usage.CompletionTokens,
		"latency_ms", time.Since(start).Milliseconds(),
	}
	if err := json.Unmarshal([]byte(content), output); err == nil {
		slog.InfoContext(ctx, "llm call", append(logArgs, "status", "ok")...)
		return nil
	}
	repaired, rerr := jsonrepair.Repair(extractJSONObject(content))
	if rerr != nil {
		slog.InfoContext(ctx, "llm call", append(logArgs, "status", "unusable_json")...)
		return fmt.Errorf("llm reply held no usable JSON: %w", rerr)
	}
	if err := json.Unmarshal([]byte(repaired), output); err != nil {
		slog.InfoContext(ctx, "llm call", append(logArgs, "status", "invalid_json")...)
		return fmt.Errorf("llm reply failed validation: %w", err)
	}
	slog.InfoContext(ctx, "llm call", append(logArgs, "status", "repaired")...)
	return nil
}

// apiErrorAttrs returns safe provider diagnostics for an error log line.
// Provider messages/bodies are never logged because they can echo learner
// content (e.g. Groq's failed_generation); the status/code/type identify the
// failure class without learner text.
func apiErrorAttrs(err error) []any {
	var apiErr *openai.Error
	if !errors.As(err, &apiErr) {
		return []any{"error", err.Error()}
	}
	return []any{
		"status_code", apiErr.StatusCode,
		"error_code", apiErr.Code,
		"error_type", apiErr.Type,
	}
}

func chatMessages(messages []Message) []openai.ChatCompletionMessageParamUnion {
	out := make([]openai.ChatCompletionMessageParamUnion, 0, len(messages))
	for _, message := range messages {
		switch strings.ToLower(strings.TrimSpace(message.Role)) {
		case "system":
			out = append(out, openai.SystemMessage(message.Content))
		case "assistant":
			out = append(out, openai.AssistantMessage(message.Content))
		default:
			out = append(out, openai.UserMessage(message.Content))
		}
	}
	return out
}

func messagesLen(messages []Message) int {
	total := 0
	for _, message := range messages {
		total += len(message.Role) + len(message.Content)
	}
	return total
}

// messagesHash is the logging-only digest of a multi-message prompt.
func messagesHash(messages []Message) string {
	h := sha256.New()
	for _, message := range messages {
		_, _ = h.Write([]byte(strings.ToLower(message.Role)))
		_, _ = h.Write([]byte{0})
		_, _ = h.Write([]byte(message.Content))
		_, _ = h.Write([]byte{0})
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// promptHash is a 16-hex-char prefix of the prompt's sha256. Logs carry the
// hash and length for cost/latency correlation, never the raw prompt text.
func promptHash(p string) string {
	h := sha256.Sum256([]byte(p))
	return hex.EncodeToString(h[:])[:16]
}

// extractJSONObject returns the first balanced {...} block, else "".
func extractJSONObject(raw string) string {
	for i := 0; i < len(raw); i++ {
		if raw[i] != '{' {
			continue
		}
		depth, inStr, esc := 0, false, false
		for j := i; j < len(raw); j++ {
			ch := raw[j]
			if inStr {
				if esc {
					esc = false
				} else if ch == '\\' {
					esc = true
				} else if ch == '"' {
					inStr = false
				}
				continue
			}
			switch ch {
			case '"':
				inStr = true
			case '{':
				depth++
			case '}':
				depth--
				if depth == 0 {
					return raw[i : j+1]
				}
			}
		}
	}
	return ""
}
