package ui

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"

	"github.com/maiyangzhan/lazysvn/internal/svn"
)

func TestRenderDiffEscapingAndSearch(t *testing.T) {
	const text = "--- a/source\n+x [0] MATCH [red] match\n context\n"
	const header = "[white::b]--- a/source[-::-]\n"
	const tail = " context\n\n"
	rendered, matches := renderDiff(text, "")
	if want := header + "[green]+x [0[] MATCH [red[] match[-]\n" + tail; rendered != want || len(matches) != 0 {
		t.Fatalf("without search got (%q, %v), want (%q, no rows)", rendered, matches, want)
	}

	rendered, matches = renderDiff(text, "match")
	const highlighted = "[green]+x [0[] [-][\"m0\"]MATCH[\"\"][green] [red[] [-][\"m1\"]match[\"\"][green][-]\n"
	if want := header + highlighted + tail; rendered != want || !slices.Equal(matches, []int{1, 1}) {
		t.Fatalf("with search got (%q, %v), want (%q, rows [1 1])", rendered, matches, want)
	}
}

func TestRenderDiffSearchPreservesUnicodeText(t *testing.T) {
	for _, tc := range []struct {
		name string
		text string
		term string
		want string
	}{
		{"Unicode source", "K K", "k", `["m0"]K[""] ["m1"]K[""]`},
		{"Unicode query", "KK", "K", `["m0"]K[""]["m1"]K[""]`},
		{"balanced width changes", "KȺȺ", "ⱥ", `K["m0"]Ⱥ[""]["m1"]Ⱥ[""]`},
		{"invalid UTF-8", "\xffKK", "k", "\xff" + `["m0"]K[""]["m1"]K[""]`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rendered, matches := renderDiff(tc.text, tc.term)
			if want := tc.want + "\n"; rendered != want || !slices.Equal(matches, []int{0, 0}) {
				t.Fatalf("got (%q, %v), want (%q, rows [0 0])", rendered, matches, want)
			}
		})
	}
}

func TestPreviewHunkNavigationAndEditing(t *testing.T) {
	const text = "Index: sample.txt\n@@ -3,2 +3,2 @@\n near\n-before\n+after\n" +
		"@@ -20,2 +20,3 @@\n same\n-old\n+needle A\n+needle B\n"
	preview := NewPreviewPanel()
	preview.view.SetRect(0, 0, 60, 6)
	var edited []int
	var unavailable int
	preview.OnEditLine = func(line int) { edited = append(edited, line) }
	preview.OnEditUnavailable = func() { unavailable++ }
	press := func(keys string) {
		for _, key := range keys {
			preview.view.GetInputCapture()(tcell.NewEventKey(tcell.KeyRune, key, tcell.ModNone))
		}
	}

	preview.SetDiff(text, "sample.txt", true)
	press("e]ce")    // Metadata, first addition at 4.
	press("keke")    // Deletion, then preceding context at 3.
	press("]c]ceje") // Same hunk from context, then second hunk's two additions.
	if title := preview.view.GetTitle(); !strings.Contains(title, "sample.txt") ||
		!strings.Contains(title, "Hunk 2/2") || !strings.Contains(title, "L22") {
		t.Fatalf("second hunk title = %q", title)
	}
	if matches := preview.SetSearch("needle"); matches != 2 {
		t.Fatalf("search matches = %d, want 2", matches)
	}
	press("eneNe[ce")

	preview.SetDiff(text, "r123 · sample.txt", false)
	press("e")
	preview.SetDiff("Property changes on: sample.txt\n## -1 +1 ##\n-old\n+new\n", "sample.txt", true)
	press("e")
	if want := []int{4, 3, 21, 22, 21, 22, 21, 4}; !slices.Equal(edited, want) {
		t.Fatalf("edited lines = %v, want %v", edited, want)
	}
	if unavailable != 4 {
		t.Fatalf("unavailable edits = %d, want 4", unavailable)
	}
}

