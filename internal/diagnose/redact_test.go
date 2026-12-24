package diagnose

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestRedactSecrets(t *testing.T) {
	cases := []string{
		"ghp_" + strings.Repeat("a", 36), "github_pat_" + strings.Repeat("b", 40), "ghs_" + strings.Repeat("c", 36),
		"sk-ant-api03-" + strings.Repeat("d", 40), "AIza" + strings.Repeat("e", 35), "AKIA" + strings.Repeat("F", 16),
		"Authorization: Bearer abc.def.ghi", `{"token":"ghp_` + strings.Repeat("g", 36) + `"}`,
		"-----BEGIN PRIVATE KEY-----\nMIIabc\nxyz\n-----END PRIVATE KEY-----", "pessoa@exemplo.com",
	}
	for _, c := range cases {
		out := Redact("antes "+c+" depois", false)
		for _, secret := range []string{"aaaaaaaa", "bbbbbbbb", "cccccccc", "dddddddd", "eeeeeeee", "FFFFFFFF", "abc.def", "gggggggg", "MIIabc", "xyz\n-----", "pessoa@"} {
			if strings.Contains(out, secret) {
				t.Errorf("vazou %q em %q", secret, out)
			}
		}
		if !strings.HasPrefix(out, "antes ") || !strings.HasSuffix(out, " depois") {
			t.Errorf("apagou demais: %q", out)
		}
	}
}

func TestRedactHardCases(t *testing.T) {
	z := strings.Repeat("z", 50)
	cases := map[string]string{
		"token depois de \\n escapado":   `log\nghp_` + z,
		"token maior que o usual":        "AIza" + z,
		"token no formato JWT":           "ghs_abc." + z + "-x_y",
		"bearer em JSON":                 `{"Authorization":"Bearer ` + z + `"}`,
		"basic em minúsculas":            "authorization: basic " + z,
		"basic em JSON escapado":         `{\"Authorization\":\"Basic ` + z + `\"}`,
		"basic em dump de cabeçalhos":    "map[Authorization:[Basic " + z + "]]",
		"chave RSA":                      "-----BEGIN RSA PRIVATE KEY-----\n" + z + "\n-----END RSA PRIVATE KEY-----",
		"chave sem o fim":                "-----BEGIN EC PRIVATE KEY-----\n" + z,
		"chave em JSON, em uma só linha": `{"k":"-----BEGIN PRIVATE KEY-----\n` + z + `\n-----END PRIVATE KEY-----\n"}`,
	}
	for name, in := range cases {
		if out := Redact(in, false); strings.Contains(out, "zzzz") || !strings.Contains(out, "[removido]") {
			t.Errorf("%s: %q", name, out)
		}
	}
}

func TestRedactKeepsHarmlessText(t *testing.T) {
	in := "uses: actions/checkout@v4 e golang.org/x/sys@v0.48.0; task-runner disk-usage"
	if out := Redact(in, false); out != in {
		t.Fatal(out)
	}
}

func TestRedactLocalOnlyAddresses(t *testing.T) {
	in := "node 192.168.200.5 e 10.42.0.3 em /home/infra/x"
	if out := Redact(in, true); strings.Contains(out, "192.168") || strings.Contains(out, "10.42") || strings.Contains(out, "/home/infra") {
		t.Fatal(out)
	}
	if out := Redact(in, false); out != in {
		t.Fatal(out)
	}
}

func TestRedactLocalRanges(t *testing.T) {
	if out := Redact("172.20.1.9:8080", true); out != "[removido]:8080" {
		t.Error(out)
	}
	public := "172.32.0.1 110.42.0.3 8.8.8.8"
	if out := Redact(public, true); out != public {
		t.Error(out)
	}
}

func TestTruncateKeepsEndOfLogAndStartOfDiff(t *testing.T) {
	logs, diff := Truncate(strings.Repeat("é", 100)+"FIM", "INICIO"+strings.Repeat("ç", 100), 50)
	if n := utf8.RuneCountInString(logs + diff); n > 50 {
		t.Fatal(n)
	}
	if !utf8.ValidString(logs+diff) || !strings.HasSuffix(logs, "FIM") || !strings.HasPrefix(diff, "INICIO") {
		t.Fatalf("%q | %q", logs, diff)
	}
}

func TestTruncateSplit(t *testing.T) {
	for _, c := range []struct{ logs, diff, max, wantLogs, wantDiff int }{
		{100, 100, 50, 30, 20},
		{10, 100, 50, 10, 40},
		{100, 5, 50, 45, 5},
		{10, 10, 50, 10, 10},
		{10, 10, 0, 0, 0},
		{10, 10, -1, 0, 0},
	} {
		logs, diff := Truncate(strings.Repeat("é", c.logs), strings.Repeat("ç", c.diff), c.max)
		if l, d := utf8.RuneCountInString(logs), utf8.RuneCountInString(diff); l != c.wantLogs || d != c.wantDiff {
			t.Errorf("%+v: %d, %d", c, l, d)
		}
	}
}
