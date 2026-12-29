package diagnose

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"
)

func claudeMessage(stop, content string) string {
	return fmt.Sprintf(`{"id":"msg_1","type":"message","role":"assistant","model":"claude-haiku-5-5",`+
		`"stop_reason":%q,"content":%s,"usage":{"input_tokens":1,"output_tokens":1}}`, stop, content)
}

func TestClaudeSuccess(t *testing.T) {
	url, got, _ := fakeAPI(t, http.StatusOK, claudeMessage("end_turn",
		`[{"type":"thinking","thinking":"rascunho","signature":"s"},{"type":"text","text":"causa "},{"type":"text","text":"provável"}]`))

	text, err := diagnose(t, "claude", url)
	if err != nil || text != "causa provável" {
		t.Fatalf("texto=%q erro=%v", text, err)
	}

	if got.path != "/v1/messages" {
		t.Errorf("caminho %q", got.path)
	}
	if v := got.header.Get("Authorization"); v != "Bearer "+testKey {
		t.Errorf("Authorization %q", v)
	}
	if got.body["model"] != "claude-haiku-5-5" || got.body["max_tokens"] != float64(4000) {
		t.Errorf("modelo ou limite: %v", got.body)
	}
	if fmt.Sprint(got.body["output_config"]) != "map[effort:low]" {
		t.Errorf("output_config %v", got.body["output_config"])
	}
	if s := fmt.Sprint(got.body["system"]); !strings.Contains(s, "instruções") {
		t.Errorf("system %s", s)
	}
	if s := fmt.Sprint(got.body["messages"]); !strings.Contains(s, "evidências") || !strings.Contains(s, "role:user") {
		t.Errorf("messages %s", s)
	}
	for _, field := range []string{"thinking", "temperature", "top_p", "top_k", "tools"} {
		if _, ok := got.body[field]; ok {
			t.Errorf("campo %q não deve ser enviado", field)
		}
	}
}

func TestClaudeRefusalAndEmpty(t *testing.T) {
	cases := []struct {
		name, response string
		want           error
	}{
		{"recusa", claudeMessage("refusal", `[{"type":"text","text":"começo de resposta"}]`), ErrRefused},
		{"sem blocos", claudeMessage("end_turn", `[]`), ErrEmpty},
		{"só espaços", claudeMessage("max_tokens", `[{"type":"text","text":" \n"}]`), ErrEmpty},
	}
	for _, c := range cases {
		url, _, _ := fakeAPI(t, http.StatusOK, c.response)
		if text, err := diagnose(t, "claude", url); !errors.Is(err, c.want) || text != "" {
			t.Errorf("%s: texto=%q erro=%v", c.name, text, err)
		}
	}
}

// O SDK lê variáveis que mudariam o destino ou a credencial; elas são ignoradas.
func TestClaudeIgnoresEnvironment(t *testing.T) {
	t.Setenv("ANTHROPIC_BASE_URL", "http://127.0.0.1:1")
	t.Setenv("ANTHROPIC_API_KEY", "outra-chave")
	t.Setenv("ANTHROPIC_AUTH_TOKEN", "outro-token")
	t.Setenv("ANTHROPIC_CUSTOM_HEADERS", "X-Intruso: 1")
	url, got, _ := fakeAPI(t, http.StatusOK, claudeMessage("end_turn", `[{"type":"text","text":"ok"}]`))

	if _, err := diagnose(t, "claude", url); err != nil {
		t.Fatal(err)
	}
	if got.header.Get("Authorization") != "Bearer "+testKey || got.header.Get("X-Api-Key") != "" || got.header.Get("X-Intruso") != "" {
		t.Errorf("cabeçalhos vindos do ambiente: %v", got.header)
	}
}
