package glyphnames

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
)

// raceTable is one reviewed table: plain, ligature and figure names, a malformed row, a name with
// a surrogate (which spells nothing) and a reviewed name scoped to a font through an alias.
const raceTable = `# reviewed names
A	U+0041	0041	A
f_i	U+0066 U+0069	0066 0069	
zero	U+0030	0030	
broken
bad	U+0043	D800	
font:MyFont	myfont		F
tfm:MyFont/A	0041		S
`

func writeRaceTable(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "glyph-names.tsv")
	if err := os.WriteFile(path, []byte(raceTable), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestConcurrentSpell shares one table between readers while other goroutines load it again:
// the maps are built per Load and only read afterwards.
func TestConcurrentSpell(t *testing.T) {
	path := writeRaceTable(t)
	table := Load(path)
	if table.Spell("f_i") != "fi" || table.SpellIn("MyFont", "A") != "A" || !table.Readable("A") {
		t.Fatalf("table = %+v", table)
	}
	want := map[string]string{"A": "A", "f_i": "fi", "zero": "0", "uni0042": "B", "u1D45D": "\U0001D45D"}
	var wait sync.WaitGroup
	for range 8 {
		wait.Go(func() {
			for range 30 {
				for name, spelled := range want {
					if got := table.Spell(name); got != spelled {
						t.Errorf("Spell(%q) = %q, want %q", name, got, spelled)
						return
					}
				}
				if table.SpellIn("MYFONT", "A") != "A" {
					t.Errorf("SpellIn on a differently cased font = %q", table.SpellIn("MYFONT", "A"))
					return
				}
				if table.Readable("f_i") || !table.Readable("A") {
					t.Error("Readable is wrong for a ligature or an Adobe name")
					return
				}
				again := Load(path)
				if again.Spell("f_i") != "fi" || again.SpellIn("MyFont", "A") != "A" {
					t.Error("a second Load spells differently")
					return
				}
				if UTF16Hex("A") != "0041" || UTF16Hex("\U0001F600") != "D83DDE00" {
					t.Errorf("UTF16Hex = %q, %q", UTF16Hex("A"), UTF16Hex("\U0001F600"))
					return
				}
			}
		})
	}
	wait.Wait()
}

// TestGlyphNamesMalformedInputs: a missing table and malformed rows spell nothing, and invalid
// code points are refused instead of being written into a map.
func TestGlyphNamesMalformedInputs(t *testing.T) {
	empty := Load(filepath.Join(t.TempDir(), "missing.tsv"))
	if empty.Spell("A") != "" || empty.Readable("A") || empty.SpellIn("MyFont", "A") != "" {
		t.Error("a missing table spelled a name")
	}
	table := Load(writeRaceTable(t))
	for _, name := range []string{"", "not-a-glyph", "unknown.alt", "bad"} {
		if got := table.Spell(name); got != "" {
			t.Errorf("Spell(%q) = %q, want nothing", name, got)
		}
	}
	codes := []struct {
		name  string
		codes []string
		want  string
	}{
		{"control", []string{"7F"}, ""},
		{"surrogate", []string{"D800"}, ""},
		{"private", []string{"E000"}, ""},
		{"beyond", []string{"110000"}, ""},
		{"not hex", []string{"zz"}, ""},
		{"pair", []string{"0041", "0042"}, "AB"},
	}
	for _, test := range codes {
		if got := SpellCodes(test.codes); got != test.want {
			t.Errorf("%s: SpellCodes(%v) = %q, want %q", test.name, test.codes, got, test.want)
		}
	}
	names := []struct{ name, want string }{
		{"uni00410042", "AB"}, {"uni004", ""}, {"uniD800", ""},
		{"u1D45D", "\U0001D45D"}, {"u1234567", ""}, {"uD800", ""}, {"u12", ""}, {"x", ""},
	}
	for _, test := range names {
		if got := CodeName(test.name); got != test.want {
			t.Errorf("CodeName(%q) = %q, want %q", test.name, got, test.want)
		}
	}
	if UTF16Hex("") != "" {
		t.Errorf("UTF16Hex of nothing = %q", UTF16Hex(""))
	}
}
