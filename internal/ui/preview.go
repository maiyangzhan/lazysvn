package ui

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

type PreviewPanel struct {
	view *previewTextView

	rawText    string
	searchTerm string
	matchRows  []int
	currentHit int

	heading      string
	sourceLines  []int
	hunks        []diffHunk
	cursorRow    int
	hunkPrefix   rune
	jumpToSource bool

	OnSearchPrompt    func() // user pressed '/' while preview is focused
	OnSearchClear     func() // user pressed Esc while a search is active
	OnEditLine        func(line int)
	OnEditUnavailable func()
}

type previewTextView struct {
	*tview.TextView
	panel *PreviewPanel
}

func (v *previewTextView) Draw(screen tcell.Screen) {
	v.panel.keepCursorVisible()
	v.TextView.Draw(screen)
	if len(v.panel.sourceLines) == 0 {
		return
	}
	x, y, width, height := v.GetInnerRect()
	top, _ := v.GetScrollOffset()
	row := v.panel.cursorRow - top
	if width <= 0 || row < 0 || row >= height {
		return
	}
	color := tcell.ColorSilver
	if v.HasFocus() {
		color = tcell.ColorAqua
	}
	screen.Put(x-2, y+row, "▸", tcell.StyleDefault.Foreground(color).Bold(true))
}

func (v *previewTextView) MouseHandler() func(tview.MouseAction, *tcell.EventMouse, func(tview.Primitive)) (bool, tview.Primitive) {
	handler := v.TextView.MouseHandler()
	return func(action tview.MouseAction, event *tcell.EventMouse, setFocus func(tview.Primitive)) (bool, tview.Primitive) {
		// TextView focuses itself on click. Keep the enclosing primitive
		// focused so the application's pane navigation still sees it.
		return handler(action, event, func(p tview.Primitive) {
			if p == v.TextView {
				p = v
			}
			setFocus(p)
		})
	}
}

func NewPreviewPanel() *PreviewPanel {
	tv := tview.NewTextView()
	tv.SetDynamicColors(true)
	tv.SetRegions(true)
	tv.SetBorder(true)
	tv.SetBorderPadding(0, 0, 2, 0)
	tv.SetTitle(" Diff ")
	tv.SetBorderColor(tcell.ColorGray)
	tv.SetTitleColor(tcell.ColorSilver)
	tv.SetScrollable(true)
	tv.SetWrap(false)
	p := &PreviewPanel{}
	p.view = &previewTextView{TextView: tv, panel: p}
	tv.SetInputCapture(func(event *tcell.EventKey) *tcell.EventKey {
		prefix := p.hunkPrefix
		p.hunkPrefix = 0
		switch event.Rune() {
		case '[', ']':
			p.hunkPrefix = event.Rune()
			return nil
		case 'c':
			switch prefix {
			case '[':
				p.moveHunk(-1)
				return nil
			case ']':
				p.moveHunk(1)
				return nil
			}
		case 'e':
			p.editCurrentLine()
			return nil
		case '/':
			if p.OnSearchPrompt != nil {
				p.OnSearchPrompt()
			}
			return nil
		case 'n':
			p.NextMatch()
			return nil
		case 'N':
			p.PrevMatch()
			return nil
		case 'j':
			p.selectRow(p.cursorRow + 1)
			return nil
		case 'k':
			p.selectRow(p.cursorRow - 1)
			return nil
		case 'g':
			p.selectRow(0)
			return nil
		case 'G':
			p.selectRow(len(p.sourceLines) - 1)
			return nil
		case 'h':
			p.scrollHorizontal(-4)
			return nil
		case 'l':
			p.scrollHorizontal(4)
			return nil
		case '0':
			p.scrollHorizontalTo(0)
			return nil
		}
		switch event.Key() {
		case tcell.KeyUp:
			p.selectRow(p.cursorRow - 1)
			return nil
		case tcell.KeyDown:
			p.selectRow(p.cursorRow + 1)
			return nil
		case tcell.KeyLeft:
			p.scrollHorizontal(-4)
			return nil
		case tcell.KeyRight:
			p.scrollHorizontal(4)
			return nil
		case tcell.KeyHome:
			p.selectRow(0)
			return nil
		case tcell.KeyEnd:
			p.selectRow(len(p.sourceLines) - 1)
			return nil
		case tcell.KeyPgUp, tcell.KeyCtrlB:
			_, _, _, height := p.view.GetInnerRect()
			p.scrollCursorBy(-max(height, 1))
			return nil
		case tcell.KeyPgDn, tcell.KeyCtrlF:
			_, _, _, height := p.view.GetInnerRect()
			p.scrollCursorBy(max(height, 1))
			return nil
		}
		if event.Key() == tcell.KeyEscape && p.searchTerm != "" {
			p.ClearSearch()
			if p.OnSearchClear != nil {
				p.OnSearchClear()
			}
			return nil
		}
		return event
	})
	tv.SetMouseCapture(func(action tview.MouseAction, event *tcell.EventMouse) (tview.MouseAction, *tcell.EventMouse) {
		x, y := event.Position()
		if !tv.InRect(x, y) {
			return action, event
		}
		switch action {
		case tview.MouseScrollUp:
			p.scrollCursorBy(-1)
			return tview.MouseConsumed, nil
		case tview.MouseScrollDown:
			p.scrollCursorBy(1)
			return tview.MouseConsumed, nil
		case tview.MouseLeftDown:
			p.hunkPrefix = 0
			left, top, width, height := tv.GetInnerRect()
			if x >= left-2 && x < left+width && y >= top && y < top+height {
				row, _ := tv.GetScrollOffset()
				row += y - top
				if row < len(p.sourceLines) {
					p.selectRow(row)
				}
			}
		case tview.MouseLeftClick:
			// Clicking selects a row without toggling the active text-search match.
			return tview.MouseConsumed, nil
		}
		return action, event
	})
	return p
}

