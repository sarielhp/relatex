package alttext

import (
	"fmt"
	"io/fs"
	"os"
	"strings"

	"github.com/sarielhp/relatex/internal/canonjson"
)

// pageGenerator marks the pages relatex alt writes for the author, so that a later one replaces only these.
const pageGenerator = `<meta name="generator" content="relatex alt">`

const (
	reviewTitle   = "Figure descriptions to review"
	meaningsTitle = "Figure descriptions and math meanings to review"
	rankingTitle  = "Figure description priorities"
)

// WritePage writes a review page or a ranking. The paper's directory is the author's, so a file there that is not
// such a page, or a symbolic link to one, is refused.
func WritePage(path, content string) error {
	info, err := os.Lstat(path)
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return err
	case !info.Mode().IsRegular() || !writtenPage(path):
		return fmt.Errorf("%s exists and relatex did not write it (%w); move it away", path, fs.ErrExist)
	}
	return canonjson.WriteAtomic(path, []byte(content))
}

// writtenPage is whether a file is one of the pages, or one of an earlier relatex, which had only their titles.
func writtenPage(path string) bool {
	data, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	head, _, _ := strings.Cut(string(data), "<style>")
	if strings.Contains(head, pageGenerator) {
		return true
	}
	for _, title := range []string{reviewTitle, meaningsTitle, rankingTitle} {
		if strings.HasSuffix(head, "<title>"+title+"</title>") {
			return true
		}
	}
	return false
}
