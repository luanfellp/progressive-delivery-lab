package diagnose

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"testing/iotest"
)

func redactCLI(t *testing.T, input string, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	code := Run(t.Context(), append([]string{"redact"}, args...), func(string) string { return "" },
		strings.NewReader(input), &out, &errOut, Endpoints{})
	return code, out.String()
}

func TestRedactCommandCleansStdin(t *testing.T) {
	const in = "token ghp_abcdefghijklmnopqrstuvwx de 10.1.2.3 em /home/alguem/x\n"
	code, out := redactCLI(t, in, "-local")
	if code != 0 || out != "token [removido] de [removido] em [removido]\n" {
		t.Fatalf("%d %q", code, out)
	}
	if code, out = redactCLI(t, in); code != 0 || !strings.Contains(out, "10.1.2.3") {
		t.Fatalf("sem -local o IP fica: %d %q", code, out)
	}
}

func TestRedactCommandCutsAfterRedacting(t *testing.T) {
	key := "-----BEGIN " + "PRIVATE KEY-----\n" + strings.Repeat("MIIEvQIBADANBgkqhkiG9w0BAQEFAASCBKcwggSj\n", 20) +
		"-----END PRIVATE KEY-----\n"
	for _, args := range [][]string{{"-first", "100"}, {"-last", "100"}} {
		code, out := redactCLI(t, strings.Repeat("é", 50)+"\n"+key+strings.Repeat("ç", 50), args...)
		if code != 0 || strings.Contains(out, "MIIE") || strings.Contains(out, "BKcw") {
			t.Fatalf("%v: a chave vazou: %d %q", args, code, out)
		}
	}
	if _, out := redactCLI(t, "áéíóú", "-first", "2"); out != "áé" {
		t.Fatalf("começo: %q", out)
	}
	if _, out := redactCLI(t, "áéíóú", "-last", "2"); out != "óú" {
		t.Fatalf("fim: %q", out)
	}
}

func TestRedactCommandRejectsBadArguments(t *testing.T) {
	for _, args := range [][]string{{"-first", "-1"}, {"-last", "-1"}, {"-first", "1", "-last", "1"}, {"solto"}} {
		if code, out := redactCLI(t, "abc", args...); code != 2 || out != "" {
			t.Fatalf("%v: %d %q", args, code, out)
		}
	}
}

func TestRedactCommandWritesNothingWhenReadFails(t *testing.T) {
	var out, errOut bytes.Buffer
	code := Run(t.Context(), []string{"redact", "-local"}, nil,
		iotest.ErrReader(errors.New("falhou")), &out, &errOut, Endpoints{})
	if code != 1 || out.Len() != 0 {
		t.Fatalf("%d %q", code, out.String())
	}
}
