package diagnose

import (
	"fmt"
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

func TestRedactLeaks(t *testing.T) {
	const s = "S3cr3tValue99"
	jwt := "eyJ" + s + ".eyJ" + s + "." + s
	cases := map[string]string{
		"ApiKey":                     "Authorization: ApiKey " + s,
		"sem esquema":                "Authorization: " + s,
		"Digest":                     `Authorization: Digest username="u", nonce="n", response="` + s + `"`,
		"AWS4":                       "Authorization: AWS4-HMAC-SHA256 Credential=x/y, SignedHeaders=host, Signature=" + s,
		"esquema novo em JSON":       `{"Authorization":"Custom ` + s + `"}`,
		"Digest em JSON":             `{"authorization":"Digest response=\"` + s + `\""}`,
		"esquema em JSON escapado":   `{\"Authorization\":\"ApiKey2 ` + s + `\"}`,
		"password=":                  "password=" + s,
		"senha curta":                "password=S3cr3t",
		"senha com símbolos":         "PASSWORD=a,b;" + s,
		"senha com espaços":          `password: "um dois ` + s + `"`,
		"api_key em JSON":            `"api_key": "` + s + `"`,
		"token no diff":              "+  token: " + s,
		"DB_PASSWORD":                "+DB_PASSWORD: " + s,
		"AWS_SECRET_ACCESS_KEY":      "AWS_SECRET_ACCESS_KEY=" + s,
		"JSON escapado":              `{\"password\":\"` + s + `\"}`,
		"client-key-data":            "client-key-data: LS0tLS1CRUdJTi" + s,
		"tls.key":                    "tls.key: LS0tLS1CRUdJTi" + s,
		"base64 quebrado":            "key: LS0tLS1CRUdJTiBQUklWQVRF\n    " + s + s,
		"JWT solto":                  "got " + jwt + " from api",
		"URL postgres":               "postgres://app:" + s + "@localhost/db",
		"URL sem usuário":            "redis://:" + s + "@redis:6379",
		"URL com # e !":              "postgres://app:ab#!" + s + "@db:5432",
		"AWS temporária":             "ASIA" + strings.ToUpper(s) + "ABCDEF",
		"token Google":               "ya29." + s + s,
		"sk-proj":                    "sk-proj-" + s + s,
		"Bearer solto":               "sent Bearer " + s,
		"literal Go":                 `password := "` + s + `"`,
		"literal Go authorization":   `authorization := "` + s + `"`,
		"Token com parâmetro":        `Authorization: Token token="` + s + `"`,
		"ApiKey com parâmetro":       `Authorization: ApiKey key="` + s + `"`,
		"aspas sem fechar":           `password="` + s,
		"token sem fechar aspas":     `token: "` + s,
		"aspas simples sem fechar":   "PGPASSWORD='" + s,
		"aspas no meio":              `password=abc"` + s,
		"SECRET_KEY":                 "SECRET_KEY=" + s,
		"private_key":                `"private_key": "` + s + `"`,
		"env do Kubernetes":          "- name: DB_PASSWORD\n  value: " + s,
		"env com aspas":              "- name: API_TOKEN\n  value: \"" + s + "\"",
		"env no diff":                "+        - name: CLIENT_SECRET\n+          value: " + s,
		"env removido no diff":       "-        - name: SIGNING_KEY\n-          value: " + s,
		"env com valor trocado":      "         - name: DB_PASSWORD\n-          value: " + s + "a\n+          value: " + s + "b",
		"Bearer com |":               "sent Bearer 1|" + s,
		"Bearer com : e %":           "sent Bearer ab:%2F" + s,
		"aspa dentro das aspas":      `password="abc"` + s,
		"env com aspa YAML escapada": "- name: DB_PASSWORD\n  value: 'ab''" + s + "'",
		"env com comentário no diff": "  - name: DB_PASSWORD\n-   value: \"" + s + "a\" # antigo\n+   value: \"" + s + "b\"",
		"senha com cifrão":           "password=$3cr3tValue99",
		"senha com parêntese":        `password="S3cr3t(abc99"`,
		"senha começando por none":   "password=none-S3cr3t99",
		"escapado com espaços":       `{\"password\":\"um dois ` + s + `\"}`,
	}
	for name, in := range cases {
		out := Redact(in, false)
		if strings.Contains(strings.ToLower(out), "s3cr3t") || !strings.Contains(out, "[removido]") {
			t.Errorf("%s: %q", name, out)
		}
	}
}

func TestRedactKeepsValuesNames(t *testing.T) {
	for in, want := range map[string]string{
		"+DB_PASSWORD: S3cr3tValue99":                                     "+DB_PASSWORD: [removido]",
		`{"api_key": "S3cr3tValue99", "n": 1}`:                            `{"api_key": "[removido]", "n": 1}`,
		`{"Authorization":"Custom abc123", "n": 1}`:                       `{"Authorization":"[removido]", "n": 1}`,
		"postgres://app:S3cr3t@localhost/db":                              "postgres://[removido]@localhost/db",
		"Authorization: ApiKey abc123\nHTTP 401 aqui":                     "Authorization: [removido]\nHTTP 401 aqui",
		"- name: DB_PASSWORD\n  value: S3cr3t\n- name: HOST\n  value: db": "- name: DB_PASSWORD\n  value: [removido]\n- name: HOST\n  value: db",
		`{"msg":"password=S3cr3tValue99","n":1}`:                          `{"msg":"password=[removido]","n":1}`,
		`{\"msg\":\"password=S3cr3tValue99\"}`:                            `{\"msg\":\"password=[removido]\"}`,
		"Authorization: Bearer abc123 depois":                             "Authorization: [removido] depois",
		`{\"password\":\"um dois tres\"}`:                                 `{\"password\":\"[removido]\"}`,
	} {
		if out := Redact(in, false); out != want {
			t.Errorf("%q: %q", in, out)
		}
	}
}

func TestRedactKeepsDiagnosticText(t *testing.T) {
	for _, in := range []string{
		`token := os.Getenv("X")`,
		`token = os.Getenv("X")`,
		"password: ${{ secrets.X }}",
		"automountServiceAccountToken: false",
		"secretName: foo",
		"unexpected token: }",
		"http://host:8080/a@v1",
		"missing bearer token in request",
		`{"automountServiceAccountToken":false,"name":"x"}`,
		`{\"automountServiceAccountToken\":false,\"name\":\"x\"}`,
		`[{"token":null},{"name":"x"}]`,
		`log.Println("invalid token:", err.Error())`,
		`"missing token: " + err.Error()`,
		"- name: DB_PASSWORD\n  valueFrom:\n    secretKeyRef: {}",
		"- name: API_TOKEN\n  value: $(OTHER_TOKEN)",
		"- name: HOST\n  value: db.internal",
		"authorization token expired for user",
		"password: ${DB_PASSWORD}",
		"password=$DB_PASSWORD",
		"token: $(cat /run/token)",
		"token: null,",
		"invalid bearer\nauthentication1234",
		"bearer authentication.",
		`authorization := r.Header.Get("Authorization")`,
	} {
		if out := Redact(in, false); out != in {
			t.Errorf("%q: %q", in, out)
		}
	}
}

func TestRedactEnvPairOnOneLineOrJSON(t *testing.T) {
	const s = "S3cr3tValue99"
	for _, format := range []string{
		"- { name: DB_PASSWORD, value: %s }",
		"+            - { name: DB_PASSWORD, value: %s }",
		"-            - {name: API_TOKEN, value: \"%s\"}",
		"env: [{name: DB_PASSWORD, value: %s}]",
		"env: [{name: DB_PASSWORD, value: '%s'}, {name: HOST, value: db}]",
		`{"name":"DB_PASSWORD","value":"%s"}`,
		`+ {"name": "DB_PASSWORD", "value": "%s"},`,
		`{\"name\":\"DB_PASSWORD\",\"value\":\"%s\"}`,
		"  \"name\": \"DB_PASSWORD\",\n  \"value\": \"%s\"\n}",
		"  \"name\": \"DB_PASSWORD\",\n  \"value\": \"%s\",\n  \"x\": 1",
	} {
		in, want := fmt.Sprintf(format, s), fmt.Sprintf(format, "[removido]")
		if out := Redact(in, false); out != want {
			t.Errorf("%q: %q", in, out)
		}
	}
}

func TestRedactEnvPairKeepsReferences(t *testing.T) {
	for _, in := range []string{
		"- name: USE_TOKEN\n  value: \"true\"",
		"- name: USE_TOKEN\n  value: true\t",
		`{"name":"USE_TOKEN","value":"true"}`,
		"- { name: API_TOKEN, value: ${API_TOKEN} }",
		"- { name: API_TOKEN, value: ${{ secrets.X }} }",
		"- { name: API_TOKEN, valueFrom: { secretKeyRef: { name: a, key: b } } }",
		"- { name: HOST, value: db.internal }",
	} {
		if out := Redact(in, false); out != in {
			t.Errorf("%q: %q", in, out)
		}
	}
}

func TestRedactValuesOnFollowingLines(t *testing.T) {
	for _, in := range []string{
		"  password: |\n    segredo-um-123\n    segredo-dois-456\n  image: nginx\n",
		"+  token: >-\n+    segredo-um-123\n+\n+    segredo-dois-456\n+  image: nginx\n",
		"{\"token\":\n  \"segredo-um-123\",\n \"image\": \"nginx\"}\n",
	} {
		got := Redact(in, false)
		if strings.Contains(got, "segredo-") {
			t.Errorf("vazou: %q", got)
		}
		if !strings.Contains(got, "nginx") {
			t.Errorf("apagou o que vem depois: %q", got)
		}
	}
}

func TestRedactUnclosedKeyStopsAtNextFile(t *testing.T) {
	in := "+-----BEGIN PRIVATE " + "KEY-----\n+abc\ndiff --git a/x.go b/x.go\n+codigo"

	got := Redact(in, false)

	if strings.Contains(got, "abc") || !strings.Contains(got, "diff --git a/x.go b/x.go\n+codigo") {
		t.Fatalf("got %q", got)
	}
}

func TestRedactBlockInEnvValue(t *testing.T) {
	for _, in := range []string{
		"  - name: DB_PASSWORD\n    value: |\n      segredo-um-123\n      segredo-dois-456\n  image: nginx\n",
		"+- name: API_TOKEN\n+  value: >-\n+    segredo-um-123\n+  image: nginx\n",
	} {
		got := Redact(in, false)
		if strings.Contains(got, "segredo-") {
			t.Errorf("vazou: %q", got)
		}
		if !strings.Contains(got, "nginx") {
			t.Errorf("apagou o que vem depois: %q", got)
		}
	}
}

func TestRedactBlockInDiffAndWithIndicators(t *testing.T) {
	for _, in := range []string{
		"   - name: DB_PASSWORD\n-    value: |\n-      segredo-um\n+    value: |\n+      segredo-dois\n   image: nginx\n",
		"   - name: DB_PASSWORD\n-    value: x\n+    value: |\n+      segredo-um\n   image: nginx\n",
		"- name: API_TOKEN\n  # comentário\n  value: |\n    segredo-um\nimage: nginx\n",
		"   token: |\n-    segredo-um\n\\ No newline at end of file\n+    segredo-dois\n   image: nginx\n",
		"password: | # c\n    segredo-um\nimage: nginx\n",
		"password: !!str |\n    segredo-um\nimage: nginx\n",
		"password: &a >-\n    segredo-um\nimage: nginx\n",
	} {
		got := Redact(in, false)
		if strings.Contains(got, "segredo-") {
			t.Errorf("vazou: %q", got)
		}
		if !strings.Contains(got, "nginx") {
			t.Errorf("apagou o que vem depois: %q", got)
		}
	}
	// Outra variável encerra o efeito do nome sensível.
	in := "- name: API_TOKEN\n  value: x\n- name: SCRIPT\n  value: |\n    echo util\n"
	if got := Redact(in, false); !strings.Contains(got, "echo util") {
		t.Errorf("apagou bloco de variável comum: %q", got)
	}
}
