package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/maiyangzhan/lazysvn/internal/editor"
	"github.com/maiyangzhan/lazysvn/internal/logfile"
	"github.com/maiyangzhan/lazysvn/internal/svn"
)

type App struct {
	app     *tview.Application
	client  *svn.Client
	files   *FilesPanel
	log     *LogPanel
	preview *PreviewPanel
	hints   *HintBar

	root          tview.Primitive
	layout        *panelLayout
	panels        []focusable
	focused       int
	previewSource int
	previewFile   string
	previewResume previewPosition

	logLimit      int
	modalActive   bool
	wcInfo        svn.WCInfo
	runCtx        context.Context
	cancelOp      context.CancelFunc
	cancelInfo    context.CancelFunc
	cancelPreview func()
	cancelStatus  context.CancelFunc
	cancelLog     context.CancelFunc
	cancelLogPage context.CancelFunc
	diffs         *diffCache
}

const (
	filesPane = iota
	logPane
	diffPane
)

type previewTarget struct {
	title string
	file  string
}

type previewPosition struct {
	file string
	line int
}

type focusable interface {
	View() tview.Primitive
	Focus()
	Blur()
}

func NewApp(client *svn.Client, logLimit int) *App {
	tapp := tview.NewApplication()
	a := &App{
		app:      tapp,
		client:   client,
		files:    NewFilesPanel(),
		log:      NewLogPanel(),
		preview:  NewPreviewPanel(),
		hints:    NewHintBar(tapp),
		logLimit: logLimit,
		diffs:    newDiffCache(),
	}
	a.panels = []focusable{a.files, a.log, a.preview}
	if os.Getenv("LAZYSVN_NO_MOUSE") == "" {
		tapp.EnableMouse(true)
	}
	a.wireCallbacks()
	return a
}

func (a *App) wireCallbacks() {
	a.files.OnSelect = func(entry svn.FileEntry) {
		if a.previewSource != filesPane {
			return
		}
		a.stopPreview()
		target := previewTarget{title: entry.Path}
		if entry.Status != svn.Deleted && entry.Status != svn.Missing && !strings.HasSuffix(entry.Path, "/") {
			target.file = entry.Path
		}
		if cached, ok := a.diffs.getFile(entry.Path); ok {
			a.showDiff(target, cached)
			return
		}
		a.loadPreview(
			target,
			func(ctx context.Context) (string, error) {
				if entry.Status == svn.Untracked {
					return previewUntrackedFile(a.client.CWD(), entry.Path, untrackedPreviewLimit)
				}
				return a.client.Diff(ctx, entry.Path)
			},
			func(diff string) {
				a.diffs.setFile(entry.Path, diff)
			},
		)
	}

	a.log.OnSelect = func(entry svn.LogEntry) {
		if a.previewSource != logPane {
			return
		}
		a.stopPreview()
		path := a.log.Path() // "" for repo-wide log; otherwise file-filter mode
		target := previewTarget{title: fmt.Sprintf("r%d", entry.Revision)}
		if path != "" {
			target.title += "  " + path
		}
		if cached, ok := a.diffs.getRev(entry.Revision, path); ok {
			a.showDiff(target, cached)
			return
		}
		a.loadPreview(
			target,
			func(ctx context.Context) (string, error) {
				var diff string
				var err error
				if path != "" {
					diff, err = a.client.DiffRevisionPath(ctx, entry.Revision, path)
				} else {
					diff, err = a.client.DiffRevision(ctx, entry.Revision)
				}
				if err != nil {
					return "", err
				}
				paths, _ := a.client.LogRevisionPaths(ctx, entry.Revision)
				return formatRevisionPreview(entry, paths, diff), nil
			},
			func(diff string) {
				a.diffs.setRev(entry.Revision, path, diff)
			},
		)
	}

	a.files.OnAction = func(key rune) {
		switch key {
		case 'c':
			a.doCommit()
		case 'C':
			a.doCommitEditor()
		case 'r':
			a.doRevert()
		case 'a':
			a.doAdd()
		case 'x':
			a.doRemove()
		case 'X':
			a.doRemoveAny()
		case 'm':
			a.doResolved()
		case 'e':
			a.doEdit()
		case 'L':
			a.doFileLog()
		case '/':
			a.doFilter()
		}
	}

	a.log.OnLoadMore = func() {
		a.doLoadMoreLog()
	}
	a.log.OnTogglePath = func() {
		a.doFileLogExit()
	}
	a.log.OnPromptPath = func() {
		a.doFileLogPrompt()
	}

	a.preview.OnSearchPrompt = func() {
		a.doPreviewSearch()
	}
	a.preview.OnSearchClear = func() {
		a.hints.ShowInfo("Preview search cleared")
	}
	a.preview.OnEditLine = func(line int) {
		if a.previewFile != "" {
			a.editFile(a.previewFile, line)
		}
	}
	a.preview.OnEditUnavailable = func() {
		if a.previewFile == "" {
			a.hints.ShowInfo("Open-line requires a working-copy file")
		} else {
			a.hints.ShowInfo("No working-copy line at the cursor")
		}
	}
}

