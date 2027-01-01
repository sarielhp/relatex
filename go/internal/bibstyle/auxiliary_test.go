package bibstyle

import (
	"os"
	"path/filepath"
	"testing"
)

// A bibliography in a file read by \include is written to that file's own auxiliary file, which JOB.aux names.
func TestTheRequestOfAnIncludedFile(t *testing.T) {
	output := t.TempDir()
	if err := os.MkdirAll(filepath.Join(output, "parts"), 0o700); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"paper.aux":            "\\relax \n\\citation{k}\n\\@input{parts/references.aux}\n\\@input{absent.aux}\n\\@input{../secret.aux}\n\\gdef \\x{1}\n",
		"parts/references.aux": "\\relax \n\\bibstyle{plain}\n\\bibdata{refs}\n",
	} {
		if err := os.WriteFile(filepath.Join(output, filepath.FromSlash(name)), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := "\\relax \n\\citation{k}\n\\relax \n\\bibstyle{plain}\n\\bibdata{refs}\n\\@input{absent.aux}\n\\@input{../secret.aux}\n\\gdef \\x{1}\n"
	if got := Auxiliary(output, "paper"); got != want {
		t.Errorf("got %q", got)
	}
	if got := ReadRequest(output, "paper"); got.Processor != BibTeX || len(got.Databases) != 1 || got.Databases[0] != "refs" {
		t.Errorf("request %+v", got)
	}
	if got := Auxiliary(output, "none"); got != "" {
		t.Errorf("no file gives %q", got)
	}
}
