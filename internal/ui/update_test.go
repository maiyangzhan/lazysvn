package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/maiyangzhan/lazysvn/internal/svn"
)

func TestUpdateFeedback(t *testing.T) {
	for _, tc := range []struct {
		name      string
		update    string
		want      string
		cancel    bool
		refreshes bool
	}{
		{
			name:      "conflict warning",
			update:    "printf 'C    example.txt\nUpdated to revision 2.\n'",
			want:      "1 conflict(s)",
			refreshes: true,
		},
		{
			name:   "command fails",
			update: "printf 'working copy locked\n' >&2; exit 1",
			want:   "working copy locked",
		},
		{
			name:      "cancel with Escape",
			update:    "exec sleep 30",
			want:      "update cancelled",
			cancel:    true,
			refreshes: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			script := `#!/bin/sh
case "$2" in
  status)
    if [ -f status-called ]; then
      printf '%s\n' '<status><target><entry path="refreshed.txt"><wc-status item="modified"/></entry></target></status>'
    else
      : > status-called
      printf '<status/>\n'
    fi ;;
  log) printf '<log/>\n' ;;
  update) ` + tc.update + ` ;;
  *) exit 1 ;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, "svn"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))

			app := NewApp(svn.New(dir), 50)
			app.files.OnSelect = nil // No diff request is needed for the refresh check.
			screen := tcell.NewSimulationScreen("UTF-8")
			app.app.SetScreen(screen)
			screen.SetSize(120, 30)
			frames := make(chan string, 16)
			app.app.SetAfterDrawFunc(func(screen tcell.Screen) {
				width, height := screen.Size()
				var frame strings.Builder
				for y := 0; y < height; y++ {
					for x := 0; x < width; x++ {
						cell, _, _ := screen.Get(x, y)
						frame.WriteString(cell)
					}
					frame.WriteByte('\n')
				}
				select {
				case frames <- frame.String():
				default:
				}
			})
			done := make(chan struct{})
			var appErr error
			go func() {
				appErr = app.Run()
				close(done)
			}()
			t.Cleanup(func() {
				app.app.Stop()
				select {
				case <-done:
				case <-time.After(5 * time.Second):
					t.Error("TUI did not stop")
					return
				}
				app.hints.mu.Lock()
				defer app.hints.mu.Unlock()
				if app.hints.timer != nil {
					app.hints.timer.Stop()
				}
			})
			waitFor := func(want string) {
				t.Helper()
				timeout := time.NewTimer(2 * time.Second)
				defer timeout.Stop()
				for {
					select {
					case frame := <-frames:
						if strings.Contains(frame, want) {
							return
						}
					case <-done:
						t.Fatalf("TUI stopped before showing %q: %v", want, appErr)
					case <-timeout.C:
						t.Fatalf("TUI did not show %q", want)
					}
				}
			}

			waitFor("Files")
			screen.InjectKey(tcell.KeyRune, 'u', tcell.ModNone)
			if tc.cancel {
				waitFor("Updating...")
				screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
			}
			waitFor(tc.want)
			if tc.refreshes {
				waitFor("refreshed.txt")
			}
		})
	}
}

func TestSpinnerBlocksGlobalKeysAndFocusChanges(t *testing.T) {
	dir := t.TempDir()
	callsFile := filepath.Join(dir, "update-calls")
	script := `#!/bin/sh
case "$2" in
  status) printf '<status/>\n' ;;
  log) printf '<log/>\n' ;;
  update)
    printf '1\n' >> "$LAZYSVN_TEST_UPDATE_CALLS"
    exec sleep 30
    ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "svn"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("LAZYSVN_TEST_UPDATE_CALLS", callsFile)

	app := NewApp(svn.New(dir), 50)
	app.files.OnSelect = nil
	screen := tcell.NewSimulationScreen("UTF-8")
	app.app.SetScreen(screen)
	screen.SetSize(120, 30)
	frames := make(chan string, 32)
	app.app.SetAfterDrawFunc(func(screen tcell.Screen) {
		width, height := screen.Size()
		var frame strings.Builder
		for y := 0; y < height; y++ {
			for x := 0; x < width; x++ {
				cell, _, _ := screen.Get(x, y)
				frame.WriteString(cell)
			}
			frame.WriteByte('\n')
		}
		select {
		case frames <- frame.String():
		default:
		}
	})
	done := make(chan struct{})
	var appErr error
	go func() {
		defer close(done)
		appErr = app.Run()
	}()
	t.Cleanup(func() {
		app.app.Stop()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("TUI did not stop")
		}
	})
	waitFor := func(want string) {
		t.Helper()
		timeout := time.NewTimer(2 * time.Second)
		defer timeout.Stop()
		for {
			select {
			case frame := <-frames:
				if strings.Contains(frame, want) {
					return
				}
			case <-done:
				t.Fatalf("TUI stopped before showing %q: %v", want, appErr)
			case <-timeout.C:
				t.Fatalf("TUI did not show %q", want)
			}
		}
	}

	waitFor("Files")
	screen.InjectKey(tcell.KeyRune, 'u', tcell.ModNone)
	waitFor("Updating...")

	// Global keys must be ignored while the spinner modal is active:
	// Tab must not steal focus, ? must not open Help, u must not start
	// a second update, and q must not quit mid-operation.
	screen.InjectKey(tcell.KeyTab, 0, tcell.ModNone)
	screen.InjectKey(tcell.KeyRune, '?', tcell.ModNone)
	screen.InjectKey(tcell.KeyRune, 'u', tcell.ModNone)
	screen.InjectKey(tcell.KeyRune, 'q', tcell.ModNone)

	// Flush the event queue on the UI goroutine and verify modal state.
	var focused int
	var modalActive bool
	app.app.QueueUpdateDraw(func() {
		focused = app.focused
		modalActive = app.modalActive
	})
	if !modalActive {
		t.Fatal("modalActive = false while spinner is running")
	}
	if focused != filesPane {
		t.Fatalf("focused = %d while spinner is running, want %d", focused, filesPane)
	}

	// Esc must still cancel the running update instead of quitting.
	screen.InjectKey(tcell.KeyEscape, 0, tcell.ModNone)
	waitFor("update cancelled")

	// After dismissal, modalActive is cleared and q quits normally.
	app.app.QueueUpdateDraw(func() {
		modalActive = app.modalActive
	})
	if modalActive {
		t.Fatal("modalActive stayed true after spinner dismissal")
	}

	calls, err := os.ReadFile(callsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(string(calls), "\n"); got != 1 {
		t.Fatalf("svn update invoked %d times, want 1", got)
	}

	screen.InjectKey(tcell.KeyRune, 'q', tcell.ModNone)
	select {
	case <-done:
		if appErr != nil {
			t.Fatal(appErr)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("TUI did not quit on q after spinner dismissal")
	}
}
