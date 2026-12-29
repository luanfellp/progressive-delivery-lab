package diagnose

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

const (
	testSHA   = "0123456789abcdef0123456789abcdef01234567"
	testToken = "token-do-workflow"
	bot       = "github-actions[bot]"
)

type fakeComment struct {
	ID         int64
	Login      string
	Body       string
	Collection string // caminho da lista: issues/N/comments ou commits/SHA/comments
}

// fakeGitHub imita só as rotas usadas. As listas têm no máximo 30 itens por página, com Link.
type fakeGitHub struct {
	t   *testing.T
	url string

	event      string
	sha        string
	prs        []int
	jobs       []map[string]any
	logs       map[int64]string
	logURL     string // se preenchido, o download do log redireciona para ele
	diff       string
	diffStatus int
	status     int // se preenchido, toda rota falha com ele
	comments   []fakeComment

	mu       sync.Mutex
	requests []string
	auth     []string
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	f := &fakeGitHub{t: t, event: "pull_request", sha: testSHA, prs: []int{7}, logs: map[int64]string{}, diff: "+linha nova\n"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	f.url = srv.URL
	return f
}

func (f *fakeGitHub) client() *GitHub {
	return &GitHub{BaseURL: f.url, Token: testToken, Repo: "dono/repo", HTTP: &http.Client{Timeout: 5 * time.Second}}
}

func (f *fakeGitHub) job(id int64, name, conclusion, step, log string) {
	f.jobs = append(f.jobs, map[string]any{"id": id, "name": name, "conclusion": conclusion, "steps": []map[string]any{
		{"name": "preparar", "conclusion": "success"}, {"name": step, "conclusion": conclusion},
	}})
	f.logs[id] = log
}

func (f *fakeGitHub) seen(prefix string) (n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, r := range f.requests {
		if strings.HasPrefix(r, prefix) {
			n++
		}
	}
	return n
}

// page devolve a página pedida de um total de n itens e põe o Link para a seguinte.
func (f *fakeGitHub) page(w http.ResponseWriter, r *http.Request, n int) (int, int) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	page = max(page, 1)
	from, to := min((page-1)*30, n), min(page*30, n)
	if to < n {
		w.Header().Set("Link", fmt.Sprintf(`<%s%s?per_page=100&page=%d>; rel="next", <%s%s?page=9>; rel="last"`,
			f.url, r.URL.Path, page+1, f.url, r.URL.Path))
	}
	return from, to
}

