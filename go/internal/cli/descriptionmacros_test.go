// suite: unit
package cli

import (
	"archive/zip"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/sarielhp/relatex/internal/ojson"
)

func TestDescriptionMacrosAreNamesWithAnArgument(t *testing.T) {
	for _, test := range []struct {
		macros ojson.Object
		valid  bool
	}{
		{ojson.Object{}, true},
		{ojson.Object{{"mypicture", int64(2)}, {`\input@pic`, int64(9)}}, true},
		{ojson.Object{{"mypicture", int64(0)}}, false},
		{ojson.Object{{"mypicture", int64(10)}}, false},
		{ojson.Object{{"mypicture", "2"}}, false},
		{ojson.Object{{"my picture", int64(2)}}, false},
		{ojson.Object{{`a}\input{x`, int64(2)}}, false},
	} {
		if got := validDescriptionMacros(test.macros); got != test.valid {
			t.Errorf("%v: %v", test.macros, got)
		}
	}
}

// An archive says what its own macros mean; its other settings are not read.
func TestAnArchiveNamesItsOwnDescriptionMacros(t *testing.T) {
	path := filepath.Join(t.TempDir(), "paper.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	archive := zip.NewWriter(file)
	entry, err := archive.Create("paper/relatex/config.jsonc")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("{\n  // mine\n  \"output\": \"/elsewhere\", \"description_macros\": {\"\\\\mypicture\": 2},\n}\n")); err != nil {
		t.Fatal(err)
	}
	if archive.Close() != nil || file.Close() != nil {
		t.Fatal("the archive is not written")
	}
	settings := ojson.Object{{describerSetting, ojson.Object{{"other", int64(3)}, {`\mypicture`, int64(1)}}}}
	if got := descriptionMacros(settings, path); !slices.Equal(got, []string{"mypicture=2", "other=3"}) {
		t.Errorf("%v", got)
	}
	if got := descriptionMacros(settings, t.TempDir()); !slices.Equal(got, []string{"mypicture=1", "other=3"}) {
		t.Errorf("%v", got)
	}
}
