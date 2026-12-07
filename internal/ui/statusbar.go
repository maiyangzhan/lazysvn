package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/maiyangzhan/lazysvn/internal/svn"
)

func (a *App) newStatusBar() *tview.TextView {
	bar := tview.NewTextView().SetDynamicColors(true).SetWrap(false).SetScrollable(false)
	bar.SetBackgroundColor(tcell.ColorBlack)
	cwd := a.client.CWD()
	if absolute, err := filepath.Abs(cwd); err == nil {
		cwd = absolute
	}
	name := tview.Escape(filepath.Base(cwd))

	a.app.SetBeforeDrawFunc(func(tcell.Screen) bool {
		line := a.statusLine(name)
		if bar.GetText(false) != line {
			bar.SetText(line)
		}
		return false
	})
	return bar
}

func (a *App) statusLine(workCopy string) string {
	const gap = "  "
	panel := [...]string{"Files", "Log", "Diff"}[a.focused]
	counts := a.files.StatusCounts()
	parts := []string{" [::b]" + panel + "[-::-]"}
	for _, status := range [...]svn.Status{
		svn.TreeConflicted, svn.Conflicted, svn.Missing, svn.Modified, svn.PropertyModified,
		svn.Replaced, svn.Added, svn.Deleted, svn.Untracked, svn.Unknown,
	} {
		if count := counts[status]; count > 0 {
			label := statusLetter(status)
			if status == svn.Unknown {
				label = "other "
			}
			parts = append(parts, fmt.Sprintf("[%s]%s%d[-]", statusColor(status), label, count))
		}
	}
	if len(parts) == 1 {
		parts = append(parts, "Clean working copy")
	}
	parts = append(parts, fmt.Sprintf("%d marked", a.files.MarkCount()), workCopy)
	if a.wcInfo.RelativeURL != "" {
		loc := tview.Escape(a.wcInfo.RelativeURL)
		if a.wcInfo.Revision > 0 {
			loc += fmt.Sprintf("@r%d", a.wcInfo.Revision)
		}
		parts = append(parts, "[cyan]"+loc+"[-]")
	} else if a.wcInfo.Revision > 0 {
		parts = append(parts, fmt.Sprintf("[cyan]r%d[-]", a.wcInfo.Revision))
	}
	return strings.Join(parts, gap)
}
