package papersource

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/diagnostics"
	"github.com/sarielhp/relatex/internal/frontpage"
	"github.com/sarielhp/relatex/internal/paperdoc"
)

func noticeRecords() []map[string]any {
	row := func(char string, position int64) map[string]any {
		return map[string]any{"code": "excluded_page_decoration", "char": char, "text": char, "candidate": int64(1),
			"position": position, "page": int64(1), "source": "acmart-copyright"}
	}
	return []map[string]any{{"kind": "candidate", "candidate": int64(1), "text": "ab", "glyphs": int64(2)}, row("a", 1), row("b", 2)}
}

func noticeStream() *StreamInspection {
	return &StreamInspection{records: noticeRecords()}
}

func TestFailedFrontMatterKeepsPageDecorations(t *testing.T) {
	document := &paperdoc.Document{Identity: paperdoc.Identity{InputSHA256: "abc"}, Nodes: map[string]*paperdoc.Node{}}
	if err := keepPageDecorations(noticeRecords(), document); err != nil {
		t.Fatal(err)
	}
	docMap := document.Map()
	rows, ok := docMap["page_decorations"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("page_decorations %v", docMap["page_decorations"])
	}
	if _, has := docMap["frontmatter"]; has {
		t.Error("front matter came back")
	}
	if got := frontpage.DecorationRecords(docMap); len(got) != 1 {
		t.Errorf("accessor %v", got)
	}
}

func TestNoDecorationRowsStoreNothing(t *testing.T) {
	document := &paperdoc.Document{Identity: paperdoc.Identity{InputSHA256: "abc"}, Nodes: map[string]*paperdoc.Node{}}
	if err := keepPageDecorations(nil, document); err != nil {
		t.Fatal(err)
	}
	if _, has := document.Map()["page_decorations"]; has {
		t.Error("an empty list was stored")
	}
}

func TestUnreadableDecorationsStoreNothing(t *testing.T) {
	document := &paperdoc.Document{Identity: paperdoc.Identity{InputSHA256: "abc"}, Nodes: map[string]*paperdoc.Node{}}
	if err := keepPageDecorations(noticeRecords()[:2], document); err == nil {
		t.Fatal("expected incomplete decoration evidence to be refused")
	}
	if _, has := document.Map()["page_decorations"]; has {
		t.Error("decorations that do not validate were stored")
	}
}

// A source that declares no front matter at all (no \title the reader knows) still keeps its
// page headers and footers as page_decorations, and declares that its front matter is untyped.
func TestUndeclaredFrontMatterKeepsPageDecorations(t *testing.T) {
	directory := t.TempDir()
	source := "\\documentclass{article}\n\\begin{document}\nText.\n\\end{document}\n"
	if err := os.MkdirAll(filepath.Join(directory, "input", "files"), 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(directory, "input", "files", "main.tex")
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	directory, _ = filepath.EvalSymlinks(directory)
	sum := sha256.Sum256([]byte(source))
	collected := diagnostics.New(map[string]any{"codes": map[string]any{"frontmatter.unsupported": map[string]any{"level": "alert"}}}, nil, false)
	s := &Source{directory: directory, main: "main.tex", manifest: map[string]string{"input/files/main.tex": hex.EncodeToString(sum[:])},
		diagnostics: collected}
	document := &paperdoc.Document{Identity: paperdoc.Identity{InputSHA256: hex.EncodeToString(sum[:])}, Nodes: map[string]*paperdoc.Node{}}
	if err := s.projectFrontmatter(noticeStream(), document); err != nil {
		t.Fatal(err)
	}
	docMap := document.Map()
	if _, has := docMap["frontmatter"]; has {
		t.Fatal("front matter typed from an undeclared source")
	}
	if rows, ok := docMap["page_decorations"].([]any); !ok || len(rows) != 1 {
		t.Errorf("page_decorations %v", docMap["page_decorations"])
	}
	entries := collected.Entries()
	if len(entries) != 1 || entries[0].(map[string]any)["code"] != "frontmatter.unsupported" {
		t.Errorf("diagnostics %v, want one frontmatter.unsupported", entries)
	}
}

// Role marks that type no title or no author and name nothing unobserved pass an empty reason: the untyped front
// matter is still declared, with a reason of its own (never an empty "()").
func TestUntypedFrontMatterWithEmptyReasonIsDeclared(t *testing.T) {
	document := &paperdoc.Document{Identity: paperdoc.Identity{InputSHA256: "abc"}, Nodes: map[string]*paperdoc.Node{}}
	collected := diagnostics.New(map[string]any{"codes": map[string]any{"frontmatter.unsupported": map[string]any{"level": "alert"}}}, nil, false)
	s := &Source{diagnostics: collected}
	s.untypedFrontmatter(noticeStream(), document, "")
	entries := collected.Entries()
	if len(entries) != 1 {
		t.Fatalf("diagnostics %v, want the untyped front matter's one", entries)
	}
	message, _ := entries[0].(map[string]any)["message"].(string)
	if want := "title, authors and abstract stay untyped body text (the role marks typed no title or no author)"; message != want {
		t.Errorf("diagnostic message %q, want %q", message, want)
	}
	if rows, ok := document.Map()["page_decorations"].([]any); !ok || len(rows) != 1 {
		t.Errorf("page_decorations %v", document.Map()["page_decorations"])
	}
}

// An untyped front matter with no diagnostics collector keeps its decorations and adds no diagnostic (no panic).
func TestUntypedFrontMatterWithoutDiagnostics(t *testing.T) {
	document := &paperdoc.Document{Identity: paperdoc.Identity{InputSHA256: "abc"}, Nodes: map[string]*paperdoc.Node{}}
	s := &Source{}
	s.untypedFrontmatter(noticeStream(), document, "no role marks")
	if rows, ok := document.Map()["page_decorations"].([]any); !ok || len(rows) != 1 {
		t.Errorf("page_decorations %v", document.Map()["page_decorations"])
	}
}

func TestBackgroundDecorationsAreKeptAsPageDecorations(t *testing.T) {
	records := []map[string]any{
		{"kind": "candidate", "candidate": int64(2), "text": "Notice", "glyphs": int64(6)},
	}
	for index, ch := range []string{"N", "o", "t", "i", "c", "e"} {
		records = append(records, map[string]any{
			"code": "excluded_page_decoration", "char": int64(ch[0]), "text": ch,
			"candidate": int64(2), "position": int64(index + 1), "page": int64(1), "source": "background",
		})
	}
	document := &paperdoc.Document{Identity: paperdoc.Identity{InputSHA256: "abc"}, Nodes: map[string]*paperdoc.Node{}}
	if err := keepPageDecorations(records, document); err != nil {
		t.Fatal(err)
	}
	rows, ok := document.Map()["page_decorations"].([]any)
	if !ok || len(rows) != 1 {
		t.Fatalf("page_decorations %v", document.Map()["page_decorations"])
	}
	row := rows[0].(map[string]any)
	if row["source"] != "background" || row["text"] != "Notice" {
		t.Fatalf("row %v", row)
	}
}
