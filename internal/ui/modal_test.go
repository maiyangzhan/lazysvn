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

func TestConfirmTargetsWithNotesAndRemoveUntrackedGuard(t *testing.T) {
	cwd := t.TempDir()
	app := tview.NewApplication()
	root := tview.NewBox()
	ConfirmTargetsWithNotes(app, root, "Delete", cwd, []string{"scratch.tmp", "mod.sv"}, map[string]string{
		"scratch.tmp": "untracked, delete from disk",
		"mod.sv":      "force",
	}, func(bool) {})
	targets := app.GetFocus().(*tview.TextView)
	text := targets.GetText(true)
	if !strings.Contains(text, `"scratch.tmp" (untracked, delete from disk)`) || !strings.Contains(text, `"mod.sv" (force)`) {
		t.Fatalf("notes missing in confirmation: %q", text)
	}

	victim := filepath.Join(cwd, "scratch.tmp")
	if err := os.WriteFile(victim, []byte("tmp"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := removeUntrackedPath(cwd, "scratch.tmp"); err != nil {
		t.Fatalf("removeUntrackedPath inside wc failed: %v", err)
	}
	if _, err := os.Stat(victim); !os.IsNotExist(err) {
		t.Fatalf("expected victim to be removed, stat err = %v", err)
	}
	for _, bad := range []string{".", "..", "../outside"} {
		if err := removeUntrackedPath(cwd, bad); err == nil {
			t.Errorf("removeUntrackedPath(%q) succeeded, want refusal", bad)
		}
	}
}
