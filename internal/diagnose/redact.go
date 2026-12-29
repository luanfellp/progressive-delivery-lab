// Package diagnose prepara as evidências de uma falha para a análise por um modelo.
package diagnose

import (
	"net/netip"
	"regexp"
	"strings"
	"unicode"
)

const removed = "[removido]"

type rule struct {
	re   *regexp.Regexp
	repl string
}

func (r rule) apply(s string) string { return r.re.ReplaceAllString(s, r.repl) }

// A ordem importa: blocos e URLs antes dos padrões que só reconheceriam um pedaço deles.
var rules = []func(string) string{
	// Sem a linha de fim, a chave privada é apagada até o próximo arquivo do diff ou o final do texto.
	rule{regexp.MustCompile(`(?s)-----BEGIN [A-Z0-9 ]*PRIVATE KEY[A-Z ]*-----.*?(?:-----END [A-Z0-9 ]*PRIVATE KEY[A-Z ]*-----|(\ndiff --git )|\z)`), removed + "${1}"}.apply,
	// Bloco PEM em base64 ("-----BEGIN"), inclusive quebrado em várias linhas.
	rule{regexp.MustCompile(`LS0tLS1CRUdJTi[A-Za-z0-9+/=]+(?:\r?\n[ \t+-]*[A-Za-z0-9+/=]{20,})*`), removed}.apply,
	// Usuário e senha em URL.
	rule{regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^/\s"']*:[^/\s"']+@`), "${1}" + removed + "@"}.apply,
	// Esquemas de um só token: preserva o que vem depois na linha. Os demais caem em redactHeader.
	rule{regexp.MustCompile(`(?i)(authorization[\\"']*[ \t]*[:=][ \t\\"'\[]*)(?:bearer|basic)[ \t]+[^\s"']+`), "${1}" + removed}.apply,
	redactHeader,
	redactBearer,
	// Os prefixos de token não exigem borda de palavra: em log escapado eles vêm colados a um "\n".
	rule{regexp.MustCompile(`gh[pousr]_[A-Za-z0-9._-]{16,}|github_pat_[A-Za-z0-9_]{20,}|sk-(?:ant|proj)-[A-Za-z0-9_-]{16,}`), removed}.apply,
	rule{regexp.MustCompile(`AIza[A-Za-z0-9_-]{35,}|ya29\.[A-Za-z0-9_-]{16,}|A[KS]IA[A-Z0-9]{16,}`), removed}.apply,
	rule{regexp.MustCompile(`eyJ[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}\.[A-Za-z0-9_-]{8,}`), removed}.apply,
	// Antes de redactEnv, que trocaria o "|" e esconderia o começo do bloco.
	redactBlock,
	redactEnv,
	// Em JSON formatado o valor pode vir na linha seguinte à chave.
	rule{regexp.MustCompile(`(?i)((?:password|passwd|secret|private[_-]?key|token|api[_-]?key|access[_-]?key)[\\"']*[ \t]*:[ \t]*\r?\n[ \t+-]*")(?:\\.|[^"\\\r\n])+"`), "${1}" + removed + `"`}.apply,
	redactAssignments,
	// O domínio de topo só tem letras, para não apagar versões como modulo@v1.2.3.
	rule{regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+(?:\.[A-Za-z0-9-]+)*\.[A-Za-z]{2,}`), removed}.apply,
}

// Par "name"/"value" do Kubernetes, em YAML (bloco ou fluxo) ou JSON; num diff pode haver o valor antigo e o novo.
const (
	envName = `(?i)\bname[\\"']*[ \t]*:[ \t]*[\\"']*[\w.-]*(?:password|secret|token|key)[\w.-]*[\\"']*[ \t]*`
	envKey  = `[\\"']*value[\\"']*[ \t]*:[ \t]*`
	quoted  = `"(?:\\.|[^"\\\r\n])*"?|'(?:''|[^'\r\n])*'?|\\+"[^"\r\n]*`
	// Na linha seguinte o valor vai até o fim dela; na mesma linha, até a vírgula ou o fecho.
	nextLine = `((?:[ \t]*,)?[ \t]*(?:#[^\r\n]*)?\r?\n[ \t+-]*` + envKey + `)(` + quoted + `|[^\r\n]+)`
	sameLine = `(,[ \t]*` + envKey + `)(` + quoted + `|\$\{\{?[^}\r\n]*\}\}?|[^\s,}\]][^\r\n,}\]]*)`
)

var (
	envPair  = regexp.MustCompile(envName + `(?:` + nextLine + `|` + sameLine + `)+`)
	envValue = regexp.MustCompile(`(?i)` + nextLine + `|` + sameLine)
	envQuote = regexp.MustCompile(`^\\*["']?`)
)

var (
	// Valor entre aspas, ou o resto da linha. Um "=" no início do valor é código (":=").
	header     = regexp.MustCompile(`(?i)(authorization[\\"']*[ \t]*(?::=|[:=])[ \t]*)(?:"(?:\\.|[^"\\\r\n])*"|'[^'\r\n]*'|[^= \t\r\n][^\r\n]*)`)
	bearer     = regexp.MustCompile(`(?i)bearer[ \t]+[A-Za-z0-9._~+/=:|%-]{8,}`)
	assignment = regexp.MustCompile(`(?i)((?:password|passwd|secret[_-]?key|secret|private[_-]?key|token|api[_-]?key|access[_-]?key|client-key-data|tls\.key)[\\"']*[ \t]*(?::=|=>|==|[:=])[ \t]*)("[^\s"',)](?:\\.|[^"\\\r\n]|"[^\s"'\\,;:}\])])*"?|"(?:\\.|[^"\\\r\n])*"|'[^\s'",)][^'\r\n]*'?|'[^'\r\n]*'|\\+"[^"\r\n]*|(?:\\+')?[^\s"'](?:[^\s"',]|,+[^\s"',\\{\[]|["']+[^\s"',;:}\])])*)`)
	// Referências a variáveis e literais vazios, que não são o segredo em si.
	notSecret = regexp.MustCompile(`^(?:\$\{\{|\$\{[A-Za-z_]\w*\}|\$\(|\$[A-Z_][A-Z0-9_]*\W*$|(?i:true|false|null|none|nil)\W*$)`)
	call      = regexp.MustCompile(`^[A-Za-z_][\w.]*\(`)
)

func redactHeader(s string) string {
	return header.ReplaceAllStringFunc(s, func(m string) string {
		key := header.FindStringSubmatch(m)[1]
		value := m[len(key):]
		// Já limpo pela regra de um token: o resto da linha é diagnóstico.
		if strings.HasPrefix(strings.TrimLeft(value, `[\"'`), removed[1:]) {
			return m
		}
		q := value[0]
		quoted := q == '"' || q == '\''
		// ":=" sem aspas é código, como r.Header.Get.
		if !quoted && strings.Contains(key, ":=") {
			return m
		}
		if quoted {
			return key + string(q) + removed + string(q)
		}
		return key + removed
	})
}

// redactBearer só age sobre o que parece um token, para manter frases como "missing bearer token".
func redactBearer(s string) string {
	return bearer.ReplaceAllStringFunc(s, func(m string) string {
		token := strings.TrimRight(strings.Fields(m)[1], ".:")
		onlyLetters := strings.IndexFunc(token, func(r rune) bool { return !unicode.IsLetter(r) }) < 0
		if len(token) < 8 || onlyLetters && len(token) < 20 {
			return m
		}
		return removed
	})
}

// redactEnv mantém o nome da variável e troca só o valor.
func redactEnv(s string) string {
	return envPair.ReplaceAllStringFunc(s, func(pair string) string {
		return envValue.ReplaceAllStringFunc(pair, func(m string) string {
			g := envValue.FindStringSubmatch(m)
			// Só um dos dois pares de grupos casa.
			key, value := g[1]+g[3], g[2]+g[4]
			open := envQuote.FindString(value)
			body := strings.TrimRight(value[len(open):], "\"'\\ \t\r")
			if body == "" || notSecret.MatchString(body) {
				return m
			}
			return key + open + removed + value[len(open)+len(body):]
		})
	})
}

// Indicador de bloco YAML, com âncora ou tag antes e comentário depois.
const blockStart = `(?:[&!]\S*[ \t]+)*[|>][0-9+-]*[ \t]*(?:#[^\r\n]*)?\r?$`

// Chave sensível seguida de um bloco YAML ("|" ou ">"): o valor está nas linhas mais recuadas.
var blockKey = regexp.MustCompile(`(?i)(?:password|passwd|secret|private[_-]?key|token|api[_-]?key|access[_-]?key)[\w.-]*["']?[ \t]*:[ \t]*` + blockStart)

// Em env do Kubernetes o nome sensível vem numa linha e o bloco na seguinte, em "value".
var (
	sensitiveName = regexp.MustCompile(envName)
	blockValue    = regexp.MustCompile(`(?i)\bvalue["']?[ \t]*:[ \t]*` + blockStart)
	// Linhas que não desligam o nome sensível: valores (o antigo e o novo de um diff), comentários e avisos do diff.
	keepsName = regexp.MustCompile(`(?i)^[ \t+-]*(?:value["']?[ \t]*:|#|\\|\r?$)`)
)

// indent conta o recuo, incluindo o sinal que um diff põe na frente.
func indent(line string) int { return len(line) - len(strings.TrimLeft(line, " \t+-")) }

func redactBlock(s string) string {
	lines := strings.Split(s, "\n")
	out := make([]string, 0, len(lines))
	key := -1          // recuo da chave enquanto se está dentro do bloco dela
	sensitive := false // o último "name" visto é de uma variável sensível
	for _, line := range lines {
		if key >= 0 {
			if strings.Trim(line, " \t\r+-") == "" || strings.HasPrefix(line, `\`) {
				continue
			}
			if indent(line) > key {
				if len(out) > 0 && !strings.HasSuffix(out[len(out)-1], removed) {
					out = append(out, strings.Repeat(" ", key+2)+removed)
				}
				continue
			}
			key = -1
		}
		out = append(out, line)
		envBlock := sensitive && blockValue.MatchString(line)
		if sensitiveName.MatchString(line) {
			sensitive = true
		} else if !keepsName.MatchString(line) {
			sensitive = false
		}
		if envBlock || blockKey.MatchString(line) {
			key = indent(line)
		}
	}
	return strings.Join(out, "\n")
}

// redactAssignments mantém o nome da chave e troca só o valor.
func redactAssignments(s string) string {
	return assignment.ReplaceAllStringFunc(s, func(m string) string {
		g := assignment.FindStringSubmatch(m)
		key, value := g[1], g[2]
		body := strings.TrimLeft(value, `\`)
		open, end := "", ""
		if body != "" && (body[0] == '"' || body[0] == '\'') {
			open = value[:len(value)-len(body)+1]
			body = body[1:]
			if len(open) == 1 && strings.HasSuffix(body, open) {
				body, end = body[:len(body)-1], open
			}
		}
		if len(open) != 1 {
			// Barras finais pertencem à aspa escapada que fecha o valor.
			trimmed := strings.TrimRight(body, `\`)
			body, end = trimmed, body[len(trimmed):]
		}
		minimum := 8
		if strings.HasPrefix(strings.ToLower(key), "passw") {
			minimum = 4
		}
		if len(body) < minimum || notSecret.MatchString(body) || open == "" && call.MatchString(body) {
			return m
		}
		return key + open + removed + end
	})
}

var (
	ipv4     = regexp.MustCompile(`\d{1,3}(?:\.\d{1,3}){3}`)
	homePath = regexp.MustCompile(`/home/[^\s"':]*`)
)

// Redact troca segredos por [removido]. Com local, remove também IPs privados e caminhos em /home.
// Deve ser aplicada antes de Truncate: um corte pode deixar um pedaço de token que nenhum padrão reconhece.
func Redact(s string, local bool) string {
	for _, apply := range rules {
		s = apply(s)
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
