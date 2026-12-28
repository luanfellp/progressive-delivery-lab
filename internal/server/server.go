// Package server expõe a API do laboratório.
package server

import (
	"encoding/json"
	"log"
	"math/rand/v2"
	"net/http"
	"strconv"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// New monta as rotas. errorRate é a proporção de chamadas de negócio que respondem 500.
func New(errorRate float64, version string) http.Handler {
	registry := prometheus.NewRegistry()
	requests := prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "http_requests_total",
		Help: "Requisições HTTP nas rotas de negócio e de saúde.",
	}, []string{"method", "path", "status"})
	registry.MustRegister(requests)

	mux := http.NewServeMux()
	// O rótulo path é a rota registrada, nunca a URL recebida.
	handle := func(path string, h func() (int, any)) {
		mux.HandleFunc("GET "+path, func(w http.ResponseWriter, r *http.Request) {
			status, body := h()
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(body)
			requests.WithLabelValues(r.Method, path, strconv.Itoa(status)).Inc()
			// Só a rota registrada e o status: a URL crua e o corpo não vão para o log.
			if status >= http.StatusInternalServerError {
				log.Printf("GET %s respondeu %d", path, status)
			}
		})
	}

	handle("/api/items", func() (int, any) {
		if rand.Float64() < errorRate {
			return http.StatusInternalServerError, map[string]string{"error": "falha injetada", "version": version}
		}
		return http.StatusOK, map[string]any{"items": []string{"alfa", "beta", "gama"}, "version": version}
	})
	ok := func() (int, any) { return http.StatusOK, map[string]string{"status": "ok"} }
	handle("/healthz", ok)
	handle("/readyz", ok)
	mux.Handle("GET /metrics", promhttp.HandlerFor(registry, promhttp.HandlerOpts{}))
	return mux
}
