package diagnose

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func geminiAnswer(finish, parts string) string {
	return fmt.Sprintf(`{"candidates":[{"finishReason":%q,"content":{"role":"model","parts":%s}}]}`, finish, parts)
}

func TestGeminiSuccess(t *testing.T) {
	url, got, _ := fakeAPI(t, http.StatusOK, geminiAnswer("STOP",
		`[{"text":"rascunho","thought":true},{"text":"causa "},{"text":"provável"}]`))

	text, err := diagnose(t, "gemini", url)
	if err != nil || text != "causa provável" {
		t.Fatalf("texto=%q erro=%v", text, err)
	}

	if got.path != "/v1/models/gemini-3.8-flash:generateContent" {
		t.Errorf("caminho %q", got.path)
	}
	if v := got.header.Get("X-Goog-Api-Key"); v != testKey {
		t.Errorf("X-Goog-Api-Key %q", v)
	}
	config, _ := got.body["generationConfig"].(map[string]any)
	if thinking, _ := config["thinkingConfig"].(map[string]any); thinking["thinkingLevel"] != "LOW" {
		t.Errorf("thinkingConfig = %v", config["thinkingConfig"])
	}
	if config["maxOutputTokens"] != float64(4000) {
		t.Errorf("generationConfig %v", config)
	}
	if s := fmt.Sprint(got.body["systemInstruction"]); !strings.Contains(s, "instruções") {
		t.Errorf("systemInstruction %s", s)
	}
	if s := fmt.Sprint(got.body["contents"]); !strings.Contains(s, "evidências") || strings.Contains(s, "instruções") {
		t.Errorf("contents %s", s)
	}
	if _, ok := got.body["tools"]; ok {
		t.Error("o modelo não recebe ferramentas")
	}
}

func TestGeminiRefusalAndEmpty(t *testing.T) {
	partial := `[{"text":"começo de resposta"}]`
	cases := []struct {
		name, response string
		want           error
	}{
		{"pedido bloqueado", `{"promptFeedback":{"blockReason":"SAFETY"}}`, ErrRefused},
		{"segurança", geminiAnswer("SAFETY", partial), ErrRefused},
		{"lista de bloqueio", geminiAnswer("BLOCKLIST", partial), ErrRefused},
		{"conteúdo proibido", geminiAnswer("PROHIBITED_CONTENT", partial), ErrRefused},
		{"dados pessoais", geminiAnswer("SPII", partial), ErrRefused},
		{"recitação", geminiAnswer("RECITATION", partial), ErrRefused},
		{"model armor", geminiAnswer("MODEL_ARMOR", partial), ErrRefused},
		{"sem candidatos", `{}`, ErrEmpty},
		{"sem partes", geminiAnswer("MAX_TOKENS", `[]`), ErrEmpty},
		{"só pensamento", geminiAnswer("STOP", `[{"text":"rascunho","thought":true}]`), ErrEmpty},
	}
	for _, c := range cases {
		url, _, _ := fakeAPI(t, http.StatusOK, c.response)
		if text, err := diagnose(t, "gemini", url); !errors.Is(err, c.want) || text != "" {
			t.Errorf("%s: texto=%q erro=%v", c.name, text, err)
		}
	}
}

// O SDK lê variáveis que mudariam o destino, o backend ou a credencial; elas são ignoradas.
func TestGeminiIgnoresEnvironment(t *testing.T) {
	t.Setenv("GOOGLE_GEMINI_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("GOOGLE_GENAI_USE_VERTEXAI", "true")
	t.Setenv("GOOGLE_GENAI_USE_ENTERPRISE", "true")
	t.Setenv("GOOGLE_GENAI_API_VERSION", "v9")
	t.Setenv("GOOGLE_API_KEY", "outra-chave")
	t.Setenv("GEMINI_API_KEY", "outra-chave")

	p, err := NewProvider("gemini", keys(testKey), "")
	if err != nil {
		t.Fatal(err)
	}
	g, ok := p.(*gemini)
	if !ok {
		t.Fatalf("tipo %T", p)
	}
	if got := g.client.ClientConfig().HTTPOptions.BaseURL; got != "https://generativelanguage.googleapis.com/" {
		t.Errorf("endereço de produção %q", got)
	}

	url, req, _ := fakeAPI(t, http.StatusOK, geminiAnswer("STOP", `[{"text":"ok"}]`))
	if _, err := diagnose(t, "gemini", url); err != nil {
		t.Fatal(err)
	}
	if req.path != "/v1/models/gemini-3.8-flash:generateContent" || req.header.Get("X-Goog-Api-Key") != testKey {
		t.Errorf("caminho %q, chave %q", req.path, req.header.Get("X-Goog-Api-Key"))
	}
}

func TestGeminiInterruptedAnswer(t *testing.T) {
	partial := `[{"text":"começo de resposta"}]`
	for _, finish := range []string{"STOP", "MAX_TOKENS", "", "FINISH_REASON_UNSPECIFIED"} {
		url, _, _ := fakeAPI(t, http.StatusOK, geminiAnswer(finish, partial))
		if text, err := diagnose(t, "gemini", url); err != nil || text != "começo de resposta" {
			t.Errorf("%q: texto=%q erro=%v", finish, text, err)
		}
	}
	for _, finish := range []string{"OTHER", "LANGUAGE", "MALFORMED_FUNCTION_CALL", "UNEXPECTED_TOOL_CALL", "MOTIVO_NOVO"} {
		url, _, _ := fakeAPI(t, http.StatusOK, geminiAnswer(finish, partial))
		text, err := diagnose(t, "gemini", url)
		if !errors.Is(err, ErrInterrupted) || text != "" || errors.Is(err, ErrRefused) || errors.Is(err, ErrEmpty) {
			t.Errorf("%s: texto=%q erro=%v", finish, text, err)
		}
	}
	for _, finish := range []string{"IMAGE_SAFETY", "IMAGE_PROHIBITED_CONTENT", "IMAGE_RECITATION"} {
		url, _, _ := fakeAPI(t, http.StatusOK, geminiAnswer(finish, partial))
		if text, err := diagnose(t, "gemini", url); !errors.Is(err, ErrRefused) || text != "" {
			t.Errorf("%s: texto=%q erro=%v", finish, text, err)
		}
	}
}