func (f *fakeGitHub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path, ok := strings.CutPrefix(r.URL.Path, "/repos/dono/repo/")
	f.mu.Lock()
	f.requests = append(f.requests, r.Method+" "+path)
	f.auth = append(f.auth, r.Header.Get("Authorization"))
	f.mu.Unlock()
	if !ok {
		f.t.Errorf("rota inesperada %s", r.URL.Path)
	}
	if f.status != 0 {
		w.WriteHeader(f.status)
		io.WriteString(w, `{"message":"CORPO-DO-ERRO"}`)
		return
	}
	var id int64
	switch {
	case path == "actions/runs/99":
		prs := []map[string]any{}
		for _, n := range f.prs {
			prs = append(prs, map[string]any{"number": n})
		}
		json.NewEncoder(w).Encode(map[string]any{"event": f.event, "head_sha": f.sha, "pull_requests": prs})
	case path == "actions/runs/99/jobs":
		from, to := f.page(w, r, len(f.jobs))
		json.NewEncoder(w).Encode(map[string]any{"total_count": len(f.jobs), "jobs": f.jobs[from:to]})
	case scan(path, "actions/jobs/%d/logs", &id):
		if f.logURL != "" {
			http.Redirect(w, r, f.logURL, http.StatusFound)
			return
		}
		io.WriteString(w, f.logs[id])
	case r.Header.Get("Accept") == "application/vnd.github.diff" &&
		(strings.HasPrefix(path, "pulls/") || strings.HasPrefix(path, "commits/")):
		if f.diffStatus != 0 {
			w.WriteHeader(f.diffStatus)
			return
		}
		io.WriteString(w, f.diff)
	case strings.HasSuffix(path, "/comments") && r.Method == http.MethodGet:
		var list []map[string]any
		for _, c := range f.comments {
			if c.Collection == path {
				list = append(list, map[string]any{"id": c.ID, "body": c.Body, "user": map[string]any{"login": c.Login}})
			}
		}
		from, to := f.page(w, r, len(list))
		json.NewEncoder(w).Encode(append([]map[string]any{}, list[from:to]...))
	case strings.HasSuffix(path, "/comments") && r.Method == http.MethodPost:
		f.comments = append(f.comments, fakeComment{ID: int64(1000 + len(f.comments)), Login: bot, Body: f.body(r), Collection: path})
		w.WriteHeader(http.StatusCreated)
		io.WriteString(w, `{}`)
	case r.Method == http.MethodPatch:
		// Comentário de PR e de commit têm rotas de edição diferentes.
		for i, c := range f.comments {
			route := fmt.Sprintf("comments/%d", c.ID)
			if strings.HasPrefix(c.Collection, "issues/") {
				route = "issues/" + route
			}
			if path == route {
				f.comments[i].Body = f.body(r)
				io.WriteString(w, `{}`)
				return
			}
		}
		w.WriteHeader(http.StatusNotFound)
	default:
		f.t.Errorf("rota inesperada %s %s", r.Method, path)
		w.WriteHeader(http.StatusNotFound)
	}
}

func scan(s, format string, id *int64) bool {
	_, err := fmt.Sscanf(s, format, id)
	return err == nil && fmt.Sprintf(format, *id) == s
}

func (f *fakeGitHub) body(r *http.Request) string {
	var in struct{ Body string }
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		f.t.Error(err)
	}
	return in.Body
}

func evidence(t *testing.T, f *fakeGitHub) (Evidence, []string) {
	t.Helper()
	ev, failed, err := f.client().CIEvidence(context.Background(), 99)
	if err != nil {
		t.Fatal(err)
	}
	return ev, failed
}

func TestCIEvidenceUsesFailedJobLogsAndDiff(t *testing.T) {
	f := newFakeGitHub(t)
	f.job(1, "test", "failure", "rodar os testes", "--- FAIL: TestX\n")
	f.job(2, "validate", "success", "validar", "LOG-DE-SUCESSO\n")

	ev, failed := evidence(t, f)
	if ev.Kind != "ci" || ev.SHA != testSHA || ev.PR != 7 || fmt.Sprint(failed) != "[test]" {
		t.Errorf("%+v %v", ev, failed)
	}
	if !strings.Contains(ev.Logs, "--- FAIL: TestX") || strings.Contains(ev.Logs, "SUCESSO") {
		t.Errorf("logs %q", ev.Logs)
	}
	if !strings.Contains(ev.Context, "test") || !strings.Contains(ev.Context, "rodar os testes") ||
		strings.Contains(ev.Context, "preparar") {
		t.Errorf("contexto %q", ev.Context)
	}
	if ev.Diff != "+linha nova\n" || f.seen("GET pulls/7") != 1 {
		t.Errorf("diff %q %v", ev.Diff, f.requests)
	}
	for _, a := range f.auth {
		if a != "Bearer "+testToken {
			t.Errorf("Authorization %q", a)
		}
	}
}

// Só o evento pull_request comenta no PR; um push também pode trazer pull_requests preenchido.
func TestCIEvidencePushUsesCommit(t *testing.T) {
	for _, c := range []struct {
		event string
		prs   []int
	}{{"push", []int{7}}, {"pull_request", nil}} {
		f := newFakeGitHub(t)
		f.event, f.prs = c.event, c.prs
		f.job(1, "test", "failure", "testes", "x")
		ev, _ := evidence(t, f)
		if ev.PR != 0 || f.seen("GET commits/"+testSHA) != 1 || f.seen("GET pulls/") != 0 {
			t.Errorf("%s: PR=%d %v", c.event, ev.PR, f.requests)
		}
	}
}

