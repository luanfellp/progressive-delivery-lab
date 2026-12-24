// Comando api: serve a API ou, com o argumento "loadgen", gera carga.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/luanfellp/progressive-delivery-lab/internal/config"
	"github.com/luanfellp/progressive-delivery-lab/internal/loadgen"
	"github.com/luanfellp/progressive-delivery-lab/internal/server"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if len(os.Args) > 1 && os.Args[1] == "loadgen" {
		rps, err := strconv.Atoi(env("RPS", "10"))
		if err != nil {
			log.Fatalf("RPS inválido: %v", err)
		}
		if err := loadgen.Run(ctx, os.Getenv("TARGET_URL"), os.Getenv("HOST_HEADER"), rps); err != nil {
			log.Fatal(err)
		}
		return
	}

	rate, err := config.ErrorRate(os.Getenv("ERROR_RATE"))
	if err != nil {
		log.Fatal(err)
	}
	version := env("APP_VERSION", "dev")
	srv := &http.Server{Addr: ":8000", Handler: server.New(rate, version), ReadHeaderTimeout: 5 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdown)
	}()
	log.Printf("versão %s ouvindo em %s (ERROR_RATE=%v)", version, srv.Addr, rate)
	if err := srv.ListenAndServe(); err != http.ErrServerClosed {
		log.Fatal(err)
	}
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}
