package cli

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/sarielhp/relatex/internal/collectbundle"
	"github.com/sarielhp/relatex/internal/lockfile"
	"github.com/sarielhp/relatex/internal/ojson"
	"github.com/sarielhp/relatex/internal/pipeline"
)

// Another conversion that puts its own bundle in the place each time does not keep this one going for ever.
func TestAcquireEndsInADirectoryOfItsOwn(t *testing.T) {
	work, shared := t.TempDir(), filepath.Join(t.TempDir(), "bundle")
	made := []string{}
	request := collection{options: pipeline.Options{Work: work}, directory: shared}
	request.make = func(r collection) (*collectbundle.Bundle, ojson.Object, error) {
		made = append(made, r.directory)
		return &collectbundle.Bundle{Dir: r.directory}, nil, nil // never the one that stands there
	}
	result, err := request.acquire()
	if err != nil || len(made) != 3 || made[1] != shared || filepath.Dir(made[2]) != work {
		t.Fatalf("made in %q: %v", made, err)
	}
	result.release()
	if _, err := os.Stat(made[2]); !os.IsNotExist(err) {
		t.Error("the bundle of its own stays")
	}
}

func TestAFailureWhileTheKeptBundleIsLookedAtFreesIt(t *testing.T) {
	shared := filepath.Join(t.TempDir(), "bundle")
	request := collection{options: pipeline.Options{Root: filepath.Join(t.TempDir(), "none")}, directory: shared, reuse: true}
	request.make = func(collection) (*collectbundle.Bundle, ojson.Object, error) { return nil, nil, errors.New("not made") }
	func() {
		defer func() { _ = recover() }()
		_, _ = request.acquire()
	}()
	file, err := os.OpenFile(filepath.Join(filepath.Dir(shared), ".bundle.lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }()
	if free, err := lockfile.TryLock(file); err != nil || !free {
		t.Errorf("the lock is still held: %v", err)
	}
}
