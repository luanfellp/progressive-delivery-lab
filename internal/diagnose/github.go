package diagnose

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	botLogin = "github-actions[bot]"
	sastJob  = "sast" // o resultado da análise de segurança não vai para o modelo nem para o comentário

	jsonMedia = "application/vnd.github+json"
	diffMedia = "application/vnd.github.diff"

	// Parte de log que sempre sobrevive ao Truncate de BuildRequest, com folga para uma nova limpeza.
	logBudget = (maxEvidence-maxContext)*60/100 - 500
)

// GitHub é o cliente das poucas rotas da API usadas pelo diagnóstico.
type GitHub struct {
	BaseURL, Token, Repo string // Repo no formato dono/nome
	HTTP                 *http.Client
}

var (
	shaPattern = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)
	// Cores do terminal e o carimbo que o Actions põe em cada linha. Os dois atrapalham as regras de
	// limpeza que olham o começo da linha ou linhas vizinhas.
	ansi      = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)
	timestamp = regexp.MustCompile(`(?m)^\x{FEFF}?\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}(?:\.\d+)?Z ?`)
	nextLink  = regexp.MustCompile(`<([^<>]*)>\s*;\s*rel="next"`)
	anyURL    = regexp.MustCompile(`https?://[^\s"']+`)
)

type job struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	Conclusion string `json:"conclusion"`
	Steps      []struct {
		Name       string `json:"name"`
		Conclusion string `json:"conclusion"`
	} `json:"steps"`
}

// CIEvidence coleta a falha de um run: os jobs que falharam, o fim do log de cada um, já limpo, e o
// diff. Sem job falho, ou com o sast entre eles, não baixa log nem diff.
func (g *GitHub) CIEvidence(ctx context.Context, runID int64) (Evidence, []string, error) {
	var run struct {
		Event        string `json:"event"`
		HeadSHA      string `json:"head_sha"`
		PullRequests []struct {
			Number int `json:"number"`
		} `json:"pull_requests"`
	}
	base := fmt.Sprintf("/actions/runs/%d", runID)
	if _, err := g.call(ctx, http.MethodGet, g.url(base), jsonMedia, nil, &run); err != nil {
		return Evidence{}, nil, err
	}
	if !shaPattern.MatchString(run.HeadSHA) {
		return Evidence{}, nil, errors.New("SHA inválido no run")
	}
	ev := Evidence{Kind: "ci", SHA: run.HeadSHA}
	if run.Event == "pull_request" && len(run.PullRequests) > 0 {
		ev.PR = run.PullRequests[0].Number
	}

	var failed []job
	var names []string
	err := g.pages(ctx, base+"/jobs?per_page=100", func(page []byte) error {
		var list struct {
			Jobs []job `json:"jobs"`
		}
		if err := json.Unmarshal(page, &list); err != nil {
			return errors.New("GitHub: lista de jobs ilegível")
		}
		for _, j := range list.Jobs {
			if j.Conclusion == "failure" {
				failed, names = append(failed, j), append(names, j.Name)
			}
		}
		return nil
	})
	if err != nil {
		return Evidence{}, nil, err
	}
	if len(failed) == 0 || slices.Contains(names, sastJob) {
		return ev, names, nil
	}

	var summary, logs strings.Builder
	summary.WriteString("Jobs que falharam:\n")
	for _, j := range failed {
		var steps []string
		for _, s := range j.Steps {
			if s.Conclusion == "failure" {
				steps = append(steps, s.Name)
			}
		}
		step := strings.Join(steps, ", ")
		if step == "" {
			step = "nenhum passo marcado como falho"
		}
		fmt.Fprintf(&summary, "- job %s, passo: %s\n", j.Name, step)

		// Cada job tem a mesma fatia, contando o próprio cabeçalho.
		head := fmt.Sprintf("=== job: %s ===\n", j.Name)
		log, err := g.call(ctx, http.MethodGet, g.url(fmt.Sprintf("/actions/jobs/%d/logs", j.ID)), jsonMedia, nil, nil)
		if err != nil {
			return Evidence{}, nil, err
		}
		logs.WriteString(head)
		logs.WriteString(logTail(string(log.body), logBudget/len(failed)-utf8.RuneCountInString(head)-1))
		logs.WriteByte('\n')
	}
	ev.Logs = logs.String()

	diffPath := "/commits/" + ev.SHA
	if ev.PR > 0 {
		diffPath = fmt.Sprintf("/pulls/%d", ev.PR)
	}
	// O diff ajuda, mas não é indispensável: o GitHub recusa os grandes demais.
	if diff, err := g.call(ctx, http.MethodGet, g.url(diffPath), diffMedia, nil, nil); err != nil {
		ev.DiffErr = err
		summary.WriteString("O diff não está disponível.\n")
	} else {
		ev.Diff = string(diff.body)
	}
	ev.Context = summary.String()
	return ev, names, nil
}

