package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

func startHintBarHarness(t *testing.T, duration time.Duration) (*tview.Application, *HintBar) {
	t.Helper()
	app := tview.NewApplication()
	screen := tcell.NewSimulationScreen("UTF-8")
	app.SetScreen(screen)
	screen.SetSize(80, 5)
	hints := NewHintBar(app)
	hints.duration = duration
	app.SetRoot(hints.View(), true)

	started := make(chan struct{})
	app.SetAfterDrawFunc(func(tcell.Screen) {
		select {
		case <-started:
		default:
			close(started)
		}
	})
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = app.Run()
	}()
	t.Cleanup(func() {
		hints.Stop()
		app.Stop()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Error("hint harness did not stop")
		}
	})
	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("hint harness did not draw")
	}
	return app, hints
}

func hintText(app *tview.Application, hints *HintBar) string {
	var text string
	app.QueueUpdateDraw(func() {
		text = strings.TrimSpace(hints.view.GetText(true))
	})
	return text
}

func TestHintBarSetCancelsPendingTimer(t *testing.T) {
	app, hints := startHintBarHarness(t, 40*time.Millisecond)
	filesHints := []Hint{{Key: "c", Label: "commit"}}
	logHints := []Hint{{Key: "M", Label: "more"}}

	app.QueueUpdateDraw(func() {
		hints.Set(filesHints)
		hints.ShowInfo("Working-copy notice")
	})
	if got := hintText(app, hints); got != "Working-copy notice" {
		t.Fatalf("hint text = %q, want %q", got, "Working-copy notice")
	}

	// Switching panels before the timer fires must cancel the stale restore.
	app.QueueUpdateDraw(func() {
		hints.Set(logHints)
	})
	time.Sleep(100 * time.Millisecond)

	if got := hintText(app, hints); !strings.Contains(got, "M more") || strings.Contains(got, "c commit") {
		t.Fatalf("stale timer overwrote new panel hints: got %q", got)
	}
}

func TestHintBarTransientRestoresAndSupersedes(t *testing.T) {
	app, hints := startHintBarHarness(t, 60*time.Millisecond)
	base := []Hint{{Key: "q", Label: "quit"}}

	app.QueueUpdateDraw(func() {
		hints.Set(base)
		hints.ShowInfo("first message")
	})
	time.Sleep(35 * time.Millisecond)

	// A newer message resets the timer so the earlier timer does not cut it short.
	app.QueueUpdateDraw(func() {
		hints.ShowError("second message")
	})
	time.Sleep(35 * time.Millisecond)
	if got := hintText(app, hints); got != "second message" {
		t.Fatalf("earlier timer cleared newer message early: got %q", got)
	}

	// After the second timer expires, the base hints return.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if strings.Contains(hintText(app, hints), "q quit") {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("base hints did not restore; got %q", hintText(app, hints))
}
