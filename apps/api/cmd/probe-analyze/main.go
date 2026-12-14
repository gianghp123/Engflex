// Command probe-analyze sends one real analyze request through the same Go
// client, prompt and schema the service uses. It is the deletion gate for the
// Python /analyze route: if it fails, that route stays live.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"time"

	"engflex-api/config"
	"engflex-api/internal/database/models"
	"engflex-api/internal/llm"
	"engflex-api/internal/modules/conversations/prompts"
	"engflex-api/internal/modules/conversations/schemas"
	"engflex-api/internal/modules/conversations/services"
	"engflex-api/internal/utils"
)

func main() {
	utterance := flag.String("utterance", "yesterday i go to the market with my friend", "learner turn to analyze")
	language := flag.String("language", "", "explanation language code ('' = English)")
	flag.Parse()

	if err := utils.LoadDotEnv(); err != nil {
		log.Fatal(err)
	}
	languageName, ok := llm.ExplanationLanguage(*language)
	if !ok {
		log.Fatalf("unsupported language %q", *language)
	}

	contextTurns := []prompts.ContextTurn{
		{Role: "assistant", Text: "Hi! What did you do yesterday?"},
		{Role: "user", Text: "I stay at home."},
		{Role: "assistant", Text: "Nice. Did you go anywhere later?"},
		{Role: "user", Text: "Yes, I go to the market."},
		{Role: "assistant", Text: "Who did you go with?"},
	}
	messages := prompts.BuildFeedbackMessages(prompts.AnalyzeInput{
		Context:      contextTurns,
		Utterance:    *utterance,
		LanguageName: languageName,
	})

	client := llm.NewHTTPLLMClient(config.LoadLLMConfig(),
		llm.WithHeader("x-opencode-session", "engflex-analyze"))
	var out models.TurnFeedback
	started := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	err := client.CompleteStructured(ctx, messages, &out, schemas.TurnFeedbackSchemaName, schemas.TurnFeedbackSchema)
	latency := time.Since(started).Round(time.Millisecond)
	if errors.Is(err, llm.ErrRefused) {
		fmt.Printf("FAIL refusal latency=%s\n", latency)
		os.Exit(2)
	}
	if err != nil {
		fmt.Printf("FAIL error=%v latency=%s\n", err, latency)
		os.Exit(1)
	}

	typed, nErr := services.NormalizeTurnFeedback(out, *utterance)
	if nErr != nil {
		fmt.Printf("FAIL normalize=%v latency=%s\n", nErr, latency)
		os.Exit(1)
	}
	encoded, _ := json.Marshal(typed)
	var present map[string]json.RawMessage
	_ = json.Unmarshal(encoded, &present)
	for _, key := range []string{"corrected", "spans", "relevance", "alternatives", "tip"} {
		if _, ok := present[key]; !ok {
			fmt.Printf("FAIL missing key %s\n", key)
			os.Exit(1)
		}
	}
	fmt.Printf("PASS latency=%s corrected=%q spans=%d tip=%q\n", latency, typed.Corrected, len(typed.Spans), typed.Tip)
	fmt.Printf("payload=%s\n", encoded)
	if typed.Corrected == "" || typed.Tip == "" {
		os.Exit(1)
	}
}
