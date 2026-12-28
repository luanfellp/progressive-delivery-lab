package diagnose

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// environment é o ambiente do job analyze com o Gemini; as chaves de extra substituem as padrão.
func environment(extra map[string]string) func(string) string {
	env := map[string]string{
		"GITHUB_TOKEN": testToken, "GITHUB_REPOSITORY": "dono/repo",
		"DIAGNOSE_PROVIDER": "gemini", "GEMINI_API_KEY": testKey,
	}
	for k, v := range extra {
		env[k] = v
	}
	return func(name string) string { return env[name] }
}

func runCLI(t *testing.T, getenv func(string) string, urls Endpoints, args ...string) (int, string) {
	t.Helper()
	var out bytes.Buffer
	code := Run(context.Background(), args, getenv, nil, &out, &out, urls)
	for _, secret := range []string{testKey, testToken, "EVIDENCIA-SECRETA", "TEXTO-DO-MODELO", "CORPO-DO-ERRO"} {
		if strings.Contains(out.String(), secret) {
			t.Errorf("a saída expõe %q: %s", secret, out.String())
		}
	}
	return code, out.String()
}

func readComment(t *testing.T, path string) Comment {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var c Comment
	if err := json.Unmarshal(raw, &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func failedCI(t *testing.T) *fakeGitHub {
	f := newFakeGitHub(t)
	f.job(1, "test", "failure", "testes", "EVIDENCIA-SECRETA")
	return f
}

var modelOK = geminiAnswer("STOP", `[{"text":"TEXTO-DO-MODELO"}]`)

// unused é o endereço do modelo nos testes que param antes dele: nada escuta ali.
const unused = "http://127.0.0.1:1"

// skipped exige saída 0, aviso e nenhum arquivo, mesmo que houvesse um de uma execução anterior.
func skipped(t *testing.T, getenv func(string) string, urls Endpoints, want string) {
	t.Helper()
	out := filepath.Join(t.TempDir(), "comment.json")
	if err := os.WriteFile(out, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	code, log := runCLI(t, getenv, urls, "analyze", "-run", "99", "-out", out)
	if code != 0 || !strings.Contains(log, want) {
		t.Errorf("saída %d, quer %q: %s", code, want, log)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Errorf("o arquivo não devia existir: %v", err)
	}
}

func TestAnalyzeWritesComment(t *testing.T) {
	f := failedCI(t)
	model, got, _ := fakeAPI(t, http.StatusOK, modelOK)
	out := filepath.Join(t.TempDir(), "comment.json")
	code, log := runCLI(t, environment(nil), Endpoints{f.url, model}, "analyze", "-run", "99", "-out", out)
	if code != 0 {
		t.Fatalf("saída %d: %s", code, log)
	}
	c := readComment(t, out)
	marker := Marker("ci", "gemini", testSHA)
	if c.SHA != testSHA || c.PR != 7 || c.Marker != marker || !strings.HasPrefix(c.Body, marker+"\n") ||
		strings.Count(c.Body, marker) != 1 || !strings.Contains(c.Body, "TEXTO-DO-MODELO") {
		t.Errorf("%+v", c)
	}
	if !strings.Contains(string(mustJSON(t, got.body)), "EVIDENCIA-SECRETA") {
		t.Error("o modelo não recebeu o log")
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestNoFailedJobSkips(t *testing.T) {
	f := newFakeGitHub(t)
	f.job(1, "test", "success", "testes", "")
	f.job(2, "publish", "skipped", "publicar", "")
	model, _, calls := fakeAPI(t, http.StatusOK, modelOK)
	skipped(t, environment(nil), Endpoints{f.url, model}, "nenhum job falhou")
	if calls.Load() != 0 {
		t.Error("o provedor foi chamado")
	}
}

func TestSastFailureSkipsModel(t *testing.T) {
	f := failedCI(t)
	f.job(2, "sast", "failure", "Reprovar", "ALERTA")
	model, _, calls := fakeAPI(t, http.StatusOK, modelOK)
	out := filepath.Join(t.TempDir(), "comment.json")
	code, log := runCLI(t, environment(map[string]string{"GEMINI_API_KEY": ""}), Endpoints{f.url, model},
		"analyze", "-run", "99", "-out", out)
	if code != 0 {
		t.Fatalf("saída %d: %s", code, log)
	}
	c := readComment(t, out)
	marker := Marker("ci", "none", testSHA)
	if c.Marker != marker || c.Body != marker+"\n"+SecurityNotice+"\n" || c.PR != 7 || c.SHA != testSHA {
		t.Errorf("%+v", c)
	}
	if calls.Load() != 0 || f.seen("GET actions/jobs/") != 0 || f.seen("GET pulls/") != 0 {
		t.Errorf("coletou demais: %v", f.requests)
	}
}

func TestAnalyzeWithoutKeyExitsZero(t *testing.T) {
	f := failedCI(t)
	skipped(t, environment(map[string]string{"GEMINI_API_KEY": ""}), Endpoints{f.url, unused}, "GEMINI_API_KEY")
}

func TestAnalyzeRefusalWritesNothing(t *testing.T) {
	cases := []struct {
		status         int
		response, want string
	}{
		{http.StatusOK, geminiAnswer("SAFETY", `[{"text":"TEXTO-DO-MODELO"}]`), "recusou"},
		{http.StatusOK, `{}`, "não devolveu texto"},
		{http.StatusOK, geminiAnswer("OTHER", `[{"text":"TEXTO-DO-MODELO"}]`), "o modelo interrompeu a resposta"},
		{http.StatusBadRequest, `{"error":{"code":400,"message":"CORPO-DO-ERRO EVIDENCIA-SECRETA"}}`, "falha na chamada do modelo (HTTP 400)\n"},
		// Sem código utilizável no corpo, não se inventa um.
		{http.StatusBadRequest, `{"error":{"message":"CORPO-DO-ERRO"}}`, "falha na chamada do modelo\n"},
		{http.StatusBadRequest, `{"error":{"code":7777777,"message":"CORPO-DO-ERRO"}}`, "falha na chamada do modelo\n"},
	}
	for _, c := range cases {
		f := failedCI(t)
		model, _, _ := fakeAPI(t, c.status, c.response)
		skipped(t, environment(nil), Endpoints{f.url, model}, c.want)
	}
}

func TestAnalyzeCanary(t *testing.T) {
	model, got, _ := fakeAPI(t, http.StatusOK, modelOK)
	out := filepath.Join(t.TempDir(), "comment.json")
	// O canary não usa a API do GitHub.
	env := environment(map[string]string{"GITHUB_TOKEN": "", "GITHUB_REPOSITORY": "", "SHA": testSHA,
		"CONTEXT": "ROLLOUT-ABORTADO", "LOGS": "LOG-DO-CANARY", "DIFF": "DIFF-DO-CANARY"})
	code, log := runCLI(t, env, Endpoints{Model: model}, "analyze", "-canary", "-out", out)
	if code != 0 {
		t.Fatalf("saída %d: %s", code, log)
	}
	c := readComment(t, out)
	if c.PR != 0 || c.SHA != testSHA || c.Marker != Marker("canary", "gemini", testSHA) {
		t.Errorf("%+v", c)
	}
	body := string(mustJSON(t, got.body))
	for _, want := range []string{"ROLLOUT-ABORTADO", "LOG-DO-CANARY", "DIFF-DO-CANARY"} {
		if !strings.Contains(body, want) {
			t.Errorf("falta %q", want)
		}
	}
}

func TestAnalyzeClaudeHTTPErrorLogsOnlyStatus(t *testing.T) {
	f := failedCI(t)
	model, _, _ := fakeAPI(t, http.StatusUnauthorized,
		`{"type":"error","error":{"type":"authentication_error","message":"CORPO-DO-ERRO"}}`)
	env := environment(map[string]string{"DIAGNOSE_PROVIDER": "claude", "ANTHROPIC_API_KEY": testKey})
	skipped(t, env, Endpoints{f.url, model}, "claude: falha na chamada do modelo (HTTP 401)\n")
}

// A falta do diff é anotada, mas o diagnóstico continua.
func TestAnalyzeWarnsWithoutDiff(t *testing.T) {
	f := failedCI(t)
	f.diffStatus = http.StatusNotAcceptable
	model, _, _ := fakeAPI(t, http.StatusOK, modelOK)
	out := filepath.Join(t.TempDir(), "comment.json")
	code, log := runCLI(t, environment(nil), Endpoints{f.url, model}, "analyze", "-run", "99", "-out", out)
	want := "::warning::diff indisponível: GitHub: GET /repos/dono/repo/pulls/7: status 406\n"
	if code != 0 || log != want {
		t.Errorf("saída %d, log %q", code, log)
	}
	readComment(t, out)
}

// Sem DIAGNOSE_PROVIDER o provedor é o Claude.
func TestAnalyzeDefaultProvider(t *testing.T) {
	f := failedCI(t)
	skipped(t, environment(map[string]string{"DIAGNOSE_PROVIDER": ""}), Endpoints{f.url, unused}, "ANTHROPIC_API_KEY")
}

func TestRunFailures(t *testing.T) {
	out := filepath.Join(t.TempDir(), "comment.json")
	ok := failedCI(t)
	broken := failedCI(t)
	broken.status = http.StatusInternalServerError
	badSHA := failedCI(t)
	badSHA.sha = "abc"
	canary := []string{"analyze", "-canary", "-out", out}
	ci := []string{"analyze", "-run", "99", "-out", out}
	cases := []struct {
		name string
		env  map[string]string
		url  string
		args []string
	}{
		{"sem subcomando", nil, ok.url, nil},
		{"subcomando desconhecido", nil, ok.url, []string{"apagar"}},
		{"flag desconhecida", nil, ok.url, []string{"analyze", "-token", "x"}},
		{"sem -out", nil, ok.url, []string{"analyze", "-run", "99"}},
		{"sem -run nem -canary", nil, ok.url, []string{"analyze", "-out", out}},
		{"-run e -canary", map[string]string{"SHA": testSHA}, ok.url, []string{"analyze", "-run", "99", "-canary", "-out", out}},
		{"argumento sobrando", nil, ok.url, append(ci[:5:5], "x")},
		{"sem token", map[string]string{"GITHUB_TOKEN": ""}, ok.url, ci},
		{"sem repositório", map[string]string{"GITHUB_REPOSITORY": ""}, ok.url, ci},
		{"API do GitHub", nil, broken.url, ci},
		{"SHA do run", nil, badSHA.url, ci},
		{"SHA vazio", nil, ok.url, canary},
		{"SHA curto", map[string]string{"SHA": "abc123"}, ok.url, canary},
		{"SHA com caminho", map[string]string{"SHA": testSHA[:37] + "/.."}, ok.url, canary},
		{"provedor desconhecido", map[string]string{"DIAGNOSE_PROVIDER": "openai"}, ok.url, ci},
		{"publish sem -in", nil, ok.url, []string{"publish"}},
		{"publish sem arquivo", nil, ok.url, []string{"publish", "-in", out}},
	}
	// Nenhum caso chega ao modelo; o endereço falso impede que uma regressão chame o de produção.
	model, _, calls := fakeAPI(t, http.StatusOK, modelOK)
	for _, c := range cases {
		code, log := runCLI(t, environment(c.env), Endpoints{c.url, model}, c.args...)
		if code == 0 || log == "" {
			t.Errorf("%s: saída %d: %q", c.name, code, log)
		}
		if _, err := os.Stat(out); !os.IsNotExist(err) {
			t.Errorf("%s: o arquivo não devia existir", c.name)
		}
	}
	if calls.Load() != 0 {
		t.Error("o provedor foi chamado")
	}
}

func TestPublish(t *testing.T) {
	marker := Marker("ci", "gemini", testSHA)
	publish := func(c Comment) (*fakeGitHub, int, string) {
		f := newFakeGitHub(t)
		in := filepath.Join(t.TempDir(), "comment.json")
		if err := os.WriteFile(in, mustJSON(t, c), 0o600); err != nil {
			t.Fatal(err)
		}
		code, log := runCLI(t, environment(nil), Endpoints{f.url, unused}, "publish", "-in", in)
		return f, code, log
	}

	f, code, log := publish(Comment{SHA: testSHA, PR: 7, Marker: marker, Body: marker + "\ntexto"})
	if code != 0 || len(f.comments) != 1 || f.comments[0].Collection != "issues/7/comments" {
		t.Errorf("saída %d: %s %+v", code, log, f.comments)
	}

	other := Marker("ci", "gemini", strings.Repeat("a", 40))
	bad := map[string]Comment{
		"SHA inválido":          {SHA: "../../x", Marker: marker, Body: marker},
		"PR negativo":           {SHA: testSHA, PR: -1, Marker: marker, Body: marker},
		"marker vazio":          {SHA: testSHA, Body: "texto"},
		"marker de outro SHA":   {SHA: testSHA, Marker: other, Body: other},
		"marker fora do padrão": {SHA: testSHA, Marker: "<!--", Body: "<!-- x"},
		"corpo sem o marker":    {SHA: testSHA, Marker: marker, Body: "texto " + marker},
	}
	for name, c := range bad {
		f, code, _ := publish(c)
		if code == 0 || len(f.requests) != 0 {
			t.Errorf("%s: saída %d, pedidos %v", name, code, f.requests)
		}
	}
}
