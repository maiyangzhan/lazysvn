package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

// ConfirmTargets shows the paths for a write operation. Only y confirms it.
func ConfirmTargets(app *tview.Application, root tview.Primitive, action, cwd string, paths []string, onDone func(bool)) {
	ConfirmTargetsWithNotes(app, root, action, cwd, paths, nil, onDone)
}

// ConfirmTargetsWithNotes shows the paths for a write operation with optional
// per-path annotations (e.g. untracked disk removal or --force).
func ConfirmTargetsWithNotes(app *tview.Application, root tview.Primitive, action, cwd string, paths []string, notes map[string]string, onDone func(bool)) {
	var content strings.Builder
	content.WriteString("Directories include their subtrees.\n")
	for _, path := range paths {
		content.WriteString(strconv.Quote(path))
		if isDirectoryTarget(cwd, path) {
			content.WriteString(" (recursive)")
		}
		if note := notes[path]; note != "" {
			content.WriteString(" (" + note + ")")
		}
		content.WriteByte('\n')
	}
	content.WriteString("\nWorking copy " + strconv.Quote(cwd))
	targets := tview.NewTextView().
		SetScrollable(true).
		SetWrap(true).
		SetWordWrap(false).
		SetText(content.String())
	targets.SetBackgroundColor(tcell.ColorDarkSlateGray)
	hint := tview.NewTextView().
		SetTextAlign(tview.AlignCenter).
		SetText("y Yes  Esc Cancel")
	hint.SetBackgroundColor(tcell.ColorDarkSlateGray)
	frame := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(targets, 0, 1, true).
		AddItem(hint, 1, 0, false)
	frame.SetBorder(true)
	frame.SetTitle(fmt.Sprintf(" %s %d target(s) ", action, len(paths)))
	frame.SetTitleColor(tcell.ColorYellow)
	frame.SetBorderColor(tcell.ColorYellow)
	frame.SetBackgroundColor(tcell.ColorDarkSlateGray)

	close := func(confirmed bool) {
		app.SetRoot(root, true)
		onDone(confirmed)
	}
	targets.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch {
		case event.Key() == tcell.KeyEscape:
			close(false)
			return nil
		case event.Key() == tcell.KeyRune && event.Rune() == 'y' && event.Modifiers() == tcell.ModNone:
			close(true)
			return nil
		}
		return event
	})
	app.SetRoot(newCenteredModal(frame, 72, min(20, max(10, len(paths)+7))), true)
	app.SetFocus(targets)
}

func isDirectoryTarget(cwd, target string) bool {
	if strings.HasSuffix(target, "/") {
		return true
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(cwd, target)
	}
	info, err := os.Lstat(target)
	return err == nil && info.IsDir()
}

// ShowSpinner displays a modal that blocks user input until the returned
// restore function is called. Press Esc on the spinner to invoke onCancel
// (typically cancels the context driving the running subprocess).
//
// Both ShowSpinner and its returned restore function must be called from the
// tview main goroutine (e.g. an input handler and a QueueUpdateDraw callback,
// respectively).
func ShowSpinner(app *tview.Application, root tview.Primitive, message string, onCancel func()) func() {
	modal := tview.NewModal().
		SetText(message + "\n\n(Esc to cancel)")
	modal.SetBackgroundColor(tcell.ColorDarkSlateGray)
	modal.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			if onCancel != nil {
				onCancel()
			}
			return nil
		}
		return event
	})
	app.SetRoot(modal, true)
	return func() {
		app.SetRoot(root, true)
	}
}

// ResolvePrompt shows a modal asking the user how to resolve conflict(s)
// on the selected file(s). onDone receives the svn --accept mode (empty
// string means cancelled).
func ResolvePrompt(app *tview.Application, root tview.Primitive, count int, onDone func(mode string)) {
	labels := []string{
		"Mark resolved (working)",
		"Mine (conflict hunks)",
		"Theirs (conflict hunks)",
		"Mine (full file)",
		"Theirs (full file)",
		"Cancel",
	}
	modes := []string{
		"working",
		"mine-conflict",
		"theirs-conflict",
		"mine-full",
		"theirs-full",
		"",
	}
	close := func(mode string) {
		app.SetRoot(root, true)
		onDone(mode)
	}
	list := tview.NewList().ShowSecondaryText(false).SetHighlightFullLine(true)
	list.SetBorder(true)
	list.SetTitle(fmt.Sprintf(" Resolve %d target(s) ", count))
	list.SetTitleColor(tcell.ColorAqua)
	list.SetBorderColor(tcell.ColorAqua)
	list.SetBackgroundColor(tcell.ColorDarkSlateGray)
	for _, label := range labels {
		list.AddItem(label, "", 0, nil)
	}
	list.SetSelectedFunc(func(idx int, _, _ string, _ rune) {
		close(modes[idx])
	})
	list.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape {
			close("")
			return nil
		}
		switch event.Rune() {
		case 'j':
			return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
		case 'k':
			return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
		}
		return event
	})
	app.SetRoot(newCenteredModal(list, 36, len(labels)+2), true)
}

