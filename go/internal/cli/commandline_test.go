package cli

import (
	"io"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/ojson"
)

// commandResult runs a command line as the program does and returns the report its command made;
// a failure or a usage error is a panic, as inside the program.
func commandResult(arguments ...string) ojson.Object {
	root, _ := filepath.Abs("../../..")
	current := newSession(root, io.Discard, io.Discard)
	if err := current.app().Execute(arguments); err != nil {
		panic(err)
	}
	return current.result
}
