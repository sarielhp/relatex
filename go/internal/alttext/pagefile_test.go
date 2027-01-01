package alttext

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWritePageReplacesOnlyItsOwn(t *testing.T) {
	directory := t.TempDir()
	page := filepath.Join(directory, ReviewName)
	ranking := RankingPage(Ranking{}, nil, directory, directory, "")
	earlier := "<!DOCTYPE html>\n<html><head><title>" + rankingTitle + "</title><style></style></head></html>"
	for _, before := range []string{"", ReviewPage(nil, nil), ranking, earlier} {
		if before != "" {
			if err := os.WriteFile(page, []byte(before), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := WritePage(page, "new"); err != nil {
			t.Errorf("over %.60q: %v", before, err)
		}
		if data, _ := os.ReadFile(page); string(data) != "new" {
			t.Errorf("wrote %q", data)
		}
	}
	// "new" is no page of relatex's: it stands for the author's own file now, and so does what a link names.
	linked := filepath.Join(directory, "alt-rank.html")
	target := filepath.Join(directory, "target.html")
	if err := os.WriteFile(target, []byte(ranking), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, linked); err != nil {
		t.Skipf("no symbolic links: %v", err)
	}
	for path, content := range map[string]string{page: "new", linked: ranking} {
		if WritePage(path, "other") == nil {
			t.Errorf("%s was replaced", path)
		}
		if data, _ := os.ReadFile(path); string(data) != content {
			t.Errorf("%s holds %.60q", path, data)
		}
	}
}