func (p *PreviewPanel) View() tview.Primitive {
	return p.view
}

func (p *PreviewPanel) Focus() {
	p.view.SetBorderColor(tcell.ColorAqua)
	p.view.SetTitleColor(tcell.ColorAqua)
}

func (p *PreviewPanel) Blur() {
	p.hunkPrefix = 0
	p.view.SetBorderColor(tcell.ColorGray)
	p.view.SetTitleColor(tcell.ColorSilver)
}

func (p *PreviewPanel) ScrollHalfPageDown() {
	_, _, _, height := p.view.GetInnerRect()
	p.scrollCursorBy(max(height/2, 1))
}

func (p *PreviewPanel) ScrollHalfPageUp() {
	_, _, _, height := p.view.GetInnerRect()
	p.scrollCursorBy(-max(height/2, 1))
}

func (p *PreviewPanel) SetContent(text string) {
	p.SetDiff(text, "", false)
}

// SetDiff displays a labeled diff. Allow source jumps only for a local file.
func (p *PreviewPanel) SetDiff(text, heading string, jumpToSource bool) {
	p.rawText = text
	p.heading = tview.Escape(heading)
	p.sourceLines, p.hunks = parseDiffRows(text)
	if strings.HasSuffix(text, "\n") && len(p.sourceLines) > 0 {
		p.sourceLines = p.sourceLines[:len(p.sourceLines)-1]
	}
	p.jumpToSource = jumpToSource
	p.cursorRow = 0
	p.hunkPrefix = 0
	p.updateTitle()
	// Preserve any active search across content updates so the user
	// can navigate panel selections while keeping their query alive.
	p.applyContent()
	if len(p.matchRows) == 0 {
		p.view.Highlight().ScrollToBeginning()
	} else {
		// keep current hit if still valid; otherwise jump to first.
		if p.currentHit < 0 || p.currentHit >= len(p.matchRows) {
			p.currentHit = 0
		}
		p.showMatch()
	}
}

// RestoreLine selects a working-copy line after the diff has been refreshed.
// If that line is no longer in the diff, choose the closest mapped line,
// preferring the earlier source line when the distance is the same.
func (p *PreviewPanel) RestoreLine(line int) bool {
	if !p.jumpToSource || line <= 0 {
		return false
	}
	nearestRow, nearestDistance := -1, 0
	for row, source := range p.sourceLines {
		if source <= 0 {
			continue
		}
		if source == line {
			nearestRow = row
			break
		}
		distance := max(source-line, line-source)
		if nearestRow < 0 || distance < nearestDistance ||
			(distance == nearestDistance && source < p.sourceLines[nearestRow]) {
			nearestRow, nearestDistance = row, distance
		}
	}
	if nearestRow < 0 {
		return false
	}
	p.selectRow(nearestRow)
	return true
}

