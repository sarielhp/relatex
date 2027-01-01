package collectbundle

import (
	"path/filepath"
	"testing"
)

// The main file may lie in a folder of the paper (decision 093): LaTeX then runs there, in an attempt that may be
// an earlier one than the probe sealed now, and every input still names its file in the paper.
func TestDependenciesOfAMainFileInAFolder(t *testing.T) {
	root := t.TempDir()
	paper, earlier, sealed := filepath.Join(root, "paper"), filepath.Join(root, "attempt", "probe"), filepath.Join(root, "sealed", "probe")
	copied := filepath.Join(earlier, "external", "working")
	mustWrite(t, filepath.Join(paper, "sub", "main.tex"), "main")
	mustWrite(t, filepath.Join(paper, "main.tex"), "another file of the name")
	mustWrite(t, filepath.Join(paper, "shared.tex"), "shared")
	mustWrite(t, filepath.Join(earlier, "external", "output", "inject.tex"), "inject")
	recorder := filepath.Join(sealed, "external", "output", "main.fls")
	mustWrite(t, recorder, "PWD "+filepath.Join(copied, "sub")+"\nINPUT main.tex\nINPUT ../shared.tex\nINPUT "+
		filepath.Join(earlier, "external", "output", "inject.tex")+"\n")

	dependencies, err := HashFLSDependencies([]string{recorder}, FLSHashOptions{ProjectRoot: paper,
		WorkingDir: filepath.Join(sealed, "external", "working"), ProbeRoot: sealed, IncludeExternal: true})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(paper, "shared.tex"), filepath.Join(paper, "sub", "main.tex")}
	if len(dependencies) != 2 || dependencies[0].Path != want[0] || dependencies[1].Path != want[1] {
		t.Fatalf("dependencies = %v, want %v", dependencies, want)
	}
}
