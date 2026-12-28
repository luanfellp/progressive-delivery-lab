package diagnose

import (
	"context"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"github.com/anthropics/anthropic-sdk-go/v2/option"
)

type claude struct {
	client anthropic.Client
	key    string
}

func newClaude(key, baseURL string) (Provider, error) {
	// Sem os padrões do ambiente, ANTHROPIC_BASE_URL e similares não desviam a chamada.
	opts := []option.RequestOption{option.WithoutEnvironmentDefaults(), option.WithAPIKey(key)}
	if baseURL != "" {
		opts = append(opts, option.WithBaseURL(baseURL))
	}
	return &claude{client: anthropic.NewClient(opts...), key: key}, nil
}

func (*claude) Name() string  { return "claude" }
func (*claude) Model() string { return string(anthropic.ModelClaudeHaiku5_5) }

func (c *claude) Diagnose(ctx context.Context, r Request) (string, error) {
	msg, err := c.client.Messages.New(ctx, anthropic.MessageNewParams{
		Model:        anthropic.ModelClaudeHaiku5_5,
		MaxTokens:    maxOutputTokens,
		System:       []anthropic.TextBlockParam{{Text: r.System}},
		Messages:     []anthropic.MessageParam{anthropic.NewUserMessage(anthropic.NewTextBlock(r.User))},
		OutputConfig: anthropic.OutputConfigParam{Effort: anthropic.OutputConfigEffortLow},
	})
	if err != nil {
		return "", callError(ctx, c.Name(), c.key, err)
	}
	// A recusa vem antes do texto, porque pode trazer uma resposta pela metade.
	if msg.StopReason == anthropic.StopReasonRefusal {
		return "", fmt.Errorf("%s: %w", c.Name(), ErrRefused)
	}
	var text strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			text.WriteString(block.Text)
		}
	}
	return answer(c.Name(), text.String())
}
