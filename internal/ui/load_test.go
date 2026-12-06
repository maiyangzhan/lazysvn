package ui

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/maiyangzhan/lazysvn/internal/svn"
)

func TestFilesOpenAndRefreshIndependentlyOfLog(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$2" in
  status)
    file=initial.txt
    if [ -f changed ]; then file=changed.txt; fi
    printf '<status><target><entry path="%s"><wc-status item="modified"/></entry></target></status>\n' "$file" ;;
  log)
    while [ ! -f release-log ]; do sleep 0.01; done
    if [ ! -f online ]; then
      printf '%s\n' 'repository unavailable' >&2
      exit 1
    fi
    revision=2
    if [ "$7" = "1:0" ]; then
      printf '%s\n' page >> page-started
      while [ ! -f release-page ]; do sleep 0.01; done
      revision=1
    elif [ "$9" = "changed.txt" ]; then
      revision=3
    fi
    printf '<log><logentry revision="%s"><date>2026-12-06T00:00:00.000000Z</date></logentry></log>\n' "$revision" ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "svn"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

	app := NewApp(svn.New(dir), 50)
	app.files.OnSelect = nil
	screen := tcell.NewSimulationScreen("UTF-8")
	app.app.SetScreen(screen)
	type frame struct {
		path     string
		logState logState
		revision int64
	}
	frames := make(chan frame, 16)
	app.app.SetAfterDrawFunc(func(tcell.Screen) {
		if file := app.files.SelectedEntry(); file != nil {
			f := frame{file.Path, app.log.state, app.log.OldestRevision()}
			select {
			case frames <- f:
			default:
			}
		}
	})
	done := make(chan struct{})
	var runErr error
	go func() {
		runErr = app.Run()
		close(done)
	}()
	t.Cleanup(func() {
		app.app.Stop()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("TUI did not stop")
		}
	})
	wait := func(want frame) {
		t.Helper()
		timeout := time.NewTimer(3 * time.Second)
		defer timeout.Stop()
		var last frame
		for {
			select {
			case last = <-frames:
				if last == want {
					return
				}
			case <-done:
				t.Fatalf("TUI stopped before showing %+v: %v", want, runErr)
			case <-timeout.C:
				t.Fatalf("TUI did not show %+v; last frame: %+v", want, last)
			}
		}
	}
	touch := func(name string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	wait(frame{"initial.txt", logLoading, 0})
	touch("changed")
	screen.InjectKey(tcell.KeyRune, 'R', tcell.ModNone)
	wait(frame{"changed.txt", logLoading, 0})
	touch("release-log")
	wait(frame{"changed.txt", logUnavailable, 0})

	touch("online")
	screen.InjectKey(tcell.KeyRune, 'R', tcell.ModNone)
	wait(frame{"changed.txt", logReady, 2})

	screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	screen.InjectKey(tcell.KeyRune, 'M', tcell.ModNone)
	screen.InjectKey(tcell.KeyRune, 'M', tcell.ModNone)
	pageStarted := filepath.Join(dir, "page-started")
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(pageStarted); err == nil {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	screen.InjectKey(tcell.KeyBacktab, 0, tcell.ModNone)
	screen.InjectKey(tcell.KeyRune, 'L', tcell.ModNone)
	wait(frame{"changed.txt", logReady, 3})
	touch("release-page")
	requests, err := os.ReadFile(pageStarted)
	if err != nil || string(requests) != "page\n" {
		t.Fatalf("pagination requests = %q (%v), want exactly one", requests, err)
	}
}

func TestCachedPreviewCancelsPreviousDiff(t *testing.T) {
	app := NewApp(svn.New(t.TempDir()), 50)
	defer app.stopPreview()
	started := make(chan struct{})
	cancelled := make(chan struct{})
	app.loadPreview(previewTarget{}, func(ctx context.Context) (string, error) {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return "", ctx.Err()
	}, func(string) {
		t.Error("obsolete diff was cached")
	})

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("previous diff did not start")
	}
	app.diffs.setFile("cached.txt", "cached diff")
	app.files.OnSelect(svn.FileEntry{Path: "cached.txt"})
	select {
	case <-cancelled:
	case <-time.After(2 * time.Second):
		t.Fatal("previous diff kept running")
	}
	if got := app.preview.rawText; got != "cached diff" {
		t.Errorf("preview = %q, want cached diff", got)
	}
}