// logTail limpa o log inteiro e só então guarda as últimas max runas.
func logTail(log string, max int) string {
	log = ansi.ReplaceAllString(strings.TrimPrefix(log, "\ufeff"), "")
	r := []rune(Redact(timestamp.ReplaceAllString(log, ""), false))
	if max < 0 {
		max = 0
	}
	if len(r) > max {
		r = r[len(r)-max:]
	}
	return string(r)
}

// Upsert cria o comentário no PR, ou no commit quando não há PR. Se o bot do Actions já publicou um
// com o mesmo marker no começo, atualiza esse.
func (g *GitHub) Upsert(ctx context.Context, ev Evidence, marker, body string) error {
	list, edit := "/commits/"+ev.SHA+"/comments", "/comments/"
	if ev.PR > 0 {
		list, edit = fmt.Sprintf("/issues/%d/comments", ev.PR), "/issues/comments/"
	}

	var found int64
	err := g.pages(ctx, list+"?per_page=100", func(page []byte) error {
		var comments []struct {
			ID   int64  `json:"id"`
			Body string `json:"body"`
			User struct {
				Login string `json:"login"`
			} `json:"user"`
		}
		if err := json.Unmarshal(page, &comments); err != nil {
			return errors.New("GitHub: lista de comentários ilegível")
		}
		for _, c := range comments {
			if found == 0 && c.User.Login == botLogin && strings.HasPrefix(c.Body, marker) {
				found = c.ID
			}
		}
		return nil
	})
	if err != nil {
		return err
	}

	method, path := http.MethodPost, list
	if found != 0 {
		method, path = http.MethodPatch, fmt.Sprintf("%s%d", edit, found)
	}
	_, err = g.call(ctx, method, g.url(path), jsonMedia, map[string]string{"body": body}, nil)
	return err
}

func (g *GitHub) url(path string) string { return g.BaseURL + "/repos/" + g.Repo + path }

// pages percorre todas as páginas de uma lista, seguindo o Link.
func (g *GitHub) pages(ctx context.Context, path string, each func([]byte) error) error {
	for next := g.url(path); next != ""; {
		resp, err := g.call(ctx, http.MethodGet, next, jsonMedia, nil, nil)
		if err != nil {
			return err
		}
		if err := each(resp.body); err != nil {
			return err
		}
		next = ""
		if m := nextLink.FindStringSubmatch(resp.link); m != nil {
			// O token só vai para a própria API.
			if !strings.HasPrefix(m[1], g.BaseURL+"/") {
				return errors.New("GitHub: a próxima página aponta para outro endereço")
			}
			next = m[1]
		}
	}
	return nil
}

type response struct {
	body []byte
	link string
}

// call faz um pedido e, se out não for nil, decodifica a resposta nele. Os erros não trazem o corpo
// da resposta nem URLs assinadas, porque o log do workflow é público.
func (g *GitHub) call(ctx context.Context, method, target, accept string, in, out any) (response, error) {
	var payload io.Reader
	if in != nil {
		raw, err := json.Marshal(in)
		if err != nil {
			return response{}, err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, payload)
	if err != nil {
		return response{}, errors.New("GitHub: endereço inválido")
	}
	// No pedido, e não no transporte: o cliente o retira num redirecionamento para outro host.
	req.Header.Set("Authorization", "Bearer "+g.Token)
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	fail := func(format string, args ...any) (response, error) {
		return response{}, fmt.Errorf("GitHub: %s %s: "+format, append([]any{method, req.URL.Path}, args...)...)
	}

	resp, err := g.HTTP.Do(req)
	if err != nil {
		return fail("%s", cause(err))
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fail("status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fail("%s", cause(err))
	}
	if out != nil {
		if err := json.Unmarshal(body, out); err != nil {
			return fail("resposta ilegível")
		}
	}
	return response{body: body, link: resp.Header.Get("Link")}, nil
}

// cause descreve um erro de transporte sem o endereço, que pode ser a URL assinada do log.
func cause(err error) string {
	var u *url.Error
	if errors.As(err, &u) {
		err = u.Err
	}
	return anyURL.ReplaceAllString(err.Error(), "[endereço]")
}
