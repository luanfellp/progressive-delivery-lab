package diagnose

import (
	"strings"
	"testing"
	"unicode/utf8"
)

func TestMarker(t *testing.T) {
	if got := Marker("canary", "gemini", "abc123"); got != "<!-- diagnose:canary:gemini:abc123 -->" {
		t.Fatal(got)
	}
}

func TestRenderNeutralizes(t *testing.T) {
	out := RenderComment("<!-- m -->", "modelo-x", "ver @luanfellp ![x](http://e/x.png) <img src=x>")
	for _, bad := range []string{"@luanfellp", "![", "<img"} {
		if strings.Contains(out, bad) {
			t.Errorf("sobrou %q em %q", bad, out)
		}
	}
	if !strings.Contains(out, "luanfellp") {
		t.Errorf("apagou o texto: %q", out)
	}
}

func TestRenderNeutralizesHiddenForms(t *testing.T) {
	marker := Marker("ci", "claude", "abc")
	out := RenderComment(marker, "@org/time", "```\n"+marker+"\n&#64;luanfellp &commat;luanfellp </details> <!x> <?y>")
	for _, bad := range []string{"&#64;", "&commat;", "</details", "<!x", "<?y", "@org"} {
		if strings.Contains(out, bad) {
			t.Errorf("sobrou %q em %q", bad, out)
		}
	}
	if n := strings.Count(out, marker); n != 1 {
		t.Errorf("marker aparece %d vezes", n)
	}
	// O aviso vem antes do texto, para que um bloco de código sem fecho não o engula.
	if strings.Index(out, "pode estar errado") > strings.Index(out, "```") {
		t.Errorf("aviso depois do texto: %q", out)
	}
}

func TestRenderKeepsOrdinaryCode(t *testing.T) {
	text := "if a < b && c > 0 { return !ok }"
	if out := RenderComment("<!-- m -->", "modelo-x", text); !strings.Contains(out, text) {
		t.Fatalf("alterou código comum: %q", out)
	}
}

func TestRenderHeader(t *testing.T) {
	marker := Marker("ci", "claude", "abc")
	out := RenderComment(marker, "claude-haiku-5-5", "causa")
	if !strings.HasPrefix(out, marker+"\n") {
		t.Errorf("não começa pelo marker: %q", out)
	}
	for _, want := range []string{"claude-haiku-5-5", "pode estar errado", "causa"} {
		if !strings.Contains(out, want) {
			t.Errorf("sem %q: %q", want, out)
		}
	}
}

func TestSecurityNoticePointsToSecurityTab(t *testing.T) {
	if !strings.Contains(SecurityNotice, "aba Security") {
		t.Fatal(SecurityNotice)
	}
}

// "<!" e "![" compartilham o "!": neutralizar um não pode deixar o outro ativo.
func TestRenderNeutralizesImageAfterAngle(t *testing.T) {
	out := RenderComment("<!-- m -->", "modelo-x", "<![x](http://e/x.png)")
	if strings.Contains(out, "![") {
		t.Fatalf("sobrou imagem: %q", out)
	}
}

func TestRenderRedactsModelText(t *testing.T) {
	out := RenderComment("<!-- m -->", "modelo-x",
		"o log tem ghp_"+strings.Repeat("z", 36)+" e password=hunter2hunter2")
	for _, secret := range []string{"zzzzzzzz", "hunter2"} {
		if strings.Contains(out, secret) {
			t.Errorf("segredo publicado: %q", out)
		}
	}
}

func TestRenderNeutralizesLinksAndReferences(t *testing.T) {
	out := RenderComment("<!-- m -->", "modelo-x", "http://mau.example e HTTPS://mau.example "+
		"www.mau.example WWW.mau.example dono/repo#12 ##7 GH-34 gh-56 [clique](//mau.example) "+
		"[r]: //mau.example ]://x")
	for _, bad := range []string{"://", "www.m", "WWW.m", "#1", "#7", "GH-3", "gh-5", "](", "]:"} {
		if strings.Contains(out, bad) {
			t.Errorf("sobrou %q em %q", bad, out)
		}
	}
}

func TestRenderFitsInGitHubComment(t *testing.T) {
	marker := Marker("ci", "claude", "abc")
	for _, text := range []string{strings.Repeat("@", 40000), strings.Repeat("é", 70000)} {
		out := RenderComment(marker, "modelo-x", text)
		if n := utf8.RuneCountInString(out); n >= 65536 || n < 60000 {
			t.Errorf("%d caracteres", n)
		}
		if !utf8.ValidString(out) || !strings.HasPrefix(out, marker+"\n") || !strings.Contains(out, "pode estar errado") {
			t.Error("o corte perdeu o cabeçalho ou quebrou o UTF-8")
		}
		if strings.Contains(out, "@@") {
			t.Error("menção ativa depois do corte")
		}
	}
}

// O Markdown remove a barra invertida antes de procurar endereços, o que recriaria o link.
func TestRenderNeutralizesEscapedLinks(t *testing.T) {
	out := RenderComment("<!-- m -->", "modelo-x", `https:\/\/mau.example www\.mau.example GH\-3`)
	for _, bad := range []string{`:\/\/`, `www\.m`, `GH\-3`} {
		if strings.Contains(out, bad) {
			t.Errorf("sobrou %q em %q", bad, out)
		}
	}
}
