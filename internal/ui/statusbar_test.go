package ui

import (
	"strings"
	"testing"

	"github.com/maiyangzhan/lazysvn/internal/svn"
)

func TestStatusLineIncludesWCBranchAndRevision(t *testing.T) {
	app := NewApp(svn.New(t.TempDir()), 50)
	app.wcInfo = svn.WCInfo{
		RelativeURL: "^/branches/dev-[l2]",
		Revision:    512,
	}
	line := app.statusLine("chip_wc")
	if !strings.Contains(line, "chip_wc") {
		t.Fatalf("status line missing working copy name: %q", line)
	}
	if !strings.Contains(line, "[cyan]^/branches/dev-[l2[]@r512[-]") {
		t.Fatalf("status line missing escaped branch@rev: %q", line)
	}
}