func (a *App) showDiff(target previewTarget, diff string) {
	if target.file != "" {
		path := target.file
		if !filepath.IsAbs(path) {
			path = filepath.Join(a.client.CWD(), path)
		}
		if info, err := os.Lstat(path); err != nil || !info.Mode().IsRegular() {
			target.file = ""
		}
	}
	a.previewFile = target.file
	a.preview.SetDiff(diffOrEmpty(diff), target.title, target.file != "")
	if a.previewResume.file != "" {
		if target.file == a.previewResume.file {
			a.preview.RestoreLine(a.previewResume.line)
		}
		a.previewResume = previewPosition{}
	}
}

func (a *App) showPreviewMessage(title, message string) {
	a.previewFile = ""
	a.preview.SetDiff(message, title, false)
}

func (a *App) stopPreview() {
	if a.cancelPreview != nil {
		a.cancelPreview()
		a.cancelPreview = nil
	}
}

func (a *App) loadPreview(target previewTarget, load func(context.Context) (string, error), cache func(string)) {
	a.showPreviewMessage(target.title, "Loading diff…")
	ctx, cancel := context.WithCancel(context.Background())
	timer := time.AfterFunc(100*time.Millisecond, func() {
		if ctx.Err() != nil {
			return
		}
		diff, err := load(ctx)
		if ctx.Err() != nil {
			return
		}
		a.app.QueueUpdateDraw(func() {
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				a.showPreviewMessage(target.title, "Error: "+err.Error())
				return
			}
			cache(diff)
			a.showDiff(target, diff)
		})
	})
	a.cancelPreview = func() {
		cancel()
		timer.Stop()
	}
}

func (a *App) runOp(spinner, opName string, op func(ctx context.Context) error, onSuccess func()) {
	if a.modalActive {
		return
	}
	parent := a.runCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	a.modalActive = true
	a.cancelOp = cancel
	restore := ShowSpinner(a.app, a.root, spinner, cancel)
	go func() {
		defer cancel()
		err := op(ctx)
		if parent.Err() != nil {
			return
		}
		a.app.QueueUpdateDraw(func() {
			a.cancelOp = nil
			a.modalActive = false
			restore()
			if errors.Is(err, context.Canceled) {
				a.hints.ShowInfo(fmt.Sprintf("%s cancelled", opName))
				a.refreshAsync()
				return
			}
			if err != nil {
				a.reportError(opName, err)
				return
			}
			if onSuccess != nil {
				onSuccess()
			}
			a.refreshAsync()
		})
	}()
}

func (a *App) doCommit() {
	targets := a.files.MarkedOrCurrent()
	if len(targets) == 0 {
		return
	}
	paths := entriesToPaths(targets)

	a.confirmWriteTargets("Commit", paths, func() {
		a.modalActive = true
		CommitPrompt(a.app, a.root, func(msg string, cancelled bool) {
			a.modalActive = false
			if !cancelled && msg != "" {
				a.commitPaths(paths, msg)
			}
		})
	})
}

