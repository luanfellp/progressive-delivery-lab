package config

import (
	"strings"
	"testing"
)

func TestInvalidErrorRate(t *testing.T) {
	for _, v := range []string{"abc", "1.5", "-1", "NaN"} {
		if _, err := ErrorRate(v); err == nil || !strings.Contains(err.Error(), "ERROR_RATE") {
			t.Errorf("%q: %v", v, err)
		}
	}
}

func TestValidErrorRate(t *testing.T) {
	for in, want := range map[string]float64{"": 0, "0": 0, "0.5": 0.5, "1": 1} {
		got, err := ErrorRate(in)
		if err != nil || got != want {
			t.Errorf("%q: got %v, %v; want %v", in, got, err, want)
		}
	}
}
