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

// Início de menção, tag ou comentário HTML e entidade (que poderia recriar um "@").
var active = regexp.MustCompile(`@|<[A-Za-z/!?]|&[#A-Za-z]`)

// neutralize põe um espaço de largura zero depois do primeiro caractere. O texto continua legível,
// inclusive dentro de blocos de código.
func neutralize(s string) string {
	// Imagem em passada própria: em "<![", o "!" também pertence a "<!".
	s = strings.ReplaceAll(s, "![", "!\u200b[")
	return active.ReplaceAllStringFunc(s, func(m string) string { return m[:1] + "\u200b" + m[1:] })
}

// RenderComment monta o comentário. O aviso vem antes do texto do modelo, que não é confiável.
func RenderComment(marker, model, text string) string {
	return fmt.Sprintf("%s\n**Diagnóstico automático** gerado pelo modelo `%s`. Ele pode estar errado: "+
		"confira os logs antes de agir.\n\n%s\n", marker, neutralize(model), neutralize(text))
}
