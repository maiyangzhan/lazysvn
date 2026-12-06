package ui

import (
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestParseDiffRowsMapsNewFileContent(t *testing.T) {
	rows := []string{
		"Index: first.txt",
		"===================================================================",
		"--- first.txt (revision 1)",
		"+++ first.txt (working copy)",
		"@@ -5,2 +10,2 @@ section",
		" common",
		"---removed content starts with dashes",
		`\ No newline at end of file`,
		"+++added content starts with pluses",
		`\ No newline at end of file`,
		"Property changes on: first.txt",
		"## -1 +1 ##",
		"-old property",
		"+new property",
		"Index: binary.png",
		"Cannot display: file marked as a binary type.",
		"Index: second.txt",
		"@@ -20,2 +18 @@",
		"-removed",
		" remaining",
		"@@ -30 +29,0 @@",
		"-gone",
		"@@ -40 +39 @@",
		" ",
		"",
	}
	wantLines := make([]int, len(rows))
	wantLines[5] = 10
	wantLines[8] = 11
	wantLines[19] = 18
	wantLines[23] = 39
	wantHunks := []diffHunk{
		{row: 4, targetRow: 8, endRow: 10},
		{row: 17, targetRow: 18, endRow: 20},
		{row: 20, targetRow: 21, endRow: 22},
		{row: 22, targetRow: 22, endRow: 24},
	}
	lines, hunks := parseDiffRows(strings.Join(rows, "\n"))
	if !slices.Equal(lines, wantLines) || !slices.Equal(hunks, wantHunks) {
		t.Fatalf("lines = %v, hunks = %+v, want %v and %+v", lines, hunks, wantLines, wantHunks)
	}
}

func TestParseDiffRowsHandlesNewFileAndCRLF(t *testing.T) {
	lines, hunks := parseDiffRows("@@ -0,0 +1,2 @@\r\n+\r\n+last\r\n")
	wantLines := []int{0, 1, 2, 0}
	wantHunks := []diffHunk{{row: 0, targetRow: 1, endRow: 3}}
	if !slices.Equal(lines, wantLines) || !slices.Equal(hunks, wantHunks) {
		t.Fatalf("lines = %v, hunks = %+v, want %v and %+v", lines, hunks, wantLines, wantHunks)
	}
	if lines, hunks := parseDiffRows(""); len(lines) != 0 || len(hunks) != 0 {
		t.Fatalf("empty diff gave lines = %v and hunks = %+v", lines, hunks)
	}
}

func TestParseDiffRowsDiscardsMalformedHunks(t *testing.T) {
	rows := []string{
		"@@ -4,2 +4,2 @@",
		" context mapped until the hunk proves invalid",
		"-removed",
		"Property changes on: example.txt",
		"+property data",
		"@@ --1 +1 @@",
		"+bad range",
		"@@ -" + strconv.Itoa(math.MaxInt) + ",2 +1 @@",
		"-old range overflows",
		"+new",
		"@@ -5 +8 @@",
		"+new",
		"+too many additions",
		"-old",
		"@@ -10 +10 @@",
		"-old",
		"+valid",
		"@@ -2,2 +2,2 @@",
		" truncated before EOF",
	}
	wantLines := make([]int, len(rows))
	wantLines[16] = 10
	wantHunks := []diffHunk{{row: 14, targetRow: 16, endRow: 17}}
	lines, hunks := parseDiffRows(strings.Join(rows, "\n"))
	if !slices.Equal(lines, wantLines) || !slices.Equal(hunks, wantHunks) {
		t.Fatalf("lines = %v, hunks = %+v, want %v and %+v", lines, hunks, wantLines, wantHunks)
	}
}
