package reviewpage

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sarielhp/relatex/internal/figdesc"
	"github.com/sarielhp/relatex/internal/judgefile"
)

// Run the page's Edit and Save edit actions with just the DOM and fetch operations they need.
const editScript = `
const elements = {};
const listeners = {};
function element(tagName) {
  return {tagName, matches() { return this.tagName === "textarea"; }, set id(id) { elements[id] = this; }, append() {}, replaceChildren() {}, setAttribute() {}, focus() { document.activeElement = this; }};
}
const document = {
  createElement: element,
  getElementById: id => elements[id] ||= element(),
  addEventListener(name, fn) { listeners[name] = fn; }
};
const fetch = async (path, options) => {
  if (path === "/answer") process.stdout.write(options.body);
  return {ok: true, text: async () => process.env.RELATEX_REVIEW_STATE};
};
`

func TestPageSaveEditUsesTheWholeProposal(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed to run the review page's JavaScript")
	}
	const alt = "A plot of flux against energy."
	const long = "Five red dots rise. The axis runs 1 to 100."
	const details = "More draft details."
	for _, tc := range []struct {
		name, proposal              string
		wantAlt, wantLong, wantMore string
	}{
		{"pruned", "proposed_level = \"without disputed sentences\"\nproposed_alt = " + fmt.Sprintf("%q\n", alt), alt, "", ""},
		{"one sentence", "proposed_level = \"one sentence\"\nproposed_alt = \"A plot of the source flux.\"\n", "A plot of the source flux.", "", ""},
		{"figure number", "proposed_level = \"figure number only\"\nproposed_alt = \"Figure 8; see its caption.\"\n", "Figure 8; see its caption.", "", ""},
		{"level only", "proposed_level = \"corrected\"\n", "", "", ""},
		{"empty ladder part", "proposed_level = \"corrected\"\nproposed_details = \"\"\n", "", "", ""},
		{"empty legacy part", "proposed_details = \"\"\n", alt, long, details},
		{"legacy long only", "proposed_long = \"Four dots.\"\n", alt, "Four dots.", details},
		{"no proposal", "", alt, long, details},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			paper := Paper{Root: "../../..", Name: "p", Dir: dir, Output: dir, Doc: reviewDocument(t, dir, []string{"plot"})}
			sha := reviewSpan(paper.Doc, "plot")["asset"]
			write(t, filepath.Join(paper.Dir, figdesc.FileName), fmt.Sprintf(
				"[figs.plot]\nsha256 = %q\nview = \"whole\"\nprovenance = \"model\"\nalt = %q\nlong = %q\ndetails = %q\n", sha, alt, long, details))
			write(t, filepath.Join(paper.Dir, judgefile.FileName), fmt.Sprintf(
				"[figs.plot]\nsha256 = %q\ntext_sha256 = %q\nverdict = \"revise\"\n%s", sha, judgefile.TextSHA(alt, long, details), tc.proposal))
			server, err := NewServer(open(t, paper), 4321)
			if err != nil {
				t.Fatal(err)
			}
			body := runPage(t, server.Handler(), node, strings.Repeat("act('edit'); ", 2))
			var answer Answer
			if err = json.Unmarshal(body, &answer); err != nil {
				t.Fatalf("decode Save edit payload %q: %v", body, err)
			}
			if answer.Action != ActionEdit || answer.Alt != tc.wantAlt || answer.Long != tc.wantLong || answer.Details != tc.wantMore {
				t.Fatalf("Save edit payload = %s, want alt %q, long %q, details %q", body, tc.wantAlt, tc.wantLong, tc.wantMore)
			}
			if tc.wantAlt == "" {
				return
			}
			savePageEdit(t, server, body)
			sidecar, err := figdesc.Read(filepath.Join(paper.Dir, figdesc.FileName))
			if err != nil {
				t.Fatal(err)
			}
			entry := sidecar.Entries["plot"]
			if entry.Provenance != figdesc.Author || entry.Alt != tc.wantAlt || entry.Long != tc.wantLong || entry.Details != tc.wantMore {
				t.Errorf("adopted description %+v, want %+v as author text", entry, answer)
			}
		})
	}
}

func TestReviewShortcutsAndFocus(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node is needed to run the review page's JavaScript")
	}
	server, err := NewServer(open(t, fixture(t, 4)), 4321)
	if err != nil {
		t.Fatal(err)
	}
	const actions = `
const assert = require("node:assert/strict");
function key(key, flags = {}) {
  listeners.keydown({key, target: document.activeElement || element("body"), preventDefault() {}, ...flags});
}
key("a"); key("j");
assert.equal(at, 0);
elements.shortcuts.checked = true;
key("a", {ctrlKey:true}); key("a", {repeat:true}); key("a", {isComposing:true});
key("j"); assert.equal(at, 1); assert.equal(document.activeElement.tagName, "h2");
key("k"); key("e");
assert.equal(document.activeElement, elements["edit-alt"]);
key("j"); key("a"); key("e");
assert.equal(at, 0); assert.ok(editing);
key("Escape");
assert.equal(document.activeElement, elements.edit); assert.ok(!editing);
cards[0].needs_text = true;
key("a");
cards[0].needs_text = false;
cards[0].unverified = true;
key("a"); key("e"); key("r");
assert.ok(!editing);
`
	if body := runPage(t, server.Handler(), node, actions); len(body) != 0 {
		t.Fatalf("unexpected answer: %s", body)
	}
}

func runPage(t *testing.T, handler http.Handler, node, actions string) []byte {
	t.Helper()
	request := func(path string) string {
		r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:4321"+path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != http.StatusOK {
			t.Fatalf("GET %s returned %d: %s", path, w.Code, w.Body)
		}
		return w.Body.String()
	}
	_, rest, _ := strings.Cut(request("/"), "<script>")
	script, _, _ := strings.Cut(rest, "</script>")
	cmd := exec.CommandContext(t.Context(), node, "-")
	cmd.Stdin = strings.NewReader(editScript + script + "\nsetImmediate(() => { " + actions + "});\n")
	cmd.Env = append(cmd.Environ(), "RELATEX_REVIEW_STATE="+request("/state"))
	body, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("run review page: %v\n%s", err, body)
	}
	return body
}

func savePageEdit(t *testing.T, server *Server, body []byte) {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:4321/answer", strings.NewReader(string(body)))
	r.Header.Set(TokenHeader, server.token)
	w := httptest.NewRecorder()
	server.Handler().ServeHTTP(w, r)
	if w.Code != http.StatusOK {
		t.Fatalf("save edit returned %d: %s", w.Code, w.Body)
	}
}