func (a *App) doCommitEditor() {
	targets := a.files.MarkedOrCurrent()
	if len(targets) == 0 {
		return
	}
	paths := entriesToPaths(targets)
	a.confirmWriteTargets("Commit", paths, func() {
		msgFile, err := editor.ForCommitFile(a.app)
		if err != nil {
			a.reportError("commit", err)
			return
		}
		if msgFile == "" {
			a.hints.ShowInfo("Commit cancelled (empty message)")
			return
		}
		a.runOp("Committing...", "commit",
			func(ctx context.Context) error {
				defer os.Remove(msgFile)
				return a.client.CommitFromFile(ctx, paths, msgFile)
			},
			func() {
				a.files.ClearMarks()
				a.hints.ShowInfo(fmt.Sprintf("Commit completed for %d target(s)", len(paths)))
			})
	})
}

func (a *App) commitPaths(paths []string, msg string) {
	a.runOp("Committing...", "commit",
		func(ctx context.Context) error { return a.client.Commit(ctx, paths, msg) },
		func() {
			a.files.ClearMarks()
			a.hints.ShowInfo(fmt.Sprintf("Commit completed for %d target(s)", len(paths)))
		})
}

func (a *App) doRevert() {
	targets := a.files.MarkedOrCurrent()
	if len(targets) == 0 {
		return
	}
	paths := entriesToPaths(targets)
	a.confirmWriteTargets("Revert", paths, func() {
		a.runOp("Reverting...", "revert",
			func(ctx context.Context) error { return a.client.Revert(ctx, paths) },
			func() {
				a.files.ClearMarks()
				a.hints.ShowInfo(fmt.Sprintf("Reverted %d target(s)", len(paths)))
			})
	})
}

func (a *App) doAdd() {
	targets := a.files.MarkedOrCurrent()
	if len(targets) == 0 {
		return
	}
	paths := entriesToPaths(targets)
	hasDir := false
	for _, p := range paths {
		if isDirectoryTarget(a.client.CWD(), p) {
			hasDir = true
			break
		}
	}
	a.runOp("Adding...", "add",
		func(ctx context.Context) error {
			if hasDir {
				return a.client.AddForce(ctx, paths)
			}
			return a.client.Add(ctx, paths)
		},
		func() {
			a.files.ClearMarks()
			a.hints.ShowInfo(fmt.Sprintf("Added %d target(s)", len(paths)))
		})
}

func (a *App) doRemove() {
	targets := a.files.MarkedOrCurrent()
	if len(targets) == 0 {
		return
	}
	paths := entriesToPaths(targets)
	var untracked, versioned []string
	forceVersioned := false
	notes := map[string]string{}
	for _, entry := range targets {
		if entry.Status == svn.Untracked && !strings.HasSuffix(entry.Path, "/") {
			untracked = append(untracked, entry.Path)
			notes[entry.Path] = "untracked, delete from disk"
			continue
		}
		versioned = append(versioned, entry.Path)
		if needsForceRemove(entry) {
			forceVersioned = true
			notes[entry.Path] = "force"
		}
	}
	a.confirmWriteTargetsWithNotes("Delete", paths, notes, func() {
		a.runOp("Removing...", "remove",
			func(ctx context.Context) error {
				if len(versioned) > 0 {
					var err error
					if forceVersioned {
						err = a.client.RemoveForce(ctx, versioned)
					} else {
						err = a.client.Remove(ctx, versioned)
					}
					if err != nil {
						return err
					}
				}
				for _, rel := range untracked {
					if err := removeUntrackedPath(a.client.CWD(), rel); err != nil {
						return err
					}
				}
				return nil
			},
			func() {
				a.files.ClearMarks()
				a.hints.ShowInfo(fmt.Sprintf("Removed %d target(s)", len(paths)))
			})
	})
}

