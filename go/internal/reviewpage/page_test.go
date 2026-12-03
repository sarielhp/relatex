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
function element() {
  return {set id(id) { elements[id] = this; }, append() {}, replaceChildren() {}, setAttribute() {}};
}
const document = {
  createElement: element,
  getElementById: id => elements[id] ||= element(),
  addEventListener() {}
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
			paper := Paper{Name: "p", Dir: t.TempDir()}
			write(t, filepath.Join(paper.Dir, figdesc.FileName), fmt.Sprintf(
				"[figs.plot]\nsha256 = \"f\"\nprovenance = \"model\"\nalt = %q\nlong = %q\ndetails = %q\n", alt, long, details))
			write(t, filepath.Join(paper.Dir, judgefile.FileName), fmt.Sprintf(
				"[figs.plot]\nsha256 = \"f\"\ntext_sha256 = %q\nverdict = \"revise\"\n%s", judgefile.TextSHA(alt, long, details), tc.proposal))
			server, err := NewServer(open(t, paper), 4321)
			if err != nil {
				t.Fatal(err)
			}
			body := pageEdit(t, server.Handler(), node)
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

func pageEdit(t *testing.T, handler http.Handler, node string) []byte {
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
	cmd.Stdin = strings.NewReader(editScript + script + "\nsetImmediate(() => { " + strings.Repeat("act('edit'); ", 2) + "});\n")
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
