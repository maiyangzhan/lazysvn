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

func TestEditorActions(t *testing.T) {
	const (
		filename = "review edit.txt"
		workCopy = "working copy"
	)
	for _, tc := range []struct {
		name string
		key  rune
		op   string
	}{
		{name: "edit from another working directory", key: 'e'},
		{name: "edit with a missing editor", key: 'e', op: "edit"},
		{name: "commit with a missing editor", key: 'C', op: "commit"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			wc := filepath.Join(dir, workCopy)
			if err := os.Mkdir(wc, 0o700); err != nil {
				t.Fatal(err)
			}
			t.Chdir(dir)
			script := `#!/bin/sh
case "$2" in
  status)
    file="` + filename + `"
    if [ -f editor-args ]; then
      file=refreshed.txt
    fi
    printf '<status><target><entry path="%s"><wc-status item="modified"/></entry></target></status>\n' "$file"
    ;;
  log) printf '<log/>\n' ;;
  *) exit 1 ;;
esac
`
			if err := os.WriteFile(filepath.Join(dir, "svn"), []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
			t.Setenv("VIM_SERVERNAME", "")
			editorPath := filepath.Join(dir, "missing-editor")
			argsFile := filepath.Join(wc, "editor-args")
			if tc.op == "" {
				editorPath = filepath.Join(dir, "editor")
				script := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$LAZYSVN_TEST_EDITOR_ARGS\"\n"
				if err := os.WriteFile(editorPath, []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
				t.Setenv("LAZYSVN_TEST_EDITOR_ARGS", argsFile)
			}
			t.Setenv("EDITOR", editorPath)

			app := NewApp(svn.New(workCopy), 50)
			app.files.OnSelect = nil // Prevent diff requests from changing the test frames.
			screen := tcell.NewSimulationScreen("UTF-8")
			app.app.SetScreen(screen)
			type frame struct {
				path, hint  string
				modalActive bool
			}
			frames := make(chan frame, 8)
			app.app.SetAfterDrawFunc(func(tcell.Screen) {
				entry := app.files.SelectedEntry()
				if entry != nil {
					select {
					case frames <- frame{entry.Path, strings.TrimSpace(app.hints.view.GetText(true)), app.modalActive}:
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
					return
				}
				app.hints.mu.Lock()
				defer app.hints.mu.Unlock()
				if app.hints.timer != nil {
					app.hints.timer.Stop()
				}
			})
			waitFor := func(want string, matches func(frame) bool) {
				t.Helper()
				timeout := time.NewTimer(2 * time.Second)
				defer timeout.Stop()
				for {
					select {
					case state := <-frames:
						if matches(state) {
							return
						}
					case <-done:
						t.Fatalf("TUI exited before %s: %v", want, runErr)
					case <-timeout.C:
						t.Fatalf("TUI did not show %s", want)
					}
				}
			}

			waitFor("the initial file", func(state frame) bool { return state.path == filename })
			screen.InjectKey(tcell.KeyRune, tc.key, tcell.ModNone)
			if tc.key == 'C' {
				waitFor("the commit target confirmation", func(state frame) bool { return state.modalActive })
				screen.InjectKey(tcell.KeyRune, 'y', tcell.ModNone)
			}
			if tc.op != "" {
				waitFor("the editor error", func(state frame) bool {
					return strings.HasPrefix(state.hint, tc.op+":") && strings.Contains(state.hint, "missing-editor")
				})
			} else {
				waitFor("the refreshed status", func(state frame) bool { return state.path == "refreshed.txt" })
				got, err := os.ReadFile(argsFile)
				if err != nil {
					t.Fatal(err)
				}
				if want := filepath.Join(wc, filename) + "\n"; string(got) != want {
					t.Errorf("editor arguments = %q, want %q", got, want)
				}
			}
			screen.InjectKey(tcell.KeyRune, 'q', tcell.ModNone)
			select {
			case <-done:
				if runErr != nil {
					t.Fatal(runErr)
				}
			case <-time.After(2 * time.Second):
				t.Fatal("TUI did not respond to q")
			}
		})
	}
}
