package logfile

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

func TestAppendPermissionsRotationAndConcurrency(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "cache")
	path := filepath.Join(dir, "log")

	mu.Lock()
	origPath, origMax := logPath, maxBytes
	logPath, maxBytes = path, 120
	mu.Unlock()
	t.Cleanup(func() {
		mu.Lock()
		logPath, maxBytes = origPath, origMax
		mu.Unlock()
	})

	Append("first message")

	dirInfo, err := os.Stat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if perm := dirInfo.Mode().Perm(); perm != 0o700 {
		t.Errorf("log dir perm = %o, want 700", perm)
	}
	fileInfo, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("log file perm = %o, want 600", perm)
	}

	// Pre-existing permissive file is tightened on the next Append.
	if err := os.Chmod(path, 0o644); err != nil {
		t.Fatal(err)
	}
	Append("second message")
	fileInfo, err = os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := fileInfo.Mode().Perm(); perm != 0o600 {
		t.Errorf("tightened log file perm = %o, want 600", perm)
	}

	// Exceeding maxBytes rotates to log.1 concurrently without races.
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			Append(strings.Repeat("x", 40))
		}()
	}
	wg.Wait()

	if _, err := os.Stat(path + ".1"); err != nil {
		t.Fatalf("expected rotated backup %s.1: %v", path, err)
	}
}