// CanEditLine reports whether the selected row maps to an editable local line.
func (p *PreviewPanel) CanEditLine() bool {
	return p.jumpToSource && p.sourceLine() > 0
}

func (p *PreviewPanel) sourceLine() int {
	if len(p.sourceLines) == 0 {
		return 0
	}
	return p.sourceLines[p.cursorRow]
}

func (p *PreviewPanel) editCurrentLine() {
	if p.CanEditLine() {
		if p.OnEditLine != nil {
			p.OnEditLine(p.sourceLine())
		}
	} else if p.OnEditUnavailable != nil {
		p.OnEditUnavailable()
	}
}

func (p *PreviewPanel) selectRow(row int) {
	if len(p.sourceLines) == 0 {
		return
	}
	p.cursorRow = min(max(row, 0), len(p.sourceLines)-1)
	p.keepCursorVisible()
	p.updateTitle()
}

func (p *PreviewPanel) scrollHorizontal(delta int) {
	top, col := p.view.GetScrollOffset()
	p.view.ScrollTo(top, max(0, col+delta))
}

func (p *PreviewPanel) scrollHorizontalTo(col int) {
	top, _ := p.view.GetScrollOffset()
	p.view.ScrollTo(top, max(0, col))
}

func (p *PreviewPanel) scrollCursorBy(delta int) {
	p.hunkPrefix = 0
	_, _, _, height := p.view.GetInnerRect()
	top, col := p.view.GetScrollOffset()
	lastTop := max(0, len(p.sourceLines)-max(height, 1))
	p.view.ScrollTo(min(max(0, top+delta), lastTop), col)
	p.selectRow(p.cursorRow + delta)
}

func (p *PreviewPanel) keepCursorVisible() {
	_, _, _, height := p.view.GetInnerRect()
	if height <= 0 || len(p.sourceLines) == 0 {
		return
	}
	top, col := p.view.GetScrollOffset()
	if p.cursorRow < top {
		p.view.ScrollTo(p.cursorRow, col)
	} else if p.cursorRow >= top+height {
		p.view.ScrollTo(p.cursorRow-height+1, col)
	}
}

func (p *PreviewPanel) moveHunk(step int) {
	index := sort.Search(len(p.hunks), func(i int) bool {
		row := p.hunks[i].targetRow
		if step < 0 {
			return row >= p.cursorRow
		}
		return row > p.cursorRow
	})
	if step < 0 {
		index--
	}
	if index >= 0 && index < len(p.hunks) {
		p.selectRow(p.hunks[index].targetRow)
	}
}

func (p *PreviewPanel) updateTitle() {
	title := " Diff"
	if p.heading != "" {
		title += " · " + p.heading
	}
	next := sort.Search(len(p.hunks), func(i int) bool { return p.hunks[i].row > p.cursorRow })
	if next > 0 && p.cursorRow < p.hunks[next-1].endRow {
		title += fmt.Sprintf(" · Hunk %d/%d", next, len(p.hunks))
	}
	if line := p.sourceLine(); line > 0 {
		title += fmt.Sprintf(" · L%d", line)
	}
	p.view.SetTitle(title + " ")
}

// SetSearch applies a substring search (case-insensitive). Empty term
// clears the search. Returns the number of matches found.
func (p *PreviewPanel) SetSearch(term string) int {
	p.searchTerm = term
	p.applyContent()
	p.currentHit = 0
	if len(p.matchRows) == 0 {
		p.view.Highlight()
		return 0
	}
	p.showMatch()
	return len(p.matchRows)
}

func (p *PreviewPanel) ClearSearch() {
	p.SetSearch("")
}

// SearchTerm returns the active search query, "" when none.
func (p *PreviewPanel) SearchTerm() string {
	return p.searchTerm
}

// MatchInfo returns (current, total) with current 1-based; (0, 0) when
// there is no active search or no matches.
func (p *PreviewPanel) MatchInfo() (int, int) {
	if len(p.matchRows) == 0 {
		return 0, 0
	}
	return p.currentHit + 1, len(p.matchRows)
}

func (p *PreviewPanel) NextMatch() {
	if len(p.matchRows) == 0 {
		return
	}
	p.currentHit = (p.currentHit + 1) % len(p.matchRows)
	p.showMatch()
}

func (p *PreviewPanel) PrevMatch() {
	if len(p.matchRows) == 0 {
		return
	}
	p.currentHit = (p.currentHit - 1 + len(p.matchRows)) % len(p.matchRows)
	p.showMatch()
}

