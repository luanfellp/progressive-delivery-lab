package loadgen

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func TestRunSendsHostHeader(t *testing.T) {
	var hits atomic.Int64
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "api.lab" {
			hits.Add(1)
		}
	}))
	defer srv.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	if err := Run(ctx, srv.URL, "api.lab", 50); err != nil {
		t.Fatal(err)
	}
	if hits.Load() == 0 {
		t.Fatal("nenhuma requisição com o Host esperado")
	}
}

func TestRunRejectsNonPositiveRate(t *testing.T) {
	if err := Run(context.Background(), "http://127.0.0.1:1", "api.lab", 0); err == nil {
		t.Fatal("rps 0 deveria ser recusado")
	}
}