func TestCIEvidenceFollowsJobPages(t *testing.T) {
	f := newFakeGitHub(t)
	for i := int64(1); i <= 30; i++ {
		f.job(i, fmt.Sprint("ok-", i), "success", "x", "")
	}
	f.job(31, "test", "failure", "testes", "FALHA-NA-PAGINA-2")
	ev, failed := evidence(t, f)
	if len(failed) != 1 || !strings.Contains(ev.Logs, "FALHA-NA-PAGINA-2") {
		t.Errorf("%v %q", failed, ev.Logs)
	}
}

func TestCIEvidenceCleansActionsLog(t *testing.T) {
	const stamp = "2026-12-28T10:00:00.1234567Z "
	pem := "LS0tLS1CRUdJTiBSU0EgUFJJVkFURSBLRVktLS0tLQ"
	lines := []string{
		"env:", "\x1b[36;1m- name: DB_PASSWORD\x1b[0m", "  value: segredo-do-kubernetes",
		"cert: " + pem, "  SEGUNDALINHADOBLOCOPEMEMBASE64AAAA",
	}
	f := newFakeGitHub(t)
	f.job(1, "test", "failure", "testes", "\ufeff"+stamp+strings.Join(lines, "\r\n"+stamp)+"\r\n")

	ev, _ := evidence(t, f)
	for _, bad := range []string{"2026-12-28T", "\x1b", "\ufeff", "segredo-do-kubernetes", "SEGUNDALINHA", pem} {
		if strings.Contains(ev.Logs, bad) {
			t.Errorf("sobrou %q em %q", bad, ev.Logs)
		}
	}
	if !strings.Contains(ev.Logs, "DB_PASSWORD") {
		t.Errorf("logs %q", ev.Logs)
	}
}

// Cortar antes de limpar deixaria um pedaço de token que nenhum padrão reconhece.
func TestCIEvidenceRedactsBeforeCutting(t *testing.T) {
	line := "usando ghp_" + strings.Repeat("Q", 36) + " agora\n"
	for pad := 0; pad < len(line); pad += 5 {
		f := newFakeGitHub(t)
		f.job(1, "test", "failure", "testes", strings.Repeat(line, 1000)+strings.Repeat(".", pad))
		ev, _ := evidence(t, f)
		if strings.Contains(ev.Logs, "QQQQ") {
			t.Fatalf("pad %d: sobrou um pedaço do token", pad)
		}
	}
}

func TestCIEvidenceTwoJobsBothSurvive(t *testing.T) {
	f := newFakeGitHub(t)
	// A chave privada sem fim de um job não pode apagar o log do outro.
	long := strings.Repeat("ruído do log ção\n", 5000)
	f.job(1, "test", "failure", strings.Repeat("passo ", 3000), "-----BEGIN PRIVATE KEY-----\nabc")
	f.logs[1] = long + "FIM-DO-PRIMEIRO\n-----BEGIN PRIVATE KEY-----\nabc"
	f.job(2, "validate", "failure", "validar", long+"FIM-DO-SEGUNDO")
	f.diff = strings.Repeat("+diff\n", 20000)

	ev, _ := evidence(t, f)
	user := BuildRequest(ev).User
	for _, want := range []string{"job: test", "job: validate", "FIM-DO-PRIMEIRO", "FIM-DO-SEGUNDO"} {
		if !strings.Contains(user, want) {
			t.Errorf("falta %q no pedido", want)
		}
	}
}

