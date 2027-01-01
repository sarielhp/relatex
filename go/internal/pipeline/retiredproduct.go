package pipeline

import (
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/command"
)

// retireSynctex retires the SyncTeX file beside a paper whose PDF was before and is another now. job: the products' path without extension.
func (o productOwnership) retireSynctex(job string, before any, made map[string]any, record string) {
	if made[filepath.Base(job)+".pdf"] != before {
		o.retire(job+".synctex.gz", made, record)
	}
}

// retire takes away a product that an earlier build put beside the paper and this one did not make: the SyncTeX file of the PDF before is
// wrong for the new one (rlx --no-synctex). Only the very file relatex wrote goes; one of another program stays.
func (o productOwnership) retire(destination string, made map[string]any, record string) {
	name := filepath.Base(destination)
	if made[name] != nil || o[name] == nil {
		return
	}
	// The author's link stays, as the next build writes through it.
	paths := publicationPaths(destination)
	file := paths[len(paths)-1]
	if !regular(file) || !o.matches(name, command.FileDigest(file)) || os.Remove(file) != nil {
		return
	}
	delete(o, name)
	o.save(record)
}