func CommitPrompt(app *tview.Application, root tview.Primitive, onDone func(msg string, cancelled bool)) {
	input := tview.NewInputField()
	input.SetLabel("Message: ")
	input.SetFieldWidth(46)
	input.SetLabelColor(tcell.ColorYellow)

	hint := tview.NewTextView()
	hint.SetDynamicColors(true)
	hint.SetTextAlign(tview.AlignCenter)
	hint.SetText("[yellow]Enter[white]: submit  [yellow]Esc[white]: cancel  [grey](C for $EDITOR)[-]")
	hint.SetBackgroundColor(tcell.ColorDarkSlateGray)

	frame := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(input, 1, 0, true).
		AddItem(nil, 0, 1, false).
		AddItem(hint, 1, 0, false)
	frame.SetBorder(true)
	frame.SetTitle(" Commit ")
	frame.SetTitleColor(tcell.ColorYellow)
	frame.SetBorderColor(tcell.ColorBlue)

	wrapper := newCenteredModal(frame, 60, 6)

	input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			msg := strings.TrimSpace(input.GetText())
			app.SetRoot(root, true)
			onDone(msg, false)
			return
		}
		if key == tcell.KeyEscape {
			app.SetRoot(root, true)
			onDone("", true)
		}
	})

	app.SetRoot(wrapper, true)
	app.SetFocus(input)
}

// PathPrompt asks for a path to filter the log panel on. Empty pattern
// means exit path mode. onDone receives the trimmed path and whether
// the user cancelled via Esc.
func PathPrompt(app *tview.Application, root tview.Primitive, initial string, onDone func(path string, cancelled bool)) {
	input := tview.NewInputField()
	input.SetLabel("Path: ")
	input.SetFieldWidth(46)
	input.SetLabelColor(tcell.ColorYellow)
	input.SetText(initial)

	hint := tview.NewTextView()
	hint.SetDynamicColors(true)
	hint.SetTextAlign(tview.AlignCenter)
	hint.SetText("[yellow]Enter[white]: apply  [yellow]Esc[white]: cancel  [grey](empty = exit path mode)[-]")
	hint.SetBackgroundColor(tcell.ColorDarkSlateGray)

	frame := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(input, 1, 0, true).
		AddItem(nil, 0, 1, false).
		AddItem(hint, 1, 0, false)
	frame.SetBorder(true)
	frame.SetTitle(" Single-file Log ")
	frame.SetTitleColor(tcell.ColorYellow)
	frame.SetBorderColor(tcell.ColorBlue)

	wrapper := newCenteredModal(frame, 60, 6)

	input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			p := strings.TrimSpace(input.GetText())
			app.SetRoot(root, true)
			onDone(p, false)
			return
		}
		if key == tcell.KeyEscape {
			app.SetRoot(root, true)
			onDone("", true)
		}
	})

	app.SetRoot(wrapper, true)
	app.SetFocus(input)
}

// HelpModal shows a full keybinding reference. Calls onClose when
// dismissed (Esc / ? / q). Caller is responsible for tracking modalActive.
func HelpModal(app *tview.Application, root tview.Primitive, onClose func()) {
	const content = `[yellow::b]Navigation[-::-]
  j / k              move cursor down / up
  g / G              jump to first / last item
  Ctrl-U / Ctrl-D    scroll preview half-page up / down
  Tab / Shift-Tab    cycle Files → Log → Diff
  Enter              show diff from Files or Log
  Mouse              click to focus a panel; wheel to scroll

[yellow::b]Files panel[-::-]
  Space              toggle mark on current file
  P / ! / R          property-only change / missing / replaced
  C / T              content or property conflict / tree conflict
  /                  fuzzy-find a file (fzf if available; jumps cursor)
                       fallback: text filter that narrows the panel
  c                  review commit targets, then enter a one-line message
  C                  review commit targets, then compose in $EDITOR
  r                  revert (with confirmation)
  a                  add untracked to version control
  x                  delete (with confirmation)
  X                  fzf-pick any path (incl. clean files / dirs) and
                       svn-rm it; --multi for batch
  e                  open current file in $EDITOR
  m                  resolve conflict(s): mine / theirs / mark
  L                  single-file log for current item (toggle)
  y / Esc            confirm / cancel a write-target review

[yellow::b]Log panel[-::-]
  M                  load more older entries
  L                  single-file log for an arbitrary path
                       (fuzzy-picks via fzf when available;
                        otherwise a text prompt)
  Esc                exit single-file log mode

[yellow::b]Diff panel[-::-]
  j / k, Up / Down   move the line cursor
  h / l / 0          scroll horizontally left / right / reset
  g / G              go to the first / last diff line
  [c / ]c            jump to previous / next hunk
  e                  open the cursor's working-copy line in Vim
  /                  search the diff (case-insensitive substring)
  n / N              jump to next / previous match
  Esc                clear active search

[yellow::b]Global[-::-]
  u                  svn update (spinner; Esc to cancel; warns on conflicts)
  R                  refresh status + log
  ?                  show this help
  q / Esc            quit (Esc yields to path-mode log, preview search,
                       and the spinner first)

[yellow::b]Spinner (during long svn operations)[-::-]
  Esc                cancel the running subprocess

[grey]Operations are logged to ~/.cache/lazysvn/log for debugging.[-]
[grey]Press Esc, ? or q to close[-]`

	tv := tview.NewTextView()
	tv.SetDynamicColors(true)
	tv.SetScrollable(true)
	tv.SetWrap(true)
	tv.SetText(content)
	tv.SetBackgroundColor(tcell.ColorDarkSlateGray)
	tv.SetBorder(true)
	tv.SetTitle(" Help ")
	tv.SetTitleColor(tcell.ColorYellow)
	tv.SetBorderColor(tcell.ColorBlue)

	close := func() {
		app.SetRoot(root, true)
		if onClose != nil {
			onClose()
		}
	}

	tv.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		if event.Key() == tcell.KeyEscape || event.Rune() == '?' || event.Rune() == 'q' {
			close()
			return nil
		}
		return event
	})

	wrapper := newCenteredModal(tv, 64, 28)

	app.SetRoot(wrapper, true)
	app.SetFocus(tv)
}

