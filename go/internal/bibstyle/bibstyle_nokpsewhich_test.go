package bibstyle

import (
	"path/filepath"
	"testing"
)

func TestFindWithoutKpsewhich(t *testing.T) {
	root := t.TempDir()
	library := filepath.Join(root, Library, "house.typ")
	write(t, library, "library\n")

	t.Run("document directory", func(t *testing.T) {
		document := t.TempDir()
		write(t, filepath.Join(document, "house.typ"), "document\n")
		search := Search{Directory: document, Root: root}
		style, _, found := search.Find([]string{"house"})
		if !found || style.Origin != OriginPath || style.Path != filepath.Join(document, "house.typ") {
			t.Errorf("document directory: %+v (found %v)", style, found)
		}
	})

	t.Run("BSTINPUTS", func(t *testing.T) {
		caller := t.TempDir()
		write(t, filepath.Join(caller, "house.typ"), "caller\n")
		search := Search{Directory: t.TempDir(), Root: root, BstInputs: caller + ":"}
		style, _, found := search.Find([]string{"house"})
		if !found || style.Origin != OriginPath || style.Path != filepath.Join(caller, "house.typ") {
			t.Errorf("BSTINPUTS: %+v (found %v)", style, found)
		}
	})

	t.Run("library", func(t *testing.T) {
		search := Search{Directory: t.TempDir(), Root: root}
		style, _, found := search.Find([]string{"house"})
		if !found || style.Origin != OriginLibrary || style.Path != library {
			t.Errorf("library: %+v (found %v)", style, found)
		}
	})

	t.Run("missing", func(t *testing.T) {
		search := Search{Directory: t.TempDir(), Root: root}
		if _, _, found := search.Find([]string{"absent"}); found {
			t.Error("absent style was found")
		}
	})
}
