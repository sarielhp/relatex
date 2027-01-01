package collectbundle

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSameAsReadsAFileWhoseTimesDoNotDecide(t *testing.T) {
	path := filepath.Join(t.TempDir(), "refs.bib")
	mustWrite(t, path, "old")
	stamp, regular := StampFile("refs.bib", path)
	if !regular {
		t.Fatal("no stamp")
	}
	stamp.SHA256, _, _ = fileSHA256(path)
	fresh, later := stamp.Modified, stamp.Modified+int64(time.Hour)
	if !stamp.SameAs(path, fresh) || !stamp.SameAs(path, later) {
		t.Fatal("an unchanged file differs")
	}
	// Written again within the clock's tick, or with its time put back: the size and the time are the same.
	mustWrite(t, path, "new")
	if err := os.Chtimes(path, time.Unix(0, stamp.Modified), time.Unix(0, stamp.Modified)); err != nil {
		t.Fatal(err)
	}
	if stamp.SameAs(path, fresh) || stamp.SameAs(path, later) {
		t.Fatal("other bytes of the same size and time pass")
	}
	mustWrite(t, path, "old")
	if !stamp.SameAs(path, later) {
		t.Fatal("the same bytes written again differ")
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if stamp.SameAs(path, later) {
		t.Fatal("a removed file passes")
	}
}
