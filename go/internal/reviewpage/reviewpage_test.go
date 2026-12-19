package reviewpage

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/judgefile"
	"github.com/sarielhp/relatex/internal/mediamodel"
)

const captionSHA = "cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"

func reviewDocument(t *testing.T, directory string, keys []string) map[string]any {
	t.Helper()
	items, nodes, order := map[string]any{}, map[string]any{}, []any{}
	for _, key := range keys {
		write(t, filepath.Join(directory, "figs", key+".png"), key)
		original := mediamodel.Encoded([]byte(key), "image/png")
		sha := original["sha256"].(string)
		items[sha] = map[string]any{"schema_version": mediamodel.MediaVersion, "sha256": sha,
			"representations": map[string]any{"original": original}}
		span := map[string]any{"type": "image", "id": "i-" + key, "source": key + ".png", "asset": sha}
		nodes[key] = map[string]any{"id": key, "type": "paragraph", "content": []any{span}}
		order = append(order, key)
	}
	return map[string]any{"nodes": nodes, "block_order": order, "assets": map[string]any{"items": items}}
}

func reviewSpan(doc map[string]any, key string) map[string]any {
	node := doc["nodes"].(map[string]any)[key].(map[string]any)
	return node["content"].([]any)[0].(map[string]any)
}

// fixture is a paper with drafts f00..f(n-1) the judges accepted, f-revise they revised, f-stale whose
// verdict is for another draft text, and two colour captions the judges accepted.
func fixture(t *testing.T, accepted int) Paper {
	t.Helper()
	directory := t.TempDir()
	alt := strings.Builder{}
	judge := strings.Builder{}
	judge.WriteString("[judge]\nmodels = \"lumen/deepseek-v4.1,lumen/muse-glimmer-30b\"\ntool = \"judge_alt-1\"\njudged = \"2026-11-29\"\n")
	keys := []string{"f-revise", "f-stale"}
	for index := range accepted {
		keys = append(keys, fmt.Sprintf("f%02d", index))
	}
	doc := reviewDocument(t, directory, keys)
	for _, key := range keys {
		sha := reviewSpan(doc, key)["asset"]
		text := "A figure " + key + "."
		fmt.Fprintf(&alt, "[figs.%s]\nalt = %q\nprovenance = \"model\"\nview = \"whole\"\nsha256 = %q\n\n", key, text, sha)
		verdict, judgedText := judgefile.Accept, text
		switch key {
		case "f-revise":
			verdict = judgefile.Revise
		case "f-stale":
			judgedText = "An older draft."
		}
		fmt.Fprintf(&judge, "\n[figs.%s]\nsha256 = %q\ntext_sha256 = %q\nverdict = %q\nreason = \"checked\"\n",
			key, sha, judgefile.TextSHA(judgedText, "", ""), verdict)
	}
	for _, key := range []string{"fig:a", "fig:b"} {
		fmt.Fprintf(&judge, "\n[captions.%q]\nsha256 = %q\nverdict = \"accept\"\nreason = \"dashed and solid\"\n", key, captionSHA)
	}
	write(t, filepath.Join(directory, figdesc.FileName), alt.String())
	write(t, filepath.Join(directory, judgefile.FileName), judge.String())
	report := map[string]any{"structural": []any{map[string]any{"check": "use_of_color", "items": []any{
		map[string]any{"label": "fig:a", "sha256": captionSHA, "text": "Figure 1: red and blue."},
		map[string]any{"label": "fig:b", "sha256": captionSHA, "text": "Figure 2: green."}}}}}
	return Paper{Root: "../../..", Doc: doc, Name: "p", Dir: directory, Output: directory, Report: report}
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func open(t *testing.T, paper Paper) *Session {
	t.Helper()
	session, err := Open([]Paper{paper}, Options{Rate: 0.05, Minimum: 3, Seed: 7, Scope: "test", Today: "2026-11-30", MaxFailures: 2})
	if err != nil {
		t.Fatal(err)
	}
	return session
}

// Escalations (a verdict out of date) come first, then revisions, then the sample; the pool outside
// the sample is not shown.
func TestQueueOrder(t *testing.T) {
	session := open(t, fixture(t, 20))
	queue := session.queue()
	if queue[0].Key != "f-revise" || queue[0].Group != GroupRevise || queue[1].Key != "f-stale" || queue[1].Group != GroupStale {
		t.Fatalf("queue starts %s/%s %s/%s", queue[0].Key, queue[0].Group, queue[1].Key, queue[1].Group)
	}
	samples := 0
	for _, card := range queue[2:] {
		samples += boolCount(card.Group == GroupSample)
	}
	if samples != 3+2 || len(queue) != 2+samples {
		t.Errorf("sample cards %d of %d", samples, len(queue))
	}
}

// A clean sample (every sampled card accepted) offers the bulk accept, which marks the rest sampled
// with the judges and the sample id, never reviewed; the sampled cards themselves are the author's
// reviews.
func TestCleanSampleBulkAccept(t *testing.T) {
	paper := fixture(t, 20)
	session := open(t, paper)
	answerSample(t, session, FigureCard, ActionAccept)
	status := session.kindStatus(poolOf(session, FigureCard))
	if !status.Clean || status.Bulk != 17 {
		t.Fatalf("status = %+v", status)
	}
	closed, err := session.Bulk(poolOf(session, FigureCard))
	if err != nil || closed != 17 {
		t.Fatalf("closed %d err %v", closed, err)
	}
	sidecar, err := figdesc.Read(filepath.Join(paper.Dir, figdesc.FileName))
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, entry := range sidecar.Entries {
		counts[entry.Provenance]++
		if entry.Provenance == figdesc.Sampled && (entry.Judges == "" || entry.Sample != "test-2026-11-30-7") {
			t.Errorf("sampled entry %+v", entry)
		}
	}
	if counts[figdesc.Sampled] != 17 || counts[figdesc.Reviewed] != 3 || counts[figdesc.Model] != 2 {
		t.Errorf("provenances %v", counts)
	}
}

// A rejected sample card enlarges the sample (doubled) and withholds the bulk accept until the larger
// sample is answered; too many failures withdraw it.
func TestRejectEnlargesTheSample(t *testing.T) {
	session := open(t, fixture(t, 40))
	if _, err := session.Bulk(poolOf(session, FigureCard)); err == nil {
		t.Fatal("bulk accepted before the sample was answered")
	}
	cards, _ := session.sample(poolOf(session, FigureCard))
	if err := session.Apply(Answer{Card: cards[0].ID, Action: ActionReject}); err != nil {
		t.Fatal(err)
	}
	status := session.kindStatus(poolOf(session, FigureCard))
	if status.Sample != 6 || status.Failures != 1 || status.Clean {
		t.Fatalf("after a reject: %+v", status)
	}
	answerSample(t, session, FigureCard, ActionAccept)
	if status := session.kindStatus(poolOf(session, FigureCard)); !status.Clean || status.Sample != 6 {
		t.Fatalf("enlarged sample answered: %+v", status)
	}
	cards, _ = session.sample(poolOf(session, FigureCard))
	for _, card := range session.pools[poolOf(session, FigureCard)][len(cards) : len(cards)+3] {
		if err := session.Apply(Answer{Card: card.ID, Action: ActionEdit, Alt: "Better."}); err != nil {
			t.Fatal(err)
		}
	}
	answerSample(t, session, FigureCard, ActionAccept)
	if status := session.kindStatus(poolOf(session, FigureCard)); status.Clean || !status.Withdrawn {
		t.Errorf("four failures: %+v", status)
	}
}

// A caption accepted on the page is the author's attestation (the plain sha); a bulk accept after a
// clean caption sample writes the sampled object form.
func TestCaptionAnswersWriteHints(t *testing.T) {
	paper := fixture(t, 3)
	session, err := Open([]Paper{paper}, Options{Rate: 0.05, Minimum: 1, Seed: 7, Scope: "test", Today: "2026-11-30", MaxFailures: 2})
	if err != nil {
		t.Fatal(err)
	}
	answerSample(t, session, CaptionCard, ActionAccept)
	if closed, bulkErr := session.Bulk(poolOf(session, CaptionCard)); bulkErr != nil || closed != 1 {
		t.Fatalf("closed %d err %v", closed, bulkErr)
	}
	data, err := os.ReadFile(filepath.Join(paper.Dir, "relatex", "hints.json"))
	if err != nil {
		t.Fatal(err)
	}
	var hints map[string]map[string]any
	if err := json.Unmarshal(data, &hints); err != nil {
		t.Fatal(err)
	}
	kinds := map[string]int{}
	for _, value := range hints["colour_captions"] {
		switch typed := value.(type) {
		case string:
			kinds["author"] += boolCount(typed == captionSHA)
		case map[string]any:
			kinds["sampled"] += boolCount(typed["kind"] == "sampled" && typed["sha256"] == captionSHA && typed["sample"] != "")
		}
	}
	if kinds["author"] != 1 || kinds["sampled"] != 1 {
		t.Errorf("hints %s", data)
	}
}

// A colour caption card shows the whole caption text the report carries (never cut at 160
// characters), preferring the longer caption field when the text field is the shorter one.
func TestCaptionCardShowsWholeCaption(t *testing.T) {
	long := "Figure 1: " + strings.Repeat("the measured trace on the panel ", 12) + "the blue numbers are dashed."
	paper := Paper{Report: map[string]any{"structural": []any{map[string]any{"check": "use_of_color", "items": []any{
		map[string]any{"label": "fig:long", "sha256": captionSHA, "text": long},
		map[string]any{"label": "fig:short", "sha256": captionSHA, "text": long[:160], "caption": long},
	}}}}}
	cards := captionCards(0, paper, &judgefile.File{})
	if len(cards) != 2 {
		t.Fatalf("cards = %+v", cards)
	}
	for _, card := range cards {
		if card.Caption != long {
			t.Errorf("%s: caption of %d chars, want the whole %d", card.Key, len(card.Caption), len(long))
		}
	}
}

func answerSample(t *testing.T, session *Session, kind, action string) { //nolint:unparam // the accepted answer is the sample; stale_test.go also answers ActionAccept
	t.Helper()
	cards, _ := session.sample(poolOf(session, kind))
	for _, card := range cards {
		if card.Answer != "" {
			continue
		}
		if err := session.Apply(Answer{Card: card.ID, Action: action}); err != nil {
			t.Fatal(err)
		}
	}
}

// The server answers only on its loopback host, refuses another page's origin and a write without the
// token, and serves only the images it listed.
func TestServerGuards(t *testing.T) {
	session := open(t, fixture(t, 5))
	server, err := NewServer(session, 4321)
	if err != nil {
		t.Fatal(err)
	}
	handler := server.Handler()
	body := `{"kind":"` + poolOf(session, FigureCard) + `"}`
	request := func(method, path, host, origin, token string) int {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Host = host
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if token != "" {
			r.Header.Set(TokenHeader, token)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Code
	}
	cases := []struct {
		method, path, host, origin, token string
		want                              int
	}{
		{"GET", "/", "127.0.0.1:4321", "", "", http.StatusOK},
		{"GET", "/state", "localhost:4321", "", "", http.StatusOK},
		{"GET", "/", "evil.example:4321", "", "", http.StatusForbidden},
		{"POST", "/bulk", "127.0.0.1:4321", "http://evil.example", server.token, http.StatusForbidden},
		{"POST", "/bulk", "127.0.0.1:4321", "http://127.0.0.1:4321", "", http.StatusForbidden},
		{"POST", "/bulk", "127.0.0.1:4321", "http://127.0.0.1:4321", "wrong", http.StatusForbidden},
		{"POST", "/bulk", "127.0.0.1:4321", "http://127.0.0.1:4321", server.token, http.StatusConflict},
		{"GET", "/img/99", "127.0.0.1:4321", "", "", http.StatusNotFound},
		{"GET", "/img/..%2f..%2fetc%2fpasswd", "127.0.0.1:4321", "", "", http.StatusNotFound},
	}
	for _, c := range cases {
		if got := request(c.method, c.path, c.host, c.origin, c.token); got != c.want {
			t.Errorf("%s %s host %s origin %q token %q: %d, want %d", c.method, c.path, c.host, c.origin, c.token, got, c.want)
		}
	}
}

// poolOf is the one sample pool of kind in a test session (one judge pair).
func poolOf(session *Session, kind string) string {
	for _, name := range session.poolNames() {
		if strings.HasPrefix(name, kind+" ") {
			return name
		}
	}
	return kind
}

// Accepts of two judge pairs are sampled apart, and a bulk accept names the pair of its pool (decision 202).
func TestEachJudgePairIsSampledApart(t *testing.T) {
	paper := fixture(t, 20)
	path := filepath.Join(paper.Dir, judgefile.FileName)
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	other := "judges = \"lumen/deepseek-v4.1,lumen/gemma-4-31b-it\"\n"
	text := strings.Replace(string(data), "[figs.f00]\n", "[figs.f00]\n"+other, 1)
	text = strings.Replace(text, "[figs.f01]\n", "[figs.f01]\n"+other, 1)
	write(t, path, text)
	session := open(t, paper)
	figurePools := 0
	for _, name := range session.poolNames() {
		figurePools += boolCount(strings.HasPrefix(name, FigureCard+" "))
	}
	gemma := FigureCard + " judged by lumen/deepseek-v4.1,lumen/gemma-4-31b-it"
	if figurePools != 2 || len(session.pools[gemma]) != 2 {
		t.Fatalf("pools %v", session.poolNames())
	}
	if status := session.kindStatus(gemma); status.Sample != 2 || status.Kind != FigureCard || status.Bulk != 0 {
		t.Errorf("gemma pool status %+v", status)
	}
}
