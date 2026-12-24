// Package diagnose prepara as evidências de uma falha para a análise por um modelo.
package diagnose

import (
	"net/netip"
	"regexp"
)

const removed = "[removido]"

// Os prefixos de token não exigem borda de palavra: em log escapado eles vêm colados a um "\n".
var secrets = []*regexp.Regexp{
	// A chave privada vem primeiro; sem a linha de fim, apaga até o final do texto.
	regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY[A-Z ]*-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY[A-Z ]*-----|\z)`),
	regexp.MustCompile(`gh[pousr]_[A-Za-z0-9._-]{16,}`),
	regexp.MustCompile(`github_pat_[A-Za-z0-9_]{20,}`),
	regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{16,}`),
	regexp.MustCompile(`AIza[A-Za-z0-9_-]{35,}`),
	regexp.MustCompile(`AKIA[A-Z0-9]{16,}`),
	regexp.MustCompile(`(?i)bearer\s+[^\s"']+`),
	regexp.MustCompile(`(?i)authorization[\\"'\s:=\[]+(?:basic|token)\s+[^\s"']+`),
	// O domínio de topo só tem letras, para não apagar versões como modulo@v1.2.3.
	regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`),
}

var (
	ipv4     = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
	homePath = regexp.MustCompile(`/home/[^\s"':]*`)
)

// Redact troca segredos por [removido]. Com local, remove também IPs privados e caminhos em /home.
// Deve ser aplicada antes de Truncate: um corte pode deixar um pedaço de token que nenhum padrão reconhece.
func Redact(s string, local bool) string {
	for _, re := range secrets {
		s = re.ReplaceAllString(s, removed)
	}
	if !local {
		return s
	}
	s = ipv4.ReplaceAllStringFunc(s, func(m string) string {
		if addr, err := netip.ParseAddr(m); err == nil && addr.IsPrivate() {
			return removed
		}
		return m
	})
	return homePath.ReplaceAllString(s, removed)
}

// Truncate limita a soma de log e diff a max runas. Preserva o fim do log e o começo do diff.
// Quando os dois passam da própria cota, o log fica com 60%.
func Truncate(logs, diff string, max int) (string, string) {
	if max < 0 {
		max = 0
	}
	l, d := []rune(logs), []rune(diff)
	if len(l)+len(d) <= max {
		return logs, diff
	}
	logMax := max * 60 / 100
	diffMax := max - logMax
	switch {
	case len(l) <= logMax:
		logMax, diffMax = len(l), max-len(l)
	case len(d) <= diffMax:
		logMax, diffMax = max-len(d), len(d)
	}
	return string(l[len(l)-logMax:]), string(d[:diffMax])
}
