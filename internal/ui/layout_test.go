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

func TestLayoutAdaptsWithoutLosingFocus(t *testing.T) {
	dir := t.TempDir()
	script := `#!/bin/sh
case "$2" in
  status)
    cat <<'XML'
<status>
  <target>
    <entry path="nested/change.sv"><wc-status item="modified"/></entry>
    <entry path="conflict.sv"><wc-status item="deleted" tree-conflicted="true"/></entry>
  </target>
</status>
XML
    ;;
  log)
    cat <<'XML'
<log>
  <logentry revision="25">
    <author>tester</author>
    <date>2026-12-06T00:00:00Z</date>
    <msg>layout-log-message</msg>
  </logentry>
</log>
XML
    ;;
  diff)
    if [ "$3" = "-c" ]; then
      printf '%s\n' '@@ -1 +1 @@' '-before' '+layout-revision-diff'
    elif [ "$4" = "nested/change.sv" ]; then
      selected=layout-selected-line
      if [ -f "$LAZYSVN_LAYOUT_EDITOR_ARGS" ]; then selected=layout-restored-line; fi
      printf '%s\n' '@@ -3,2 +3,2 @@' ' context' '-before' '+layout-local-diff' \
        '@@ -11,3 +11,4 @@' ' context' '-before' '+layout-second-hunk' "+$selected" ' context'
    else
      printf '%s\n' '@@ -1 +1 @@' '-before' '+layout-other-diff'
    fi ;;
  *) exit 1 ;;
esac
`
	if err := os.WriteFile(filepath.Join(dir, "svn"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	source := filepath.Join(dir, "nested", "change.sv")
	if err := os.Mkdir(filepath.Dir(source), 0o700); err != nil {
		t.Fatal(err)
	}
	content := strings.Repeat("context\n", 3) + "layout-local-diff\n" +
		strings.Repeat("context\n", 7) + "layout-second-hunk\nlayout-selected-line\ncontext\n"
	if err := os.WriteFile(source, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	editorArgs := filepath.Join(dir, "editor-args")
	vim := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$LAZYSVN_LAYOUT_EDITOR_ARGS\"\n"
	if err := os.WriteFile(filepath.Join(dir, "vim"), []byte(vim), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv("VIM_SERVERNAME", "")
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "vim")
	t.Setenv("LAZYSVN_LAYOUT_EDITOR_ARGS", editorArgs)

	app := NewApp(svn.New(dir), 50)
	screen := tcell.NewSimulationScreen("UTF-8")
	app.app.SetScreen(screen)
	screen.SetSize(80, 24)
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
		defer close(done)
		appErr = app.Run()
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

	const (
		fileRow      = "M  nested/change.sv"
		logRow       = "r25  tester"
		localDiff    = "+layout-local-diff"
		revisionDiff = "+layout-revision-diff"
	)
	waitFor := func(label string, matches func(string) bool) {
		t.Helper()
		deadline := time.NewTimer(3 * time.Second)
		defer deadline.Stop()
		var last string
		for {
			select {
			case last = <-frames:
				if matches(last) {
					return
				}
			case <-done:
				t.Fatalf("TUI stopped before showing %s: %v", label, appErr)
			case <-deadline.C:
				t.Fatalf("TUI did not show %s; last frame:\n%s", label, last)
			}
		}
	}
	onlyFiles := func(frame string) bool {
		return strings.Contains(frame, fileRow) && !strings.Contains(frame, logRow) &&
			!strings.Contains(frame, localDiff) && !strings.Contains(frame, revisionDiff)
	}
	onlyLog := func(frame string) bool {
		_, body, _ := strings.Cut(frame, "\n")
		return strings.Contains(body, logRow) && !strings.Contains(body, fileRow) &&
			!strings.Contains(body, localDiff) && !strings.Contains(body, revisionDiff)
	}
	onlyPreview := func(marker string) func(string) bool {
		return func(frame string) bool {
			return strings.Contains(frame, marker) && !strings.Contains(frame, fileRow) &&
				!strings.Contains(frame, logRow)
		}
	}
	press := func(key tcell.Key) { screen.InjectKey(key, 0, tcell.ModNone) }
	typeKey := func(key rune) { screen.InjectKey(tcell.KeyRune, key, tcell.ModNone) }
	resize := func(width, height int) {
		screen.SetSize(width, height)
		app.app.QueueEvent(tcell.NewEventResize(width, height))
	}

	waitFor("compact Files and working-copy counts", func(frame string) bool {
		header, _, _ := strings.Cut(frame, "\n")
		return onlyFiles(frame) && strings.Contains(header, "M1") && strings.Contains(header, "T1")
	})
	typeKey(' ')
	waitFor("one marked entry", func(frame string) bool {
		header, _, _ := strings.Cut(frame, "\n")
		return onlyFiles(frame) && strings.Contains(header, "1 marked")
	})

	resize(54, 20)
	typeKey('m')
	waitFor("conflict options in the narrow terminal", func(frame string) bool {
		return strings.Contains(frame, "Mark resolved (working)") && strings.Contains(frame, "Cancel")
	})
	press(tcell.KeyEscape)
	waitFor("Files after closing the conflict picker", onlyFiles)
	resize(80, 24)

	typeKey('G')
	press(tcell.KeyEnter)
	waitFor("compact local Diff after Enter", onlyPreview(localDiff))
	press(tcell.KeyBacktab)
	waitFor("compact Log after Shift-Tab", onlyLog)
	press(tcell.KeyEnter)
	waitFor("compact revision Diff after Enter", onlyPreview(revisionDiff))

	resize(120, 30)
	waitFor("all three panes on a wide terminal", func(frame string) bool {
		return strings.Contains(frame, fileRow) && strings.Contains(frame, logRow) &&
			strings.Contains(frame, revisionDiff)
	})
	resize(80, 24)
	waitFor("selected Diff after returning to a narrow terminal", onlyPreview(revisionDiff))
	typeKey('e')
	waitFor("feedback when editing a historical Diff", func(frame string) bool {
		return strings.Contains(frame, "Open-line requires a working-copy file")
	})
	press(tcell.KeyTab)
	waitFor("Tab wrapping to Files", onlyFiles)
	if _, err := os.Stat(editorArgs); !os.IsNotExist(err) {
		t.Fatalf("editing a historical diff should leave no editor args file, stat error: %v", err)
	}
	press(tcell.KeyTab)
	waitFor("Tab advancing to Log", onlyLog)

	press(tcell.KeyBacktab)
	waitFor("return to Files before editing", onlyFiles)
	press(tcell.KeyEnter)
	waitFor("the local Diff again", onlyPreview(localDiff))
	typeKey(']')
	typeKey('c')
	waitFor("the first hunk", func(frame string) bool { return strings.Contains(frame, "Hunk 1/2") })
	typeKey(']')
	typeKey('c')
	waitFor("the first addition in the second hunk", func(frame string) bool {
		return strings.Contains(frame, "Hunk 2/2") && strings.Contains(frame, "▸ +layout-second-hunk")
	})
	typeKey('k')
	waitFor("the cursor on the deleted row", func(frame string) bool {
		return strings.Contains(frame, "▸ -before")
	})
	typeKey('e')
	waitFor("feedback when editing a deleted row", func(frame string) bool {
		return strings.Contains(frame, "No working-copy line at the cursor")
	})
	if _, err := os.Stat(editorArgs); !os.IsNotExist(err) {
		t.Fatalf("editing a deleted row should leave no editor args file, stat error: %v", err)
	}
	press(tcell.KeyDown)
	typeKey('j')
	waitFor("the cursor on working-copy line 13", func(frame string) bool {
		return strings.Contains(frame, "▸ +layout-selected-line") && strings.Contains(frame, "L13")
	})
	typeKey('e')
	waitFor("the refreshed Diff with the restored cursor", func(frame string) bool {
		return strings.Contains(frame, "▸ +layout-restored-line") && strings.Contains(frame, "L13")
	})
	press(tcell.KeyBacktab)
	waitFor("Log after returning from the editor", onlyLog)
	got, err := os.ReadFile(editorArgs)
	if err != nil {
		t.Fatal(err)
	}
	if want := "+13\n" + source + "\n"; string(got) != want {
		t.Errorf("editor arguments = %q, want %q", got, want)
	}
}
