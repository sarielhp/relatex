package figdesc

import (
	"os"
	"path/filepath"
	"testing"
)

// A changed line keeps the comment behind it: a setting, a multi-line one, one that goes, and a header.
func TestTableEditsKeepTrailingComments(t *testing.T) {
	file, err := OpenTables("[a.one] # the first  \nx = \"1\"  # why \"1\"\ny = \"\"\"\nl#1\nl2\"\"\" # two lines\nz = \"3\" # kept alone\nw = \"4\"\n", "")
	if err != nil {
		t.Fatal(err)
	}
	for _, edit := range []func() error{
		func() error { return file.Set(0, "x", "5 # 6") },
		func() error { return file.Set(0, "y", "7") },
		func() error { return file.Unset(0, "z") },
		func() error { return file.Unset(0, "w") },
		func() error { return file.Rename(0, "a", "two words") },
	} {
		if err := edit(); err != nil {
			t.Fatal(err)
		}
	}
	const want = "[a.\"two words\"] # the first\nx = \"5 # 6\"  # why \"1\"\ny = \"7\" # two lines\n# kept alone\n"
	if got := string(file.Bytes()); got != want {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

// Accepting a draft keeps the comments behind its provenance and an earlier review date, in either order.
func TestAcceptKeepsTrailingComments(t *testing.T) {
	const provenance, reviewed = "provenance = \"model\"  # by Bo\n", "reviewed = \"2026-01-01\" # ask Ada\n"
	for _, order := range []string{provenance + reviewed, reviewed + provenance} {
		sidecar, err := Parse("[figs.a]\n" + order + "alt = \"A square.\" # short\n")
		if err != nil {
			t.Fatal(err)
		}
		if accepted, err := sidecar.Accept("a", "2026-12-21"); err != nil || !accepted {
			t.Fatalf("accepted %v err %v", accepted, err)
		}
		const want = "[figs.a]\nprovenance = \"reviewed\"  # by Bo\nreviewed = \"2026-12-21\" # ask Ada\nalt = \"A square.\" # short\n"
		if got := string(sidecar.Bytes()); got != want {
			t.Errorf("got %q\nwant %q", got, want)
		}
	}
}

// A sidecar can be saved again and again, but never over someone else's change.
func TestWriteRefusesAFileChangedSinceTheLastWrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "alt.toml")
	sidecar, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"a", "b"} {
		if err := sidecar.PutDraft(Entry{Key: key, Alt: "A square."}); err != nil {
			t.Fatal(err)
		}
		if err := sidecar.Write(); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(path, []byte("# mine\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := sidecar.Write(); err == nil {
		t.Error("the author's change was overwritten")
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "# mine\n" {
		t.Errorf("the file holds %q, %v", data, err)
	}
}
