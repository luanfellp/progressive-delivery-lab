package diagnose

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const testKey = "chave-de-teste-123"

type captured struct {
	path   string
	header http.Header
	body   map[string]any
}

// fakeAPI responde sempre o mesmo e guarda o último pedido recebido.
func fakeAPI(t *testing.T, status int, response string) (string, *captured, *atomic.Int32) {
	t.Helper()
	got, calls := &captured{}, &atomic.Int32{}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		raw, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		got.path, got.header, got.body = r.URL.Path, r.Header.Clone(), nil
		if err := json.Unmarshal(raw, &got.body); err != nil {
			t.Error(err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After-Ms", "1") // as novas tentativas do SDK não esperam
		w.WriteHeader(status)
		io.WriteString(w, response)
	}))
	t.Cleanup(srv.Close)
	return srv.URL, got, calls
}

// keys simula o ambiente; os testes não leem as chaves da máquina.
func keys(value string) func(string) string {
	return func(name string) string {
		if name == "ANTHROPIC_API_KEY" || name == "GEMINI_API_KEY" {
			return value
		}
		return ""
	}
}

func diagnose(t *testing.T, name, baseURL string) (string, error) {
	t.Helper()
	p, err := NewProvider(name, keys(testKey), baseURL)
	if err != nil {
		t.Fatal(err)
	}
	return p.Diagnose(context.Background(), Request{System: "instruções", User: "evidências"})
}

var providers = []struct{ name, model, keyVar string }{
	{"claude", "claude-haiku-5-5", "ANTHROPIC_API_KEY"},
	{"gemini", "gemini-3.8-flash", "GEMINI_API_KEY"},
}

func TestProviderNameAndModel(t *testing.T) {
	for _, c := range providers {
		p, err := NewProvider(c.name, keys(testKey), "")
		if err != nil {
			t.Fatal(err)
		}
		if p.Name() != c.name || p.Model() != c.model {
			t.Errorf("%s: Name=%q Model=%q", c.name, p.Name(), p.Model())
		}
	}
}

func TestNewProviderWithoutKey(t *testing.T) {
	for _, c := range providers {
		for _, value := range []string{"", " \n"} {
			_, err := NewProvider(c.name, keys(value), "")
			if !errors.Is(err, ErrNoKey) || !strings.Contains(err.Error(), c.keyVar) {
				t.Errorf("%s com chave %q: %v", c.name, value, err)
			}
		}
	}
}

func TestNewProviderUnknownName(t *testing.T) {
	for _, name := range []string{"", "openai"} {
		_, err := NewProvider(name, keys(""), "")
		if err == nil || !strings.Contains(err.Error(), "DIAGNOSE_PROVIDER") || errors.Is(err, ErrNoKey) {
			t.Errorf("%q: %v", name, err)
		}
	}
}

// Um servidor pode repetir a chave no corpo do erro.
func TestProviderHTTPErrorHidesKey(t *testing.T) {
	body := `{"type":"error","error":{"type":"api_error","code":500,"status":"INTERNAL","message":"falha com ` + testKey + `"}}`
	for _, c := range providers {
		t.Run(c.name, func(t *testing.T) {
			url, _, calls := fakeAPI(t, http.StatusInternalServerError, body)
			text, err := diagnose(t, c.name, url)
			if err == nil || text != "" || calls.Load() == 0 {
				t.Fatalf("texto=%q erro=%v chamadas=%d", text, err, calls.Load())
			}
			for e := err; e != nil; e = errors.Unwrap(e) {
				if strings.Contains(e.Error(), testKey) {
					t.Errorf("a chave vazou: %v", e)
				}
			}
			if !strings.Contains(err.Error(), "500") || !strings.Contains(err.Error(), c.name) {
				t.Errorf("erro sem o provedor ou o status: %v", err)
			}
		})
	}
}

func TestProviderCanceledContext(t *testing.T) {
	for _, c := range providers {
		url, _, _ := fakeAPI(t, http.StatusOK, `{}`)
		p, err := NewProvider(c.name, keys(testKey), url)
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		if _, err := p.Diagnose(ctx, Request{User: "x"}); !errors.Is(err, context.Canceled) {
			t.Errorf("%s: %v", c.name, err)
		}
	}
}