// FilterPrompt asks for a substring to filter the files panel by path.
// Empty pattern means clear filter. onDone receives the trimmed pattern
// and whether the user cancelled via Esc.
func FilterPrompt(app *tview.Application, root tview.Primitive, initial string, onDone func(pattern string, cancelled bool)) {
	input := tview.NewInputField()
	input.SetLabel("Filter: ")
	input.SetFieldWidth(46)
	input.SetLabelColor(tcell.ColorYellow)
	input.SetText(initial)

	hint := tview.NewTextView()
	hint.SetDynamicColors(true)
	hint.SetTextAlign(tview.AlignCenter)
	hint.SetText("[yellow]Enter[white]: apply  [yellow]Esc[white]: cancel  [grey](empty = clear)[-]")
	hint.SetBackgroundColor(tcell.ColorDarkSlateGray)

	frame := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(input, 1, 0, true).
		AddItem(nil, 0, 1, false).
		AddItem(hint, 1, 0, false)
	frame.SetBorder(true)
	frame.SetTitle(" Filter Files ")
	frame.SetTitleColor(tcell.ColorYellow)
	frame.SetBorderColor(tcell.ColorBlue)

	wrapper := newCenteredModal(frame, 60, 6)

	input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			p := strings.TrimSpace(input.GetText())
			app.SetRoot(root, true)
			onDone(p, false)
			return
		}
		if key == tcell.KeyEscape {
			app.SetRoot(root, true)
			onDone("", true)
		}
	})

	app.SetRoot(wrapper, true)
	app.SetFocus(input)
}

// SearchPrompt asks for a substring to search within the Preview panel.
// Empty pattern means clear search. onDone receives the trimmed pattern
// and whether the user cancelled via Esc.
func SearchPrompt(app *tview.Application, root tview.Primitive, initial string, onDone func(pattern string, cancelled bool)) {
	input := tview.NewInputField()
	input.SetLabel("Search: ")
	input.SetFieldWidth(46)
	input.SetLabelColor(tcell.ColorYellow)
	input.SetText(initial)

	hint := tview.NewTextView()
	hint.SetDynamicColors(true)
	hint.SetTextAlign(tview.AlignCenter)
	hint.SetText("[yellow]Enter[white]: search  [yellow]Esc[white]: cancel  [grey](empty = clear)[-]")
	hint.SetBackgroundColor(tcell.ColorDarkSlateGray)

	frame := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(input, 1, 0, true).
		AddItem(nil, 0, 1, false).
		AddItem(hint, 1, 0, false)
	frame.SetBorder(true)
	frame.SetTitle(" Search Diff ")
	frame.SetTitleColor(tcell.ColorYellow)
	frame.SetBorderColor(tcell.ColorBlue)

	wrapper := newCenteredModal(frame, 60, 6)

	input.SetDoneFunc(func(key tcell.Key) {
		if key == tcell.KeyEnter {
			p := strings.TrimSpace(input.GetText())
			app.SetRoot(root, true)
			onDone(p, false)
			return
		}
		if key == tcell.KeyEscape {
			app.SetRoot(root, true)
			onDone("", true)
		}
	})

	app.SetRoot(wrapper, true)
	app.SetFocus(input)
}
