// Package config lê a configuração vinda do ambiente.
package config

import (
	"fmt"
	"strconv"
)

// ErrorRate converte ERROR_RATE na proporção de falhas injetadas, entre 0 e 1.
func ErrorRate(value string) (float64, error) {
	if value == "" {
		return 0, nil
	}
	rate, err := strconv.ParseFloat(value, 64)
	// A comparação negada também recusa NaN.
	if err != nil || !(rate >= 0 && rate <= 1) {
		return 0, fmt.Errorf("ERROR_RATE deve ser um número entre 0 e 1, recebido %q", value)
	}
	return rate, nil
}