func TestPreviewRestoresLineAndKeepsSearch(t *testing.T) {
	const text = "Index: sample.txt\n@@ -10 +10 @@\n-old\n+needle A\n" +
		"@@ -20 +20 @@\n-old\n+needle B\n"
	preview := NewPreviewPanel()
	preview.view.SetRect(0, 0, 50, 5)
	preview.SetDiff(text, "sample.txt", true)
	preview.SetSearch("needle")

	for _, tc := range []struct {
		request int
		want    int
	}{
		{20, 20},
		{15, 10},
		{17, 20},
	} {
		if !preview.RestoreLine(tc.request) || preview.sourceLine() != tc.want {
			t.Fatalf("restore %d selected line %d, want %d", tc.request, preview.sourceLine(), tc.want)
		}
		top, _ := preview.view.GetScrollOffset()
		_, _, _, height := preview.view.GetInnerRect()
		if preview.cursorRow < top || preview.cursorRow >= top+height {
			t.Fatalf("restored row %d is outside viewport starting at %d with height %d", preview.cursorRow, top, height)
		}
	}
	if preview.RestoreLine(0) || preview.sourceLine() != 20 {
		t.Fatal("an invalid line should leave the cursor in place")
	}
	if cur, count := preview.MatchInfo(); cur != 1 || count != 2 || preview.SearchTerm() != "needle" ||
		!slices.Equal(preview.view.GetHighlights(), []string{"m0"}) {
		t.Fatal("restoring the cursor changed the active search result")
	}
	preview.SetDiff(text, "r123 · sample.txt", false)
	if preview.RestoreLine(20) {
		t.Fatal("a historical diff should not restore a working-copy line")
	}
	preview.SetDiff("@@ -10 +9,0 @@\n-deleted\n", "sample.txt", true)
	if preview.RestoreLine(20) {
		t.Fatal("a diff without mapped new-side lines should not restore the cursor")
	}
}

func TestPreviewCursorFollowsMouseAndPageNavigation(t *testing.T) {
	const text = "@@ -0,0 +1,7 @@\n+one\n+two\n+three\n+four\n+five\n+six\n+seven\n"
	preview := NewPreviewPanel()
	preview.view.SetRect(0, 0, 50, 5)
	preview.SetDiff(text, "sample.txt", true)
	screen := tcell.NewSimulationScreen("UTF-8")
	if err := screen.Init(); err != nil {
		t.Fatal(err)
	}
	defer screen.Fini()
	preview.View().Draw(screen)

	var focused tview.Primitive
	preview.View().MouseHandler()(tview.MouseLeftDown, tcell.NewEventMouse(3, 2, tcell.Button1, tcell.ModNone), func(primitive tview.Primitive) {
		focused = primitive
	})
	if focused != preview.View() || preview.sourceLine() != 1 {
		t.Fatalf("click should focus Diff and select source line 1, got line %d", preview.sourceLine())
	}
	preview.View().Draw(screen)
	if glyph, _, _ := screen.Get(1, 2); glyph != "▸" {
		t.Fatalf("cursor at selected screen row = %q, want ▸", glyph)
	}

	preview.view.GetInputCapture()(tcell.NewEventKey(tcell.KeyPgDn, 0, tcell.ModNone))
	if line := preview.sourceLine(); line != 4 {
		t.Fatalf("page down selected source line %d, want 4", line)
	}
	preview.ScrollHalfPageUp()
	if line := preview.sourceLine(); line != 3 {
		t.Fatalf("half page up selected source line %d, want 3", line)
	}
	preview.View().MouseHandler()(tview.MouseScrollDown, tcell.NewEventMouse(3, 2, tcell.WheelDown, tcell.ModNone), nil)
	if line := preview.sourceLine(); line != 4 {
		t.Fatalf("mouse wheel down selected source line %d, want 4", line)
	}
	preview.view.GetInputCapture()(tcell.NewEventKey(tcell.KeyEnd, 0, tcell.ModNone))
	if line := preview.sourceLine(); line != 7 {
		t.Fatalf("End selected source line %d, want 7", line)
	}
}