func (p *PreviewPanel) showMatch() {
	row := p.matchRows[p.currentHit]
	p.selectRow(row)
	_, _, _, height := p.view.GetInnerRect()
	_, col := p.view.GetScrollOffset()
	p.view.ScrollTo(max(0, row-height/2), col)
	p.view.Highlight(fmt.Sprintf("m%d", p.currentHit))
}

func (p *PreviewPanel) applyContent() {
	rendered, rows := renderDiff(p.rawText, p.searchTerm)
	p.matchRows = rows
	p.view.SetText(rendered)
}

// renderDiff colorizes a diff and, if searchTerm is non-empty, wraps
// each case-insensitive match in a unique tview region tag ("m0", "m1",
// ...). Returns the rendered text and the row of each match.
func renderDiff(text, searchTerm string) (string, []int) {
	if text == "" {
		return "", nil
	}
	lowerTerm := strings.ToLower(searchTerm)
	var buf strings.Builder
	buf.Grow(len(text))
	region := [25]byte{'[', '"', 'm'}
	var matchRows []int
	row := -1
	for line := range strings.SplitSeq(text, "\n") {
		row++
		openTag, closeTag := diffLineColor(line)
		buf.WriteString(openTag)
		if searchTerm == "" {
			writeEscapedDiffText(&buf, line)
			buf.WriteString(closeTag)
			buf.WriteByte('\n')
			continue
		}
		lowerLine := strings.ToLower(line)
		i := strings.Index(lowerLine, lowerTerm)
		// Lowercasing some Unicode runes changes their byte widths. ASCII
		// and unchanged lines can use the lowercase byte offsets directly.
		mapOffsets := i >= 0 && lowerLine != line && strings.ContainsFunc(line, func(r rune) bool {
			return r >= utf8.RuneSelf
		})
		lowerCursor := 0
		cursor := 0
		for i >= 0 {
			lowerStart := lowerCursor + i
			lowerEnd := lowerStart + len(lowerTerm)
			start, end := lowerStart, lowerEnd
			if mapOffsets {
				start = cursor + originalByteOffset(line[cursor:], lowerLine[lowerCursor:lowerStart])
				end = start + originalByteOffset(line[start:], lowerLine[lowerStart:lowerEnd])
			}
			writeEscapedDiffText(&buf, line[cursor:start])
			// close active color so the region highlight reads cleanly,
			// then reopen after the match.
			buf.WriteString(closeTag)
			tag := strconv.AppendInt(region[:3], int64(len(matchRows)), 10)
			buf.Write(append(tag, '"', ']'))
			writeEscapedDiffText(&buf, line[start:end])
			buf.WriteString(`[""]`)
			buf.WriteString(openTag)
			matchRows = append(matchRows, row)
			cursor, lowerCursor = end, lowerEnd
			i = strings.Index(lowerLine[lowerCursor:], lowerTerm)
		}
		writeEscapedDiffText(&buf, line[cursor:])
		buf.WriteString(closeTag)
		buf.WriteByte('\n')
	}
	return buf.String(), matchRows
}

// Lowercasing maps each rune to one rune, so rune counts still align with the
// original line even when the corresponding UTF-8 widths differ.
func originalByteOffset(text, lowerPrefix string) int {
	count := utf8.RuneCountInString(lowerPrefix)
	for offset := range text {
		if count == 0 {
			return offset
		}
		count--
	}
	return len(text)
}

func writeEscapedDiffText(buf *strings.Builder, text string) {
	// tview only escapes bracketed tags.
	if strings.ContainsRune(text, '[') {
		text = tview.Escape(text)
	}
	buf.WriteString(text)
}

// diffLineColor returns the (open, close) tview color tags appropriate
// for a diff line — driven by the leading marker characters.
func diffLineColor(line string) (string, string) {
	switch {
	case strings.HasPrefix(line, "+++") || strings.HasPrefix(line, "---"):
		return "[white::b]", "[-::-]"
	case strings.HasPrefix(line, "+"):
		return "[green]", "[-]"
	case strings.HasPrefix(line, "-"):
		return "[red]", "[-]"
	case strings.HasPrefix(line, "@@"):
		return "[cyan]", "[-]"
	case strings.HasPrefix(line, "Index:") || strings.HasPrefix(line, "====="):
		return "[grey]", "[-]"
	default:
		return "", ""
	}
}
