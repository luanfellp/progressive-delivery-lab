package server

import (
	"bytes"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
	return w
}

func TestItemsReturnsVersion(t *testing.T) {
	w := get(New(0, "abc123"), "/api/items")
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"version":"abc123"`) {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestErrorRateOneFailsOnlyBusinessRoute(t *testing.T) {
	h := New(1, "v")
	if c := get(h, "/api/items").Code; c != 500 {
		t.Fatalf("items: %d", c)
	}
	for _, p := range []string{"/healthz", "/readyz", "/metrics"} {
		if c := get(h, p).Code; c != 200 {
			t.Fatalf("%s: %d", p, c)
		}
	}
}

func TestMetricsUseRouteTemplateAndStatus(t *testing.T) {
	h := New(1, "v")
	get(h, "/api/items")
	get(h, "/nao-existe-42")
	body := get(h, "/metrics").Body.String()
	if !strings.Contains(body, `http_requests_total{method="GET",path="/api/items",status="500"} 1`) {
		t.Fatal(body)
	}
	if strings.Contains(body, "nao-existe-42") {
		t.Fatal("URL crua virou rótulo")
	}
}

func TestServerErrorIsLogged(t *testing.T) {
	var buf bytes.Buffer
	previous := log.Writer()
	log.SetOutput(&buf)
	t.Cleanup(func() { log.SetOutput(previous) })

	get(New(0, "v"), "/api/items")
	get(New(1, "v"), "/healthz")
	if buf.Len() != 0 {
		t.Fatalf("resposta sem erro não é registrada: %s", buf.String())
	}
	get(New(1, "v"), "/api/items?token=segredo")
	line := buf.String()
	if strings.Count(line, "\n") != 1 || !strings.Contains(line, "/api/items") || !strings.Contains(line, "500") {
		t.Fatalf("linha inesperada: %q", line)
	}
	for _, leak := range []string{"ERROR_RATE", "falha injetada", "segredo"} {
		if strings.Contains(line, leak) {
			t.Fatalf("o log não pode conter %q: %q", leak, line)
		}
	}
}