func TestPreviewHorizontalScroll(t *testing.T) {
	preview := NewPreviewPanel()
	preview.view.SetRect(0, 0, 20, 5)
	preview.SetDiff("+"+strings.Repeat("x", 80)+"\n", "wide.sv", true)

	sendRune := func(r rune) {
		preview.view.GetInputCapture()(tcell.NewEventKey(tcell.KeyRune, r, tcell.ModNone))
	}
	sendKey := func(k tcell.Key) {
		preview.view.GetInputCapture()(tcell.NewEventKey(k, 0, tcell.ModNone))
	}

	sendRune('l')
	if _, col := preview.view.GetScrollOffset(); col != 4 {
		t.Fatalf("col after l = %d, want 4", col)
	}
	sendKey(tcell.KeyRight)
	if _, col := preview.view.GetScrollOffset(); col != 8 {
		t.Fatalf("col after Right = %d, want 8", col)
	}
	sendRune('h')
	if _, col := preview.view.GetScrollOffset(); col != 4 {
		t.Fatalf("col after h = %d, want 4", col)
	}
	sendRune('0')
	if _, col := preview.view.GetScrollOffset(); col != 0 {
		t.Fatalf("col after 0 = %d, want 0", col)
	}
	sendKey(tcell.KeyLeft)
	if _, col := preview.view.GetScrollOffset(); col != 0 {
		t.Fatalf("col after Left at 0 = %d, want 0", col)
	}
}

func TestPreviewUntrackedFileAndRevisionHeader(t *testing.T) {
	dir := t.TempDir()
	textPath := filepath.Join(dir, "new.sv")
	if err := os.WriteFile(textPath, []byte("line one\nline two\nline three\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	diff, err := previewUntrackedFile(dir, "new.sv", 1024)
	if err != nil {
		t.Fatalf("previewUntrackedFile text: %v", err)
	}
	lines, hunks := parseDiffRows(diff)
	if len(hunks) != 1 || lines[3] != 1 || lines[5] != 3 {
		t.Fatalf("synthetic diff did not map lines 1..3: lines=%v hunks=%+v diff=%q", lines, hunks, diff)
	}

	binPath := filepath.Join(dir, "wave.bin")
	if err := os.WriteFile(binPath, []byte{0x01, 0x00, 0x02, 0x03}, 0o600); err != nil {
		t.Fatal(err)
	}
	binPreview, err := previewUntrackedFile(dir, "wave.bin", 1024)
	if err != nil || !strings.Contains(binPreview, "untracked binary file") {
		t.Fatalf("binary preview = (%q, %v)", binPreview, err)
	}

	subDir := filepath.Join(dir, "scratch")
	if err := os.Mkdir(subDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(subDir, "a.log"), []byte("hi"), 0o600); err != nil {
		t.Fatal(err)
	}
	dirPreview, err := previewUntrackedFile(dir, "scratch", 1024)
	if err != nil || !strings.Contains(dirPreview, "untracked directory: 1 item(s)") || !strings.Contains(dirPreview, "a.log") {
		t.Fatalf("dir preview = (%q, %v)", dirPreview, err)
	}

	entry := svn.LogEntry{
		Revision: 88,
		Author:   "alice",
		Date:     time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC),
		Message:  "summary line\n\ndetailed body",
	}
	paths := []svn.ChangedPath{
		{Action: "M", Path: "/trunk/hna.sv"},
		{Action: "A", Path: "/trunk/l2.sv", CopyFromPath: "/trunk/old.sv", CopyFromRev: 80},
	}
	revText := formatRevisionPreview(entry, paths, "@@ -1 +1 @@\n-old\n+new\n")
	for _, want := range []string{"Commit:  r88", "Author:  alice", "summary line", "detailed body", "M /trunk/hna.sv", "from /trunk/old.sv@r80", "+new"} {
		if !strings.Contains(revText, want) {
			t.Errorf("revision preview missing %q in:\n%s", want, revText)
		}
	}
}
