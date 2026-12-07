package ui

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/maiyangzhan/lazysvn/internal/svn"
)

type FilesPanel struct {
	list         *tview.List
	all          []svn.FileEntry // full sorted list
	entries      []svn.FileEntry // filtered view actually displayed
	filter       string          // lowercase substring, empty = no filter
	marks        map[string]bool
	statusCounts map[svn.Status]int
	OnSelect     func(entry svn.FileEntry)
	OnAction     func(key rune)
}

func NewFilesPanel() *FilesPanel {
	p := &FilesPanel{marks: map[string]bool{}}
	l := tview.NewList()
	l.ShowSecondaryText(false)
	l.SetHighlightFullLine(true)
	l.SetBorder(true)
	l.SetTitle(" Files ")
	l.SetTitleColor(tcell.ColorSilver)
	l.SetBorderColor(tcell.ColorGray)
	l.SetChangedFunc(func(index int, _, _ string, _ rune) {
		if p.OnSelect != nil && index >= 0 && index < len(p.entries) {
			p.OnSelect(p.entries[index])
		}
	})
	l.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		switch event.Rune() {
		case 'j':
			return tcell.NewEventKey(tcell.KeyDown, 0, tcell.ModNone)
		case 'k':
			return tcell.NewEventKey(tcell.KeyUp, 0, tcell.ModNone)
		case 'g':
			return tcell.NewEventKey(tcell.KeyHome, 0, tcell.ModNone)
		case 'G':
			return tcell.NewEventKey(tcell.KeyEnd, 0, tcell.ModNone)
		case ' ':
			p.ToggleMark()
			return nil
		case '/', 'c', 'C', 'r', 'a', 'x', 'X', 'm', 'e', 'L':
			if p.OnAction != nil {
				p.OnAction(event.Rune())
			}
			return nil
		}
		return event
	})
	p.list = l
	return p
}

func (p *FilesPanel) View() tview.Primitive {
	return p.list
}

func (p *FilesPanel) Filter() string {
	return p.filter
}

// SetFilter applies a case-insensitive substring filter on Path. Empty
// string clears the filter.
func (p *FilesPanel) SetFilter(s string) {
	p.filter = strings.ToLower(strings.TrimSpace(s))
	p.render()
}

func (p *FilesPanel) ToggleMark() {
	idx := p.list.GetCurrentItem()
	if idx < 0 || idx >= len(p.entries) {
		return
	}
	path := p.entries[idx].Path
	if p.marks[path] {
		delete(p.marks, path)
	} else {
		p.marks[path] = true
	}
	p.renderItem(idx)
	if idx+1 < len(p.entries) {
		p.list.SetCurrentItem(idx + 1)
	}
}

func (p *FilesPanel) ClearMarks() {
	if len(p.marks) == 0 {
		return
	}
	marks := p.marks
	p.marks = map[string]bool{}
	for i, entry := range p.entries {
		if marks[entry.Path] {
			p.renderItem(i)
		}
	}
}

func (p *FilesPanel) HasMarks() bool {
	return p.MarkCount() > 0
}

// MarkCount includes marks on entries hidden by the filter.
func (p *FilesPanel) MarkCount() int {
	return len(p.marks)
}

// StatusCounts returns the counts from the last SVN status, including entries
// hidden by the filter and excluding synthesized directories. Treat it as read-only.
func (p *FilesPanel) StatusCounts() map[svn.Status]int {
	return p.statusCounts
}

// MarkedOrCurrent returns all marked entries in panel order, including entries
// hidden by the filter. With no marks it returns the current entry.
func (p *FilesPanel) MarkedOrCurrent() []svn.FileEntry {
	if len(p.marks) > 0 {
		var result []svn.FileEntry
		for _, e := range p.all {
			if p.marks[e.Path] {
				result = append(result, e)
			}
		}
		return result
	}
	if e := p.SelectedEntry(); e != nil {
		return []svn.FileEntry{*e}
	}
	return nil
}

func (p *FilesPanel) SetEntries(entries []svn.FileEntry) {
	p.statusCounts = make(map[svn.Status]int)
	for _, entry := range entries {
		p.statusCounts[entry.Status]++
	}
	entries = withSynthesizedDirs(entries)
	slices.SortFunc(entries, func(a, b svn.FileEntry) int {
		if order := statusOrder(a.Status) - statusOrder(b.Status); order != 0 {
			return order
		}
		return strings.Compare(a.Path, b.Path)
	})
	p.all = entries
	if len(p.marks) > 0 {
		// Keep marks for entries that still exist, including hidden ones.
		marks := make(map[string]bool, len(p.marks))
		for _, entry := range entries {
			if p.marks[entry.Path] {
				marks[entry.Path] = true
			}
		}
		p.marks = marks
	}
	p.render()
}

// withSynthesizedDirs adds a row per ancestor directory of every file
// entry, with the directory's status set to its highest-priority child. Synthesized
// dir paths end in "/" to distinguish them and to sort just before
// their children. Lets the user mark a directory and run commit /
// revert / etc. on the whole subtree.
func withSynthesizedDirs(files []svn.FileEntry) []svn.FileEntry {
	existing := make(map[string]bool, len(files))
	for _, f := range files {
		existing[strings.TrimSuffix(f.Path, "/")] = true
	}
	worst := map[string]svn.Status{}
	for _, f := range files {
		// don't re-synthesize from already-dir entries (defensive)
		if strings.HasSuffix(f.Path, "/") {
			continue
		}
		order := statusOrder(f.Status)
		for dir := path.Dir(f.Path); dir != "." && dir != "/" && dir != ""; dir = path.Dir(dir) {
			if cur, ok := worst[dir]; ok && statusOrder(cur) <= order {
				// This status or a worse one already reached every ancestor.
				break
			}
			worst[dir] = f.Status
		}
	}
	out := make([]svn.FileEntry, 0, len(files)+len(worst))
	out = append(out, files...)
	for d, s := range worst {
		if existing[d] {
			continue
		}
		out = append(out, svn.FileEntry{Path: d + "/", Status: s})
	}
	return out
}

