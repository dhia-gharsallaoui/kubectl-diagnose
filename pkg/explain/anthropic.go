package explain

import (
	"context"
	"fmt"

	"github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"

	"github.com/dhia-gharsallaoui/kube-diagnose/pkg/diagnosis"
)

// AnthropicExplainer sends the diagnosis to Claude API for explanation
// using the official Anthropic Go SDK.
type AnthropicExplainer struct {
	client anthropic.Client
	model  anthropic.Model
}

// NewAnthropicExplainer creates an AnthropicExplainer using the official SDK.
// If model is empty, defaults to Claude Sonnet 4.5.
func NewAnthropicExplainer(apiKey, model string) *AnthropicExplainer {
	client := anthropic.NewClient(
		option.WithAPIKey(apiKey),
	)

	m := anthropic.Model(model)
	if model == "" {
		m = anthropic.ModelClaudeOpus4_6
	}

	return &AnthropicExplainer{
		client: client,
		model:  m,
	}
}

func (e *AnthropicExplainer) Explain(ctx context.Context, result *diagnosis.DiagnosisResult) (string, error) {
	userMessage := buildPrompt(result)

	message, err := e.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:     e.model,
		MaxTokens: 1024,
		System: []anthropic.TextBlockParam{
			{Text: systemPrompt},
		},
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(userMessage)),
		},
	})
	if err != nil {
		return "", fmt.Errorf("anthropic API error: %w", err)
	}

	if len(message.Content) == 0 {
		return "", fmt.Errorf("empty response from Anthropic API")
	}

	for _, block := range message.Content {
		switch b := block.AsAny().(type) {
		case anthropic.TextBlock:
			return b.Text, nil
		}
	}

	return "", fmt.Errorf("no text content in Anthropic API response")
}
