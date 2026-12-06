package ui

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

type diffHunk struct {
	row       int // header row
	targetRow int // first addition, first deletion, or the header
	endRow    int // exclusive
}

var unifiedHunkHeader = regexp.MustCompile(`^@@ -([0-9]+)(?:,([0-9]+))? \+([0-9]+)(?:,([0-9]+))? @@(?:[ \t]|$)`)

// parseDiffRows maps the displayed rows to 1-based lines in the new file.
// Only context and additions in complete unified hunks have source lines.
func parseDiffRows(text string) (sourceLines []int, hunks []diffHunk) {
	if text == "" {
		return nil, nil
	}
	sourceLines = make([]int, strings.Count(text, "\n")+1)
	var pending diffHunk
	var oldRemaining, newRemaining, newLine int
	inHunk, added := false, false
	row := -1
	for line := range strings.SplitSeq(text, "\n") {
		row++
		switch {
		case strings.HasPrefix(line, "@@ "):
			if inHunk {
				clear(sourceLines[pending.row+1 : row])
			}
			oldRemaining, newLine, newRemaining, inHunk = parseDiffHeader(line)
			pending = diffHunk{row: row, targetRow: row}
			added = false
		case strings.HasPrefix(line, `\ `):
			// A no-newline marker consumes neither an old nor a new line.
			if last := len(hunks) - 1; last >= 0 && hunks[last].endRow == row {
				hunks[last].endRow++
			}
			continue
		case inHunk:
			context := strings.HasPrefix(line, " ")
			removal := strings.HasPrefix(line, "-")
			addition := strings.HasPrefix(line, "+")
			oldLine := context || removal
			newFileLine := context || addition
			if (!oldLine && !newFileLine) || (oldLine && oldRemaining == 0) ||
				(newFileLine && newRemaining == 0) {
				clear(sourceLines[pending.row+1 : row])
				inHunk = false
				continue
			}
			if oldLine {
				oldRemaining--
			}
			if newFileLine {
				sourceLines[row] = newLine
				newRemaining--
				if newRemaining > 0 {
					newLine++
				}
			}
			if addition && !added {
				pending.targetRow = row
				added = true
			} else if removal && pending.targetRow == pending.row {
				pending.targetRow = row
			}
		}

		if inHunk && oldRemaining == 0 && newRemaining == 0 {
			pending.endRow = row + 1
			hunks = append(hunks, pending)
			inHunk = false
		}
	}
	if inHunk {
		clear(sourceLines[pending.row+1:])
	}
	return sourceLines, hunks
}

func parseDiffHeader(line string) (oldCount, newStart, newCount int, ok bool) {
	fields := unifiedHunkHeader.FindStringSubmatch(strings.TrimSuffix(line, "\r"))
	if fields == nil {
		return 0, 0, 0, false
	}
	_, oldCount, oldOK := parseDiffRange(fields[1], fields[2])
	newStart, newCount, newOK := parseDiffRange(fields[3], fields[4])
	return oldCount, newStart, newCount, oldOK && newOK
}

func parseDiffRange(startText, countText string) (start, count int, ok bool) {
	start, err := strconv.Atoi(startText)
	if err != nil {
		return 0, 0, false
	}
	count = 1
	if countText != "" {
		count, err = strconv.Atoi(countText)
		if err != nil {
			return 0, 0, false
		}
	}
	if count > 0 && (start == 0 || count-1 > math.MaxInt-start) {
		return 0, 0, false
	}
	return start, count, true
}
