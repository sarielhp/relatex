package engine

import (
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// attemptLimit bounds all the LaTeX passes of a conversion, and passLimit one of them: a pass over a book of 850 pages that tags its own
// PDF takes three minutes in LuaLaTeX alone, and twice that with the collector (books/0008).
const (
	attemptLimit = time.Hour
	passLimit    = 20 * time.Minute
)

// outOfTime stops a conversion whose LaTeX pass did not end in time, and names what may make one slow: the document's own tagging.
func (p *Probe) outOfTime(b build, stage Stage, pass int, limit time.Duration) {
	if !stage.Timeout {
		return
	}
	log := fmt.Sprintf("pass-%d.log", pass)
	message := fmt.Sprintf("LaTeX pass %d did not end within %d minutes and was stopped; see %s", pass, int(limit.Round(time.Minute).Minutes()), log)
	// The pass's log is what TeX prints on the terminal: the files it opens. LaTeX loads tagpdf for \DocumentMetadata, with the tagging off, too.
	if !p.options.TagOff && strings.Contains(readLog(filepath.Join(b.output, log)), "tagpdf") {
		message += ". A document that tags its own PDF (\\DocumentMetadata{tagging=on}) takes several times longer, and relatex does not need its tags: " +
			"try --tag-off"
	}
	fail("%s", message)
}
