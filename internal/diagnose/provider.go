package diagnose

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/anthropics/anthropic-sdk-go/v2"
	"google.golang.org/genai"
)

// Falhas em que não há diagnóstico a publicar.
var (
	ErrNoKey       = errors.New("chave do provedor ausente")
	ErrRefused     = errors.New("o modelo recusou o pedido")
	ErrEmpty       = errors.New("o modelo não devolveu texto")
	ErrInterrupted = errors.New("o modelo interrompeu a resposta")
)

// maxOutputTokens limita a resposta dos dois provedores, incluindo o raciocínio do modelo.
const maxOutputTokens = 4000

// Provider envia o pedido a um modelo e devolve o texto da resposta.
type Provider interface {
	Name() string
	Model() string
	Diagnose(ctx context.Context, r Request) (string, error)
}

// NewProvider cria o provedor escolhido, com a chave lida por getenv. O baseURL vazio aponta para a
// produção; só os testes passam outro. Os SDKs não escolhem destino nem credencial pelo ambiente.
func NewProvider(name string, getenv func(string) string, baseURL string) (Provider, error) {
	var keyVar string
	var build func(key, baseURL string) (Provider, error)
	switch name {
	case "claude":
		keyVar, build = "ANTHROPIC_API_KEY", newClaude
	case "gemini":
		keyVar, build = "GEMINI_API_KEY", newGemini
	default:
		return nil, fmt.Errorf("DIAGNOSE_PROVIDER inválido: %q (use claude ou gemini)", name)
	}
	key := strings.TrimSpace(getenv(keyVar))
	if key == "" {
		return nil, fmt.Errorf("%w: defina %s", ErrNoKey, keyVar)
	}
	return build(key, baseURL)
}

// statusError é uma resposta HTTP de falha do modelo. Só o código numérico sai dela.
type statusError int

func (s statusError) Error() string { return fmt.Sprintf("HTTP %d", int(s)) }

// callError descreve a falha de uma chamada sem expor a chave. As mensagens dos SDKs trazem o corpo
// da resposta, que pode repetir a chave; por isso o erro original não é encadeado. Só o código HTTP,
// o cancelamento e o prazo do contexto continuam reconhecíveis.
func callError(ctx context.Context, provider, key string, err error) error {
	if cause := ctx.Err(); cause != nil {
		return fmt.Errorf("%s: %w", provider, cause)
	}
	var fromClaude *anthropic.Error
	var fromGemini genai.APIError
	status := 0
	switch {
	case errors.As(err, &fromClaude):
		status = fromClaude.StatusCode
	case errors.As(err, &fromGemini):
		status = fromGemini.Code // vem do corpo da resposta: pode faltar ou não ser um código HTTP
	}
	if status >= 100 && status <= 599 {
		return fmt.Errorf("%s: %w", provider, statusError(status))
	}
	return fmt.Errorf("%s: %s", provider, strings.ReplaceAll(err.Error(), key, "[chave]"))
}

// answer exige que a resposta tenha texto.
func answer(provider, text string) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%s: %w", provider, ErrEmpty)
	}
	return text, nil
}
