package diagnose

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"time"
)

const (
	githubTimeout = time.Minute
	modelTimeout  = 3 * time.Minute // o SDK do Gemini não tem prazo próprio

	usage = "uso: diagnose analyze (-run <id> | -canary) -out <arquivo> | diagnose publish -in <arquivo> | " +
		"diagnose redact [-local] [-diff] [-first <n> | -last <n>]"
)

// Comment é o que o job analyze entrega ao job publish.
type Comment struct {
	SHA    string `json:"sha"`
	PR     int    `json:"pr"`
	Marker string `json:"marker"`
	Body   string `json:"body"`
}

// Endpoints são os endereços das APIs. Model vazio é a produção do provedor.
type Endpoints struct{ GitHub, Model string }

// errUsage indica argumentos errados.
var errUsage = errors.New(usage)

type command struct {
	getenv func(string) string
	in     io.Reader
	out    io.Writer
	urls   Endpoints
}

// Run executa o comando e devolve o código de saída. Sai com 0 quando não há o que publicar por falta
// de falha, de chave ou de resposta do modelo; o arquivo só é criado quando há comentário. A saída nunca
// traz evidências nem texto do modelo, porque o log do workflow é público. A exceção é redact, que roda
// na máquina local e devolve a entrada já limpa.
func Run(ctx context.Context, args []string, getenv func(string) string, stdin io.Reader, stdout, stderr io.Writer, urls Endpoints) int {
	c := command{getenv: getenv, in: stdin, out: stdout, urls: urls}
	err := errUsage
	if len(args) > 0 {
		switch args[0] {
		case "analyze":
			err = c.analyze(ctx, args[1:])
		case "publish":
			err = c.publish(ctx, args[1:])
		case "redact":
			err = c.redact(args[1:])
		}
	}
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errUsage):
		fmt.Fprintln(stderr, err)
		return 2
	default:
		fmt.Fprintln(stderr, "diagnose:", err)
		return 1
	}
}

// redact limpa a entrada inteira e só depois corta: cortar antes pode deixar um pedaço de segredo.
func (c command) redact(args []string) error {
	f := flag.NewFlagSet("redact", flag.ContinueOnError)
	diff := f.Bool("diff", false, "põe o código antes de documentos e go.sum")
	local := f.Bool("local", false, "remove também IPs privados e caminhos em /home")
	first := f.Int("first", 0, "mantém só os primeiros n caracteres (0: sem limite)")
	last := f.Int("last", 0, "mantém só os últimos n caracteres (0: sem limite)")
	if err := parse(f, args); err != nil {
		return err
	}
	if *first < 0 || *last < 0 || *first > 0 && *last > 0 {
		return errUsage
	}
	data, err := io.ReadAll(c.in)
	if err != nil {
		return errors.New("não foi possível ler a entrada")
	}
	text := Redact(string(data), *local)
	if *diff {
		text = CodeFirst(text)
	}
	// Truncate preserva o fim do primeiro texto e o começo do segundo.
	switch {
	case *first > 0:
		_, text = Truncate("", text, *first)
	case *last > 0:
		text, _ = Truncate(text, "", *last)
	}
	_, err = io.WriteString(c.out, text)
	return err
}

// parse lê as flags e não aceita argumentos soltos.
func parse(f *flag.FlagSet, args []string) error {
	f.SetOutput(io.Discard) // a mensagem do pacote flag repetiria o argumento
	if err := f.Parse(args); err != nil || f.NArg() > 0 {
		return errUsage
	}
	return nil
}

