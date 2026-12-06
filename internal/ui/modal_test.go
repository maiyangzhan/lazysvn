package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func TestConfirmTargetsDisplaysPathsAndRequiresExplicitConfirmation(t *testing.T) {
	cwd := t.TempDir()
	if err := os.Mkdir(filepath.Join(cwd, "present-dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	const unusual = "first [red]\nsecond\t\x1b.sv"
	paths := []string{unusual, "present-dir", "missing-dir/"}
	app := tview.NewApplication()
	root := tview.NewBox()
	var results []bool
	show := func() *tview.TextView {
		ConfirmTargets(app, root, "Revert", cwd, paths, func(confirmed bool) {
			results = append(results, confirmed)
		})
		return app.GetFocus().(*tview.TextView)
	}

	targets := show()
	for _, want := range []string{
		"Directories include their subtrees.",
		strconv.Quote(unusual),
		`"present-dir" (recursive)`,
		`"missing-dir/" (recursive)`,
	} {
		if text := targets.GetText(true); !strings.Contains(text, want) {
			t.Errorf("confirmation missing %q in %q", want, text)
		}
	}
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	targets.SetRect(0, 0, 24, 4)
	targets.Draw(screen)
	input := targets.InputHandler()
	input(tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone), nil)
	if row, _ := targets.GetScrollOffset(); row == 0 {
		t.Error("path list did not scroll at a narrow size")
	}
	input(tcell.NewEventKey(tcell.KeyEnter, 0, tcell.ModNone), nil)
	if len(results) != 0 {
		t.Fatalf("Enter unexpectedly resolved the confirmation: %v", results)
	}
	input(tcell.NewEventKey(tcell.KeyEscape, 0, tcell.ModNone), nil)

	targets = show()
	targets.InputHandler()(tcell.NewEventKey(tcell.KeyRune, 'y', tcell.ModNone), nil)
	if !slices.Equal(results, []bool{false, true}) {
		t.Fatalf("confirmation results = %v, want [false true]", results)
	}
	if app.GetFocus() != root {
		t.Error("confirmation did not restore focus to root")
	}
}
