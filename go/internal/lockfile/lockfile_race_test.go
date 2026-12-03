package lockfile

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
)

func TestConcurrentLockSerializes(t *testing.T) {
	path := filepath.Join(t.TempDir(), "shared.lock")
	const workers, rounds = 8, 20
	var counter atomic.Int64
	var inside atomic.Int32
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			file, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
			if err != nil {
				t.Errorf("OpenFile: %v", err)
				return
			}
			defer func() { _ = file.Close() }()
			for range rounds {
				if err := Lock(file); err != nil {
					t.Errorf("Lock: %v", err)
					return
				}
				if held := inside.Add(1); held != 1 {
					t.Errorf("%d holders inside the critical section", held)
				}
				inside.Add(-1)
				if err := Unlock(file); err != nil {
					t.Errorf("Unlock: %v", err)
					return
				}
				counter.Add(1)
			}
		})
	}
	wait.Wait()
	if got, want := counter.Load(), int64(workers*rounds); got != want {
		t.Fatalf("critical sections = %d, want %d", got, want)
	}
	fresh, err := os.OpenFile(path, os.O_RDWR, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = fresh.Close() }()
	if held, err := TryLock(fresh); err != nil || !held {
		t.Fatalf("TryLock of the free lock = %t, %v", held, err)
	}
}
