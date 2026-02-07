package explain

import (
	"context"
	"fmt"

	"github.com/openai/openai-go/v3"
	"github.com/openai/openai-go/v3/option"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
)

// OpenAIExplainer sends the diagnosis to OpenAI-compatible API for explanation
// using the official OpenAI Go SDK. Also works with local Ollama endpoints
// by setting a custom base URL via OPENAI_BASE_URL env var.
type OpenAIExplainer struct {
	client openai.Client
	model  openai.ChatModel
}

// NewOpenAIExplainer creates an OpenAIExplainer using the official SDK.
// If baseURL is provided, it overrides the default OpenAI endpoint,
// enabling compatibility with OpenRouter, Ollama, and other OpenAI-compatible APIs.
func NewOpenAIExplainer(apiKey, model, baseURL string) *OpenAIExplainer {
	opts := []option.RequestOption{
		option.WithAPIKey(apiKey),
	}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}

	client := openai.NewClient(opts...)

	m := openai.ChatModel(model)
	if model == "" {
		m = openai.ChatModelGPT5_2
	}

	return &OpenAIExplainer{
		client: client,
		model:  m,
	}
}

func (e *OpenAIExplainer) Explain(ctx context.Context, result *diagnosis.DiagnosisResult) (string, error) {
	userMessage := buildPrompt(result)

	completion, err := e.client.Chat.Completions.New(ctx, openai.ChatCompletionNewParams{
		Model: e.model,
		Messages: []openai.ChatCompletionMessageParamUnion{
			openai.SystemMessage(systemPrompt),
			openai.UserMessage(userMessage),
		},
	})
	if err != nil {
		return "", fmt.Errorf("openai API error: %w", err)
	}

	if len(completion.Choices) == 0 {
		return "", fmt.Errorf("empty response from OpenAI API")
	}

	return completion.Choices[0].Message.Content, nil
}
