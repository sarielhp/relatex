package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/sarielhp/relatex/internal/authordir"
	"github.com/sarielhp/relatex/internal/figdesc"
)

// writeReviewFile saves the decisions as the author's review file. An earlier file with decisions that are nowhere else is kept beside
// it under a name of its own: the import that follows can refuse the new one, and a review saved in a browser may not be imported yet.
func (a *app) writeReviewFile(figures []a11ySaveFigure) error {
	path := filepath.Join(a.paperDir, filepath.FromSlash(authordir.AltReview))
	content := renderReviewFile(figures, time.Now().Format("2006-01-02"))
	earlier, err := os.ReadFile(path)
	switch {
	case err == nil:
		if a.decidesMore(string(earlier), content) {
			if failure := keepBeside(path, earlier); failure != nil {
				return failure
			}
		}
	case !errors.Is(err, os.ErrNotExist):
		return err
	}
	return authordir.WriteFile(path, ".alt-review-*", []byte(content))
}

// decidesMore is whether an earlier review holds a decision that neither the new one nor the descriptions file has.
func (a *app) decidesMore(earlier, content string) bool {
	decided, err := figdesc.ReadTables(earlier)
	if err != nil {
		return true
	}
	saved, err := figdesc.ReadTables(content)
	if err != nil {
		return true
	}
	texts := map[string][3]string{}
	for _, table := range saved {
		texts[strings.Join(table.Path, "\n")] = textsOf(table)
	}
	sidecar, err := figdesc.Read(filepath.Join(a.paperDir, figdesc.FileName))
	if err != nil {
		return true
	}
	for _, table := range decided {
		if len(table.Path) == 1 && table.Path[0] == figdesc.ReviewTable {
			continue
		}
		if own, ok := texts[strings.Join(table.Path, "\n")]; ok && own == textsOf(table) {
			continue
		}
		if len(table.Path) != 2 || table.Path[0] == figdesc.MeaningTable {
			return true
		}
		entry := sidecar.Entries[table.Path[1]]
		if entry == nil || [3]string{figdesc.Normalize(entry.Alt), figdesc.Normalize(entry.Long), figdesc.Normalize(entry.Details)} != textsOf(table) {
			return true
		}
	}
	return false
}

func textsOf(table figdesc.Table) [3]string {
	return [3]string{figdesc.Normalize(table.Values["alt"]), figdesc.Normalize(table.Values["long"]), figdesc.Normalize(table.Values["details"])}
}

// mostKept is how many earlier reviews are kept beside a paper.
const mostKept = 1000

// keepBeside writes the data beside path under the first name that is free: alt-review-earlier-1.toml.
func keepBeside(path string, data []byte) error {
	for number := 1; number <= mostKept; number++ {
		file, err := os.OpenFile(filepath.Join(filepath.Dir(path), fmt.Sprintf("%s%d.toml", authordir.AltReviewKept, number)), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if errors.Is(err, os.ErrExist) {
			continue
		}
		if err != nil {
			return err
		}
		if _, err := file.Write(data); err != nil {
			_ = file.Close()
			return err
		}
		return file.Close()
	}
	return fmt.Errorf("%s: too many earlier reviews are kept beside it", path)
}
