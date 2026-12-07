package svn

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

type UpdateSummary struct {
	Revision   int64
	Updated    int
	Added      int
	Deleted    int
	Conflicted int
	Raw        string
}

var revRegexp = regexp.MustCompile(`revision (\d+)`)

func parseUpdate(data []byte) (UpdateSummary, error) {
	var s UpdateSummary
	s.Raw = string(data)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := scanner.Text()
		// `svn update` prints 4 fixed status columns + 1 separator space + path:
		//   col 0: text/item  (' ', A, D, U, C, G, E, R)
		//   col 1: properties (' ', U, C, G)
		//   col 2: lock       (' ', B)
		//   col 3: tree conf. (' ', C)
		//   col 4: ' '
		if col0, col1, col3, ok := parseUpdateColumns(line); ok {
			switch {
			case col0 == 'C' || col1 == 'C' || col3 == 'C':
				s.Conflicted++
			case col0 == 'A':
				s.Added++
			case col0 == 'D':
				s.Deleted++
			case col0 == 'U' || col0 == 'G' || col0 == 'R' || col1 == 'U' || col1 == 'G':
				s.Updated++
			}
		}
		if strings.Contains(line, "revision ") {
			m := revRegexp.FindStringSubmatch(line)
			if len(m) == 2 {
				rev, err := strconv.ParseInt(m[1], 10, 64)
				if err != nil {
					return s, fmt.Errorf("parse revision: %w", err)
				}
				s.Revision = rev
			}
		}
	}
	return s, scanner.Err()
}

func parseUpdateColumns(line string) (col0, col1, col3 byte, ok bool) {
	if len(line) <= 5 || line[4] != ' ' {
		return 0, 0, 0, false
	}
	c0, c1, c2, c3 := line[0], line[1], line[2], line[3]
	switch c0 {
	case ' ', 'A', 'D', 'U', 'C', 'G', 'E', 'R':
	default:
		return 0, 0, 0, false
	}
	switch c1 {
	case ' ', 'U', 'C', 'G':
	default:
		return 0, 0, 0, false
	}
	switch c2 {
	case ' ', 'B':
	default:
		return 0, 0, 0, false
	}
	switch c3 {
	case ' ', 'C':
	default:
		return 0, 0, 0, false
	}
	if c0 == ' ' && c1 == ' ' && c3 == ' ' {
		return 0, 0, 0, false
	}
	return c0, c1, c3, true
}

func (c *Client) Update(ctx context.Context) (UpdateSummary, error) {
	out, err := c.run(ctx, "update")
	if err != nil {
		return UpdateSummary{}, err
	}
	return parseUpdate(out)
}
