package diagnose

import (
	"fmt"
	"regexp"
	"strings"
)

// SecurityNotice é o comentário fixo para a falha da análise de segurança, que não passa pelo modelo.
const SecurityNotice = "A análise de segurança (job `sast`) falhou. Os detalhes não são publicados aqui: " +
	"veja a aba Security do repositório."

// Marker identifica o comentário de um commit, tipo de falha e provedor, para ele ser atualizado.
func Marker(kind, provider, sha string) string {
	return fmt.Sprintf("<!-- diagnose:%s:%s:%s -->", kind, provider, sha)
}

// O GitHub aceita até 65.536 caracteres num comentário; a folga cobre o cabeçalho e o aviso de corte.
const maxCommentText = 65000

var (
	// Endereços e referências que o GitHub transforma em link ou em citação em outro repositório.
	// A barra invertida é opcional porque o Markdown a remove antes de procurar endereços.
	autolink  = regexp.MustCompile(`(?i)www\\?\.|GH\\?-`)
	scheme    = regexp.MustCompile(`:(\\?/\\?/)`)
	reference = regexp.MustCompile(`#([0-9])`)
	// Início de menção, tag ou comentário HTML e entidade (que poderia recriar um "@").
	active = regexp.MustCompile(`@|<[A-Za-z/!?]|&[#A-Za-z]`)
)

// Passadas separadas: os padrões compartilham caracteres, como em "<![" e "]://".
var breakPairs = []*strings.Replacer{
	strings.NewReplacer("![", "!\u200b["),
	strings.NewReplacer("](", "]\u200b("),
	strings.NewReplacer("]:", "]\u200b:"),
}

// neutralize põe espaços de largura zero no que o GitHub interpretaria. O texto continua legível,
// inclusive dentro de blocos de código.
func neutralize(s string) string {
	for _, pair := range breakPairs {
		s = pair.Replace(s)
	}
	s = scheme.ReplaceAllString(s, ":\u200b${1}")
	s = autolink.ReplaceAllString(s, "${0}\u200b")
	s = reference.ReplaceAllString(s, "#\u200b${1}")
	return active.ReplaceAllStringFunc(s, func(m string) string { return m[:1] + "\u200b" + m[1:] })
}

// RenderComment monta o comentário. O aviso vem antes do texto do modelo, que não é confiável.
func RenderComment(marker, model, text string) string {
	// A limpeza vem primeiro, e o corte por último, porque neutralizar aumenta o texto.
	body := neutralize(Redact(text, false))
	if r := []rune(body); len(r) > maxCommentText {
		body = string(r[:maxCommentText]) + "\n\n[texto cortado]"
	}
	return fmt.Sprintf("%s\n**Diagnóstico automático** gerado pelo modelo `%s`. Ele pode estar errado: "+
		"confira os logs antes de agir.\n\n%s\n", marker, neutralize(model), body)
}