func (c command) analyze(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("analyze", flag.ContinueOnError)
	runID := f.Int64("run", 0, "id do run do CI")
	canary := f.Bool("canary", false, "lê SHA, CONTEXT, LOGS e DIFF do ambiente")
	out := f.String("out", "", "arquivo do comentário")
	if err := parse(f, args); err != nil {
		return err
	}
	if *out == "" || *runID < 0 || *canary == (*runID != 0) {
		return errUsage
	}
	// Um arquivo de uma execução anterior não pode ser publicado no lugar desta.
	if err := os.Remove(*out); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}

	var ev Evidence
	if *canary {
		ev = Evidence{Kind: "canary", SHA: c.getenv("SHA"), Context: c.getenv("CONTEXT"),
			Logs: c.getenv("LOGS"), Diff: c.getenv("DIFF")}
		if !shaPattern.MatchString(ev.SHA) {
			return errors.New("SHA inválido: são esperados 40 caracteres hexadecimais")
		}
	} else {
		g, err := c.github()
		if err != nil {
			return err
		}
		var failed []string
		if ev, failed, err = g.CIEvidence(ctx, *runID); err != nil {
			return err
		}
		if ev.DiffErr != nil {
			fmt.Fprintf(c.out, "::warning::diff indisponível: %v\n", ev.DiffErr)
		}
		if len(failed) == 0 {
			fmt.Fprintln(c.out, "nenhum job falhou; nada a publicar")
			return nil
		}
		// Antes do provedor: funciona sem chave e nada da falha de segurança chega ao modelo.
		if slices.Contains(failed, sastJob) {
			marker := Marker(ev.Kind, "none", ev.SHA)
			return write(*out, Comment{ev.SHA, ev.PR, marker, marker + "\n" + SecurityNotice + "\n"})
		}
	}

	name := c.getenv("DIAGNOSE_PROVIDER")
	if name == "" {
		name = "claude"
	}
	p, err := NewProvider(name, c.getenv, c.urls.Model)
	if errors.Is(err, ErrNoKey) {
		c.warn(err.Error())
		return nil
	}
	if err != nil {
		return err
	}

	// O prazo cobre só o modelo, para uma falha do GitHub não passar por falha dele.
	modelCtx, cancel := context.WithTimeout(ctx, modelTimeout)
	defer cancel()
	text, err := p.Diagnose(modelCtx, BuildRequest(ev))
	if err != nil {
		// Só mensagens fixas: o erro do SDK traz o corpo da resposta, que pode repetir as evidências.
		reason := "falha na chamada do modelo"
		var status statusError
		switch {
		case errors.As(err, &status):
			reason = fmt.Sprintf("%s (%v)", reason, status)
		case errors.Is(err, ErrInterrupted):
			reason = ErrInterrupted.Error()
		case errors.Is(err, ErrRefused):
			reason = ErrRefused.Error()
		case errors.Is(err, ErrEmpty):
			reason = ErrEmpty.Error()
		case errors.Is(err, context.DeadlineExceeded):
			reason = "o modelo não respondeu no prazo"
		}
		c.warn(p.Name() + ": " + reason)
		return nil
	}
	marker := Marker(ev.Kind, p.Name(), ev.SHA)
	return write(*out, Comment{ev.SHA, ev.PR, marker, RenderComment(marker, p.Model(), text)})
}

// warn anota no resumo do workflow um diagnóstico que não vai ser publicado.
func (c command) warn(message string) {
	fmt.Fprintf(c.out, "::warning::sem diagnóstico: %s\n", message)
}

func (c command) github() (*GitHub, error) {
	g := &GitHub{BaseURL: c.urls.GitHub, Token: c.getenv("GITHUB_TOKEN"), Repo: c.getenv("GITHUB_REPOSITORY"),
		HTTP: &http.Client{Timeout: githubTimeout}}
	if g.Token == "" || g.Repo == "" {
		return nil, errors.New("defina GITHUB_TOKEN e GITHUB_REPOSITORY")
	}
	return g, nil
}

func write(path string, comment Comment) error {
	data, err := json.Marshal(comment)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

var markerPattern = regexp.MustCompile(`^<!-- diagnose:(?:ci|canary):(?:claude|gemini|none):([0-9a-fA-F]{40}) -->$`)

func (c command) publish(ctx context.Context, args []string) error {
	f := flag.NewFlagSet("publish", flag.ContinueOnError)
	in := f.String("in", "", "arquivo do comentário")
	if err := parse(f, args); err != nil {
		return err
	}
	if *in == "" {
		return errUsage
	}
	data, err := os.ReadFile(*in)
	if err != nil {
		return err
	}
	var comment Comment
	if err := json.Unmarshal(data, &comment); err != nil {
		return errors.New("comentário ilegível")
	}

	// O arquivo vem de outro job: nada dele entra numa URL ou num marker sem validação.
	m := markerPattern.FindStringSubmatch(comment.Marker)
	switch {
	case !shaPattern.MatchString(comment.SHA):
		return errors.New("SHA inválido no comentário")
	case comment.PR < 0:
		return errors.New("número de PR inválido no comentário")
	case m == nil || m[1] != comment.SHA:
		return errors.New("marker inválido no comentário")
	case !strings.HasPrefix(comment.Body, comment.Marker):
		return errors.New("o corpo do comentário não começa com o marker")
	}
	g, err := c.github()
	if err != nil {
		return err
	}
	return g.Upsert(ctx, Evidence{SHA: comment.SHA, PR: comment.PR}, comment.Marker, comment.Body)
}
