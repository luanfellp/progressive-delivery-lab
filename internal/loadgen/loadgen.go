// Package loadgen gera tráfego constante para a análise do canary sempre ter dados.
package loadgen

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Run envia rps requisições por segundo até o contexto terminar.
func Run(ctx context.Context, url, host string, rps int) error {
	if rps <= 0 {
		return fmt.Errorf("RPS deve ser maior que zero, recebido %d", rps)
	}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Host = host

	// Sem conexões reaproveitadas, cada chamada passa de novo pela divisão de peso.
	client := &http.Client{Timeout: 5 * time.Second, Transport: &http.Transport{DisableKeepAlives: true}}
	ticker := time.NewTicker(time.Second / time.Duration(rps))
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			go func() {
				res, err := client.Do(req.Clone(ctx))
				if err != nil {
					return
				}
				defer res.Body.Close()
				_, _ = io.Copy(io.Discard, res.Body)
			}()
		}
	}
}
