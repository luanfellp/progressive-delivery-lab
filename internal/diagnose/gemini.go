package diagnose

import (
	"context"
	"fmt"

	"google.golang.org/genai"
)

const (
	geminiModel   = "gemini-3.8-flash"
	geminiBaseURL = "https://generativelanguage.googleapis.com/"
)

type gemini struct {
	client *genai.Client
	key    string
}

func newGemini(key, baseURL string) (Provider, error) {
	// Backend, endereço e versão explícitos não deixam as variáveis GOOGLE_* mudar o destino.
	if baseURL == "" {
		baseURL = geminiBaseURL
	}
	client, err := genai.NewClient(context.Background(), &genai.ClientConfig{
		APIKey:      key,
		Backend:     genai.BackendGeminiAPI,
		HTTPOptions: genai.HTTPOptions{BaseURL: baseURL, APIVersion: "v1"},
	})
	if err != nil {
		// Os erros do construtor imprimem a configuração inteira, com a chave.
		return nil, fmt.Errorf("gemini: não foi possível criar o cliente")
	}
	return &gemini{client: client, key: key}, nil
}

func (*gemini) Name() string  { return "gemini" }
func (*gemini) Model() string { return geminiModel }

func (g *gemini) Diagnose(ctx context.Context, r Request) (string, error) {
	resp, err := g.client.Models.GenerateContent(ctx, geminiModel, genai.Text(r.User), &genai.GenerateContentConfig{
		SystemInstruction: genai.NewContentFromText(r.System, genai.RoleUser),
		MaxOutputTokens:   maxOutputTokens,
	})
	if err != nil {
		return "", callError(ctx, g.Name(), g.key, err)
	}
	if reason := blocked(resp); reason != "" {
		return "", fmt.Errorf("%s: %w (%s)", g.Name(), ErrRefused, reason)
	}
	return answer(g.Name(), resp.Text())
}

// blocked devolve o motivo do bloqueio de segurança do pedido ou da resposta, se houve um.
func blocked(resp *genai.GenerateContentResponse) string {
	if f := resp.PromptFeedback; f != nil && f.BlockReason != "" {
		return string(f.BlockReason)
	}
	if len(resp.Candidates) == 0 {
		return ""
	}
	switch reason := resp.Candidates[0].FinishReason; reason {
	case genai.FinishReasonSafety, genai.FinishReasonRecitation, genai.FinishReasonBlocklist,
		genai.FinishReasonProhibitedContent, genai.FinishReasonSPII, genai.FinishReasonModelArmor:
		return string(reason)
	}
	return ""
}
