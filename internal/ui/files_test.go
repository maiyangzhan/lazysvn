package ui

import (
	"maps"
	"slices"
	"testing"

	"github.com/maiyangzhan/lazysvn/internal/svn"
)

func TestFilesPanelStatusAndMarkCounts(t *testing.T) {
	panel := NewFilesPanel()
	entries := []svn.FileEntry{
		{Path: "src/props.sv", Status: svn.PropertyModified},
		{Path: "src/core/missing.sv", Status: svn.Missing},
		{Path: "src/core/tree.sv", Status: svn.TreeConflicted},
		{Path: "src/conflict.sv", Status: svn.Conflicted},
		{Path: "lib/replaced.sv", Status: svn.Replaced},
	}
	panel.SetEntries(entries)
	want := map[svn.Status]int{
		svn.PropertyModified: 1,
		svn.Missing:          1,
		svn.TreeConflicted:   1,
		svn.Conflicted:       1,
		svn.Replaced:         1,
	}
	panel.JumpToPath("src/")
	if entry := panel.SelectedEntry(); entry == nil || entry.Path != "src/" || entry.Status != svn.TreeConflicted {
		t.Fatalf("expected tree-conflicted directory row, got %+v", entry)
	}

	panel.JumpToPath("src/props.sv")
	panel.ToggleMark()
	panel.SetFilter("missing.sv")
	if count := panel.MarkCount(); count != 1 {
		t.Errorf("mark count after filtering = %d, want 1", count)
	}
	if got := panel.StatusCounts(); !maps.Equal(got, want) {
		t.Errorf("status counts after filtering = %v, want %v", got, want)
	}

	panel.SetEntries(entries[1:])
	if count := panel.MarkCount(); count != 0 {
		t.Errorf("mark count after removal = %d, want 0", count)
	}
	delete(want, svn.PropertyModified)
	if got := panel.StatusCounts(); !maps.Equal(got, want) {
		t.Errorf("status counts after removal = %v, want %v", got, want)
	}
}

func TestMarkedOrCurrentKeepsFilteredMarksInPanelOrder(t *testing.T) {
	panel := NewFilesPanel()
	a := svn.FileEntry{Path: "a.sv", Status: svn.Modified}
	b := svn.FileEntry{Path: "b.sv", Status: svn.Added}
	c := svn.FileEntry{Path: "c.sv", Status: svn.Modified}
	panel.SetEntries([]svn.FileEntry{b, c, a})
	for _, path := range []string{b.Path, a.Path} {
		panel.JumpToPath(path)
		panel.ToggleMark()
	}
	panel.SetFilter(c.Path)
	if got, want := panel.MarkedOrCurrent(), []svn.FileEntry{a, b}; !slices.Equal(got, want) {
		t.Fatalf("filtered targets = %+v, want %+v", got, want)
	}

	panel.ClearMarks()
	if got, want := panel.MarkedOrCurrent(), []svn.FileEntry{c}; !slices.Equal(got, want) {
		t.Fatalf("unmarked targets = %+v, want %+v", got, want)
	}
}

func TestWithSynthesizedDirsDeduplicatesExistingDirectoryAndEscapesLabels(t *testing.T) {
	panel := NewFilesPanel()
	panel.SetEntries([]svn.FileEntry{
		{Path: "top/src", Status: svn.PropertyModified},
		{Path: "top/src/a[red].sv", Status: svn.Modified},
	})
	paths := panel.AllPaths()
	if slices.Contains(paths, "top/src/") {
		t.Fatalf("duplicate synthesized directory 'top/src/' in %v", paths)
	}
	if !slices.Contains(paths, "top/src") || !slices.Contains(paths, "top/") {
		t.Fatalf("expected existing dir 'top/src' and synthesized ancestor 'top/', got %v", paths)
	}
	label := panel.formatLabel(svn.FileEntry{Path: "top/src/a[red].sv", Status: svn.Modified})
	if label != "  [yellow]M[-]  top/src/a[red[].sv" {
		t.Fatalf("escaped label = %q", label)
	}
	clLabel := panel.formatLabel(svn.FileEntry{Path: "src/hna.sv", Status: svn.Modified, Changelist: "rtl[1]"})
	if clLabel != "  [yellow]M[-]  src/hna.sv [grey](rtl[1[])[-]" {
		t.Fatalf("changelist label = %q", clLabel)
	}
}