func needsForceRemove(entry svn.FileEntry) bool {
	switch entry.Status {
	case svn.Modified, svn.Added, svn.Replaced, svn.PropertyModified, svn.Conflicted, svn.TreeConflicted:
		return true
	}
	return strings.HasSuffix(entry.Path, "/")
}

func removeUntrackedPath(cwd, rel string) error {
	absCWD, err := filepath.Abs(cwd)
	if err != nil {
		return err
	}
	target := rel
	if !filepath.IsAbs(target) {
		target = filepath.Join(absCWD, target)
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	within, err := filepath.Rel(absCWD, absTarget)
	if err != nil || within == "." || within == ".." || strings.HasPrefix(within, ".."+string(filepath.Separator)) {
		return fmt.Errorf("refusing to remove path outside working copy: %q", rel)
	}
	return os.RemoveAll(absTarget)
}

// doRemoveAny lets the user fuzzy-pick any path in the working copy
// (file or directory, even ones that have no pending changes and
// therefore aren't in the Files panel) and svn-rm it. fzf's --multi
// is enabled so several paths can be batched in one operation.
func (a *App) doRemoveAny() {
	if !fzfAvailable() {
		a.hints.ShowError("X needs fzf on PATH")
		return
	}
	paths, picked, err := pickPathFuzzy(a.app, a.client.CWD(), true)
	if err != nil {
		a.reportError("fzf", err)
		return
	}
	if !picked || len(paths) == 0 {
		return
	}
	a.confirmWriteTargets("Delete", paths, func() {
		a.runOp("Removing...", "remove",
			func(ctx context.Context) error { return a.client.Remove(ctx, paths) },
			func() {
				a.hints.ShowInfo(fmt.Sprintf("svn rm: %d path(s)", len(paths)))
			})
	})
}

func (a *App) confirmWriteTargets(action string, paths []string, onConfirm func()) {
	a.confirmWriteTargetsWithNotes(action, paths, nil, onConfirm)
}

func (a *App) confirmWriteTargetsWithNotes(action string, paths []string, notes map[string]string, onConfirm func()) {
	a.modalActive = true
	ConfirmTargetsWithNotes(a.app, a.root, action, a.client.CWD(), paths, notes, func(yes bool) {
		a.modalActive = false
		if yes {
			onConfirm()
		}
	})
}

func (a *App) doResolved() {
	targets := a.files.MarkedOrCurrent()
	if len(targets) == 0 {
		return
	}
	paths := entriesToPaths(targets)
	a.modalActive = true
	ResolvePrompt(a.app, a.root, len(paths), func(mode string) {
		a.modalActive = false
		if mode == "" {
			return
		}
		a.runOp(fmt.Sprintf("Resolving (%s)...", mode), "resolve",
			func(ctx context.Context) error { return a.client.Resolve(ctx, paths, mode) },
			func() {
				a.files.ClearMarks()
				a.hints.ShowInfo(fmt.Sprintf("Resolved %d file(s) with --accept=%s", len(paths), mode))
			})
	})
}

func (a *App) doUpdate() {
	var summary svn.UpdateSummary
	a.runOp("Updating...", "update",
		func(ctx context.Context) error {
			s, err := a.client.Update(ctx)
			if err != nil {
				return err
			}
			summary = s
			return nil
		},
		func() {
			msg := fmt.Sprintf("Updated to r%d (%d updated, %d added, %d deleted)",
				summary.Revision, summary.Updated, summary.Added, summary.Deleted)
			if summary.Conflicted > 0 {
				a.hints.ShowError(fmt.Sprintf("%s — ⚠ %d conflict(s); press e to edit, m to resolve",
					msg, summary.Conflicted))
			} else {
				a.hints.ShowInfo(msg)
			}
		})
}

func (a *App) doLoadMoreLog() {
	if a.log.state == logLoading || a.cancelLogPage != nil {
		return
	}
	if a.log.state == logUnavailable {
		a.hints.ShowInfo("Log unavailable. Press R to retry.")
		return
	}
	oldest := a.log.OldestRevision()
	if oldest <= 1 {
		a.hints.ShowInfo("No more log entries")
		return
	}
	path := a.log.Path()
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelLogPage = cancel
	go func() {
		defer cancel()
		var entries []svn.LogEntry
		var err error
		if path != "" {
			entries, err = a.client.LogPathBefore(ctx, path, oldest, a.logLimit)
		} else {
			entries, err = a.client.LogBefore(ctx, oldest, a.logLimit)
		}
		if ctx.Err() != nil {
			return
		}
		a.app.QueueUpdateDraw(func() {
			if ctx.Err() != nil {
				return
			}
			a.cancelLogPage = nil
			if err != nil {
				a.reportError("log", err)
				return
			}
			if len(entries) == 0 {
				a.hints.ShowInfo("No more log entries")
				return
			}
			a.log.AppendEntries(entries)
			a.hints.ShowInfo(fmt.Sprintf("Loaded %d more log entries", len(entries)))
		})
	}()
}

func (a *App) doFileLog() {
	entry := a.files.SelectedEntry()
	if entry == nil {
		return
	}
	if entry.Status == svn.Untracked && !strings.HasSuffix(entry.Path, "/") {
		a.hints.ShowInfo("Untracked path has no SVN history")
		return
	}
	a.doFileLogFor(entry.Path)
}

// doFileLogPrompt is bound to L in the log panel: lets the user type a
// path (any path, even one that has no pending changes and therefore
// isn't shown in the Files panel). When fzf is on PATH it's used for
// fuzzy matching across the working-copy tree; otherwise a plain text
// PathPrompt is shown as a fallback.
func (a *App) doFileLogPrompt() {
	if fzfAvailable() {
		paths, picked, err := pickPathFuzzy(a.app, a.client.CWD(), false)
		if err != nil {
			a.reportError("fzf", err)
			// Fall back to the text prompt so the feature isn't dead
			// if fzf fails mid-session.
			a.doFileLogPromptText()
			return
		}
		if !picked || len(paths) == 0 {
			return
		}
		a.doFileLogFor(paths[0])
		return
	}
	a.doFileLogPromptText()
}

func (a *App) doFileLogPromptText() {
	a.modalActive = true
	PathPrompt(a.app, a.root, a.log.Path(), func(path string, cancelled bool) {
		a.modalActive = false
		if cancelled {
			return
		}
		if path == "" {
			a.doFileLogExit()
			return
		}
		a.doFileLogFor(path)
	})
}

// doFileLogFor switches the Log panel into path-filter mode for the
// given path, or exits path mode if it's already the active path.
func (a *App) doFileLogFor(path string) {
	if a.log.Path() == path {
		a.doFileLogExit()
		return
	}
	a.log.SetPathMode(path)
	a.reloadLog(true)
	a.setFocus(logPane)
}

func (a *App) doFileLogExit() {
	a.log.SetPathMode("")
	a.reloadLog(false)
}

func (a *App) doHelp() {
	a.modalActive = true
	HelpModal(a.app, a.root, func() {
		a.modalActive = false
	})
}

func (a *App) doFilter() {
	if fzfAvailable() {
		paths := a.files.AllPaths()
		if len(paths) == 0 {
			return
		}
		picked, ok, err := pickFromList(a.app, paths, "file> ")
		if err != nil {
			a.reportError("fzf", err)
			a.doFilterText()
			return
		}
		if !ok {
			return
		}
		a.files.JumpToPath(picked)
		a.hints.ShowInfo(fmt.Sprintf("Jumped to %s", picked))
		return
	}
	a.doFilterText()
}

func (a *App) doFilterText() {
	a.modalActive = true
	FilterPrompt(a.app, a.root, a.files.Filter(), func(pattern string, cancelled bool) {
		a.modalActive = false
		if cancelled {
			return
		}
		a.files.SetFilter(pattern)
		if pattern == "" {
			a.hints.ShowInfo("Filter cleared")
		} else {
			a.hints.ShowInfo(fmt.Sprintf("Filter: %q", pattern))
		}
	})
}

func (a *App) doEdit() {
	entry := a.files.SelectedEntry()
	if entry == nil {
		return
	}
	if entry.Status == svn.Deleted || entry.Status == svn.Missing {
		a.hints.ShowInfo("Cannot edit a deleted or missing file")
		return
	}
	if isDirectoryTarget(a.client.CWD(), entry.Path) {
		a.hints.ShowInfo("Cannot open a directory in editor")
		return
	}
	a.editFile(entry.Path, 0)
}

func (a *App) editFile(path string, line int) {
	bookmark := previewPosition{file: path, line: line}
	if !filepath.IsAbs(path) {
		absolute, err := filepath.Abs(filepath.Join(a.client.CWD(), path))
		if err != nil {
			a.reportError("edit", err)
			return
		}
		path = absolute
	}
	if err := editor.LaunchAt(a.app, path, line); err != nil {
		a.reportError("edit", err)
		return
	}
	if bookmark.line > 0 {
		a.previewResume = bookmark
	}
	// File content may have changed; drop its cached diff and refresh.
	a.stopPreview()
	a.diffs.clearFiles()
	a.refreshAsync()
}

func (a *App) doPreviewSearch() {
	a.modalActive = true
	SearchPrompt(a.app, a.root, a.preview.SearchTerm(), func(term string, cancelled bool) {
		a.modalActive = false
		// Return focus to the preview so n / N / Esc work immediately.
		a.setFocus(diffPane)
		if cancelled {
			return
		}
		n := a.preview.SetSearch(term)
		if term == "" {
			a.hints.ShowInfo("Preview search cleared")
			return
		}
		if n == 0 {
			a.hints.ShowError(fmt.Sprintf("No matches for %q", term))
			return
		}
		a.hints.ShowInfo(fmt.Sprintf("%d match(es) for %q — n/N next/prev, Esc clear", n, term))
	})
}

func (a *App) reportError(op string, err error) {
	msg := fmt.Sprintf("%s: %s", op, err.Error())
	logfile.Append(msg)
	a.hints.ShowError(msg)
}

func (a *App) updateHints() {
	switch a.focused {
	case filesPane:
		a.hints.Set([]Hint{
			{Key: "Space", Label: "mark"},
			{Key: "/", Label: "find"},
			{Key: "Enter", Label: "diff"},
			{Key: "c/C", Label: "commit"},
			{Key: "Tab", Label: "switch"},
			{Key: "?", Label: "help"},
			{Key: "q", Label: "quit"},
		})
	case logPane:
		a.hints.Set([]Hint{
			{Key: "M", Label: "more"},
			{Key: "L", Label: "file log"},
			{Key: "Enter", Label: "diff"},
			{Key: "Tab", Label: "switch"},
			{Key: "?", Label: "help"},
			{Key: "q", Label: "quit"},
		})
	case diffPane:
		a.hints.Set([]Hint{
			{Key: "j/k", Label: "move"},
			{Key: "[c/]c", Label: "hunk"},
			{Key: "e", Label: "open line"},
			{Key: "/", Label: "search"},
			{Key: "Tab", Label: "switch"},
			{Key: "?", Label: "help"},
			{Key: "q", Label: "quit"},
		})
	}
}

func (a *App) Run() error {
	logfile.Append(fmt.Sprintf("startup: cwd=%s log-limit=%d mouse=%v",
		a.client.CWD(), a.logLimit, os.Getenv("LAZYSVN_NO_MOUSE") == ""))
	entries, err := a.client.Status(context.Background())
	if err != nil {
		return err
	}
	a.files.SetEntries(entries)
	a.showEmptyPreview()

	a.layout = newPanelLayout(a.panels)
	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(a.newStatusBar(), 1, 0, false).
		AddItem(a.layout, 0, 1, true).
		AddItem(a.hints.View(), 1, 0, false)

	a.root = root
	a.app.SetRoot(root, true)
	a.setFocus(filesPane)
	a.app.SetInputCapture(a.globalKeys)
	// Keep a.focused in sync when the user clicks on a different panel.
	// Mouse capture runs on the event loop with no draw lock held, so
	// calling setFocus from here is safe (afterDraw is NOT — tview's
	// draw() holds Application.Lock() while invoking the callback, and
	// SetFocus tries to take the same non-reentrant lock → deadlock).
	a.app.SetMouseCapture(func(event *tcell.EventMouse, action tview.MouseAction) (*tcell.EventMouse, tview.MouseAction) {
		if a.modalActive || event == nil {
			return event, action
		}
		if action != tview.MouseLeftClick && action != tview.MouseLeftDown {
			return event, action
		}
		mx, my := event.Position()
		if a.app.GetFocus() == a.panels[a.focused].View() && !a.layout.InRect(mx, my) {
			return nil, action
		}
		for i, p := range a.panels {
			x, y, w, h := p.View().GetRect()
			if mx >= x && mx < x+w && my >= y && my < y+h {
				if a.focused != i {
					a.setFocus(i)
				}
				break
			}
		}
		return event, action
	})

	runCtx, cancelRun := context.WithCancel(context.Background())
	a.runCtx = runCtx
	defer func() {
		cancelRun()
		a.stopPreview()
		a.hints.Stop()
		for _, cancel := range []context.CancelFunc{a.cancelOp, a.cancelInfo, a.cancelStatus, a.cancelLog, a.cancelLogPage} {
			if cancel != nil {
				cancel()
			}
		}
	}()
	a.reloadInfo()
	a.reloadLog(false)
	return a.app.Run()
}

func (a *App) globalKeys(event *tcell.EventKey) *tcell.EventKey {
	if a.modalActive {
		return event
	}
	switch event.Key() {
	case tcell.KeyTab:
		a.cycleFocus(1)
		return nil
	case tcell.KeyBacktab:
		a.cycleFocus(-1)
		return nil
	case tcell.KeyEnter:
		if a.focused != diffPane && a.app.GetFocus() == a.panels[a.focused].View() {
			a.setFocus(diffPane)
			return nil
		}
	case tcell.KeyCtrlD:
		a.preview.ScrollHalfPageDown()
		return nil
	case tcell.KeyCtrlU:
		a.preview.ScrollHalfPageUp()
		return nil
	case tcell.KeyEscape:
		// Esc quits — but only as a fallback. Yield to anyone with a
		// pending Esc handler: log panel in path-mode, preview with an
		// active search, or a non-panel primitive like the spinner
		// modal whose own SetInputCapture wires Esc to cancel.
		cur := a.app.GetFocus()
		onPanel := false
		for _, p := range a.panels {
			if p.View() == cur {
				onPanel = true
				break
			}
		}
		if !onPanel {
			return event
		}
		if a.focused == logPane && a.log.Path() != "" {
			return event
		}
		if a.focused == diffPane && a.preview.SearchTerm() != "" {
			return event
		}
		a.app.Stop()
		return nil
	}
	switch event.Rune() {
	case 'q':
		a.app.Stop()
		return nil
	case 'R':
		a.refreshAsync()
		return nil
	case 'u':
		a.doUpdate()
		return nil
	case '?':
		a.doHelp()
		return nil
	}
	return event
}

func (a *App) cycleFocus(delta int) {
	next := (a.focused + delta + len(a.panels)) % len(a.panels)
	a.setFocus(next)
}

func (a *App) setFocus(idx int) {
	if a.focused < len(a.panels) {
		a.panels[a.focused].Blur()
	}
	a.focused = idx
	if a.layout != nil {
		a.layout.setActive(idx)
	}
	if idx != diffPane && idx != a.previewSource {
		a.previewSource = idx
		if idx == filesPane {
			if entry := a.files.SelectedEntry(); entry != nil && a.files.OnSelect != nil {
				a.files.OnSelect(*entry)
			}
		} else if entry := a.log.SelectedEntry(); entry != nil && a.log.OnSelect != nil {
			a.log.OnSelect(*entry)
		}
		a.showEmptyPreview()
	}
	a.panels[a.focused].Focus()
	a.app.SetFocus(a.panels[a.focused].View())
	a.updateHints()
}

func (a *App) showEmptyPreview() {
	if a.previewSource == filesPane && a.files.SelectedEntry() == nil {
		a.stopPreview()
		a.previewResume = previewPosition{}
		a.showPreviewMessage("", "No working-copy changes to preview")
	}
	if a.previewSource == logPane && a.log.SelectedEntry() == nil {
		a.stopPreview()
		message := "No log entries to preview"
		switch a.log.state {
		case logLoading:
			message = "Loading log…"
		case logUnavailable:
			message = "Log unavailable. Press R to retry."
		}
		a.showPreviewMessage(a.log.Path(), message)
	}
}

// Refreshes share neither their completion nor their errors. A newer request
// supersedes older work for the same panel.
func (a *App) refreshAsync() {
	a.reloadInfo()
	a.reloadStatus()
	a.reloadLog(false)
}

func (a *App) reloadInfo() {
	if a.cancelInfo != nil {
		a.cancelInfo()
	}
	parent := a.runCtx
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	a.cancelInfo = cancel
	go func() {
		defer cancel()
		info, err := a.client.Info(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			logfile.Append(fmt.Sprintf("info: %v", err))
			return
		}
		a.app.QueueUpdateDraw(func() {
			if ctx.Err() != nil {
				return
			}
			a.cancelInfo = nil
			a.wcInfo = info
		})
	}()
}

func (a *App) reloadStatus() {
	if a.cancelStatus != nil {
		a.cancelStatus()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelStatus = cancel
	go func() {
		defer cancel()
		entries, err := a.client.Status(ctx)
		if ctx.Err() != nil {
			return
		}
		a.app.QueueUpdateDraw(func() {
			if ctx.Err() != nil {
				return
			}
			a.cancelStatus = nil
			if err != nil {
				a.reportError("status", err)
				return
			}
			if a.previewSource == filesPane {
				a.stopPreview()
			}
			a.diffs.clearFiles()
			a.files.SetEntries(entries)
			if a.previewSource == filesPane {
				a.showEmptyPreview()
			}
		})
	}()
}

func (a *App) reloadLog(announcePath bool) {
	if a.cancelLog != nil {
		a.cancelLog()
	}
	if a.cancelLogPage != nil {
		a.cancelLogPage()
		a.cancelLogPage = nil
	}
	path := a.log.Path()
	a.log.setState(logLoading)
	if a.previewSource == logPane {
		a.showEmptyPreview()
	}
	ctx, cancel := context.WithCancel(context.Background())
	a.cancelLog = cancel
	go func() {
		defer cancel()
		var entries []svn.LogEntry
		var err error
		if path == "" {
			entries, err = a.client.Log(ctx, a.logLimit)
		} else {
			entries, err = a.client.LogPath(ctx, path, a.logLimit)
		}
		if ctx.Err() != nil {
			return
		}
		a.app.QueueUpdateDraw(func() {
			if ctx.Err() != nil {
				return
			}
			a.cancelLog = nil
			if err != nil {
				a.log.setState(logUnavailable)
				if a.previewSource == logPane {
					a.showEmptyPreview()
					a.reportError("log", err)
				} else {
					logfile.Append(fmt.Sprintf("log: %v", err))
				}
				return
			}
			a.log.setState(logReady)
			a.log.SetEntries(entries)
			if a.previewSource == logPane {
				a.showEmptyPreview()
				if announcePath {
					a.hints.ShowInfo(fmt.Sprintf("Filtered log to %s (%d entries) — Esc to exit", path, len(entries)))
				}
			}
		})
	}()
}

func entriesToPaths(entries []svn.FileEntry) []string {
	paths := make([]string, len(entries))
	for i, e := range entries {
		paths[i] = e.Path
	}
	return paths
}

func diffOrEmpty(diff string) string {
	if diff == "" {
		return "(no changes)"
	}
	return diff
}
