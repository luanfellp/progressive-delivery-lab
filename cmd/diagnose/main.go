// Command diagnose comenta no GitHub a causa provável de uma falha de CI ou de um canary.
package main

import (
	"context"
	"os"

	"github.com/luanfellp/progressive-delivery-lab/internal/diagnose"
)

func main() {
	os.Exit(diagnose.Run(context.Background(), os.Args[1:], os.Getenv, os.Stdout, os.Stderr,
		diagnose.Endpoints{GitHub: "https://api.github.com"}))
}
