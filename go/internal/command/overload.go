package command

import (
	"os"
	"path/filepath"

	"github.com/sarielhp/relatex/internal/overload"
)

// The overload stop (internal/overload) kills what this package started and notes itself in the cache root.
func init() {
	overload.SetHooks(overload.Hooks{Freeze: freeze, Kill: killAtOnce,
		LogPath: func() string { return filepath.Join(CacheRoot(), "overload.log") }})
	overload.EnableInTests()
}

// freeze suspends every program relatex started, at any depth. A suspended program's stage waits, so none
// takes a missing output for a result meanwhile.
func freeze() { suspendEach(descendants(os.Getpid())) }

// killAtOnce is KillTree without waiting for the programs to be gone: relatex exits right after, before
// a stage could take a killed program's missing output for a result.
func killAtOnce() {
	tree := descendants(os.Getpid())
	KillRunning()
	killEach(tree)
}