func (p *FilesPanel) render() {
	curPath := ""
	if prev := p.SelectedEntry(); prev != nil {
		curPath = prev.Path
	}
	prevIdx := p.list.GetCurrentItem()

	if p.filter == "" {
		p.entries = p.all
	} else {
		filtered := make([]svn.FileEntry, 0, len(p.all))
		for _, e := range p.all {
			if strings.Contains(strings.ToLower(e.Path), p.filter) {
				filtered = append(filtered, e)
			}
		}
		p.entries = filtered
	}

	p.list.Clear()
	for _, e := range p.entries {
		p.list.AddItem(p.formatLabel(e), "", 0, nil)
	}

	if p.filter == "" {
		p.list.SetTitle(" Files ")
	} else {
		p.list.SetTitle(fmt.Sprintf(" Files (%d/%d, filter: %q) ", len(p.entries), len(p.all), p.filter))
	}

	newIdx := -1
	if curPath != "" {
		for i, e := range p.entries {
			if e.Path == curPath {
				newIdx = i
				break
			}
		}
	}
	if newIdx < 0 {
		newIdx = prevIdx
		if newIdx >= len(p.entries) {
			newIdx = len(p.entries) - 1
		}
	}
	if newIdx >= 0 {
		p.list.SetCurrentItem(newIdx)
	}
}

func (p *FilesPanel) formatLabel(e svn.FileEntry) string {
	mark := " "
	if p.marks[e.Path] {
		mark = "◆"
	}
	escaped := tview.Escape(e.Path)
	if strings.HasSuffix(e.Path, "/") {
		// Synthesized directory row — color the path blue so the user
		// can tell it from a regular file at a glance. Status letter is
		// the worst of the directory's children.
		return mark + " [" + statusColor(e.Status) + "]" + statusLetter(e.Status) + "[-]  [blue]" + escaped + "[-]"
	}
	label := mark + " [" + statusColor(e.Status) + "]" + statusLetter(e.Status) + "[-]  " + escaped
	if e.Changelist != "" {
		label += " [grey](" + tview.Escape(e.Changelist) + ")[-]"
	}
	return label
}

func (p *FilesPanel) renderItem(idx int) {
	if idx < 0 || idx >= len(p.entries) {
		return
	}
	p.list.SetItemText(idx, p.formatLabel(p.entries[idx]), "")
}

func (p *FilesPanel) SelectedEntry() *svn.FileEntry {
	idx := p.list.GetCurrentItem()
	if idx < 0 || idx >= len(p.entries) {
		return nil
	}
	return &p.entries[idx]
}

// AllPaths returns the path of every entry in the panel (including
// synthesized directory rows), regardless of any active filter.
func (p *FilesPanel) AllPaths() []string {
	out := make([]string, 0, len(p.all))
	for _, e := range p.all {
		out = append(out, e.Path)
	}
	return out
}

// JumpToPath clears any active filter and moves the cursor to the
// entry matching the given path. No-op if the path isn't in the panel.
func (p *FilesPanel) JumpToPath(target string) {
	if p.filter != "" {
		p.filter = ""
		p.render()
	}
	for i, e := range p.entries {
		if e.Path == target {
			p.list.SetCurrentItem(i)
			return
		}
	}
}

func (p *FilesPanel) Focus() {
	p.list.SetBorderColor(tcell.ColorAqua)
	p.list.SetTitleColor(tcell.ColorAqua)
}

func (p *FilesPanel) Blur() {
	p.list.SetBorderColor(tcell.ColorGray)
	p.list.SetTitleColor(tcell.ColorSilver)
}

func statusLetter(s svn.Status) string {
	switch s {
	case svn.Modified:
		return "M"
	case svn.Added:
		return "A"
	case svn.Deleted:
		return "D"
	case svn.Untracked:
		return "?"
	case svn.Conflicted:
		return "C"
	case svn.PropertyModified:
		return "P"
	case svn.Missing:
		return "!"
	case svn.Replaced:
		return "R"
	case svn.TreeConflicted:
		return "T"
	default:
		return " "
	}
}

func statusColor(s svn.Status) string {
	switch s {
	case svn.Modified, svn.PropertyModified, svn.Replaced:
		return "yellow"
	case svn.Added:
		return "green"
	case svn.Deleted, svn.Conflicted, svn.Missing, svn.TreeConflicted:
		return "red"
	case svn.Untracked:
		return "grey"
	default:
		return "white"
	}
}

func statusOrder(s svn.Status) int {
	switch s {
	case svn.TreeConflicted:
		return 0
	case svn.Conflicted:
		return 1
	case svn.Missing:
		return 2
	case svn.Modified:
		return 3
	case svn.PropertyModified:
		return 4
	case svn.Replaced:
		return 5
	case svn.Added:
		return 6
	case svn.Deleted:
		return 7
	case svn.Untracked:
		return 8
	default:
		return 9
	}
}