func TestCIEvidenceWithoutDiff(t *testing.T) {
	f := newFakeGitHub(t)
	f.diffStatus = http.StatusNotAcceptable
	f.job(1, "test", "failure", "testes", "LOG")
	ev, _ := evidence(t, f)
	if ev.Diff != "" || ev.Logs == "" || !strings.Contains(ev.Context, "diff não está disponível") {
		t.Errorf("%+v", ev)
	}
}

// A URL assinada do log fica em outro host, que não pode receber o token nem aparecer no erro.
func TestCIEvidenceLogRedirect(t *testing.T) {
	var auth string
	status := http.StatusOK
	storage := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		w.WriteHeader(status)
		io.WriteString(w, "LOG-ASSINADO")
	}))
	defer storage.Close()
	f := newFakeGitHub(t)
	f.logURL = strings.Replace(storage.URL, "127.0.0.1", "localhost", 1) + "/log?sig=ASSINATURA"
	f.job(1, "test", "failure", "testes", "")

	ev, _ := evidence(t, f)
	if !strings.Contains(ev.Logs, "LOG-ASSINADO") || auth != "" {
		t.Errorf("logs %q, Authorization %q", ev.Logs, auth)
	}

	status = http.StatusForbidden
	for _, url := range []string{f.logURL, "http://localhost:1/log?sig=ASSINATURA"} {
		f.logURL = url
		_, _, err := f.client().CIEvidence(context.Background(), 99)
		if err == nil || strings.Contains(err.Error(), "ASSINATURA") || strings.Contains(err.Error(), "LOG-ASSINADO") {
			t.Errorf("erro %v", err)
		}
	}
}

func TestGitHubErrorHidesBody(t *testing.T) {
	f := newFakeGitHub(t)
	f.status = http.StatusForbidden
	_, _, err := f.client().CIEvidence(context.Background(), 99)
	if err == nil || !strings.Contains(err.Error(), "403") || strings.Contains(err.Error(), "CORPO") {
		t.Errorf("erro %v", err)
	}
}

// targets são os dois destinos de comentário: PR e commit.
var targets = []struct {
	ev         Evidence
	collection string
}{
	{Evidence{SHA: testSHA, PR: 7}, "issues/7/comments"},
	{Evidence{SHA: testSHA}, "commits/" + testSHA + "/comments"},
}

func TestUpsertUpdatesOnSecondPage(t *testing.T) {
	marker := Marker("ci", "claude", testSHA)
	for _, c := range targets {
		f := newFakeGitHub(t)
		for i := int64(1); i <= 30; i++ {
			f.comments = append(f.comments, fakeComment{i, "pessoa", "oi", c.collection})
		}
		f.comments = append(f.comments, fakeComment{31, bot, marker + "\nantigo", c.collection})

		if err := f.client().Upsert(context.Background(), c.ev, marker, marker+"\nnovo"); err != nil {
			t.Fatal(err)
		}
		if len(f.comments) != 31 || f.comments[30].Body != marker+"\nnovo" {
			t.Errorf("%s: %d comentários, último %q", c.collection, len(f.comments), f.comments[len(f.comments)-1].Body)
		}
	}
}

func TestUpsertIgnoresForeignMarker(t *testing.T) {
	marker := Marker("ci", "claude", testSHA)
	for _, c := range targets {
		f := newFakeGitHub(t)
		f.comments = []fakeComment{
			{1, "intruso", marker + "\nfalso", c.collection},
			{2, bot, "citando " + marker, c.collection},
		}
		if err := f.client().Upsert(context.Background(), c.ev, marker, marker+"\nnovo"); err != nil {
			t.Fatal(err)
		}
		if len(f.comments) != 3 || f.comments[0].Body != marker+"\nfalso" || f.comments[1].Body != "citando "+marker ||
			f.comments[2].Body != marker+"\nnovo" || f.comments[2].Collection != c.collection {
			t.Errorf("%s: %+v", c.collection, f.comments)
		}
	}
}
