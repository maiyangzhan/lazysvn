package svn

import (
	"context"
	"fmt"
	"strconv"
)

// MaxDiffBytes caps diff output read from `svn diff` so huge generated or
// binary-like diffs cannot freeze the TUI or exhaust memory.
var MaxDiffBytes = 2 << 20 // 2 MiB

func (c *Client) Diff(ctx context.Context, path string) (string, error) {
	// Plain working-copy diff treats @ literally, unlike diff -c.
	out, _, truncated, err := c.runOutputLimit(ctx, MaxDiffBytes, "diff", "--", path)
	if err != nil {
		return "", err
	}
	return formatDiffOutput(out, truncated), nil
}

func (c *Client) DiffRevision(ctx context.Context, rev int64) (string, error) {
	return c.diffRevision(ctx, rev)
}

// DiffRevisionPath returns the diff for a single path at a given revision,
// rather than the full revision diff across all files.
func (c *Client) DiffRevisionPath(ctx context.Context, rev int64, path string) (string, error) {
	return c.diffRevision(ctx, rev, path)
}

func (c *Client) diffRevision(ctx context.Context, rev int64, paths ...string) (string, error) {
	out, truncated, err := c.runTargetsLimit(ctx, MaxDiffBytes, []string{"diff", "-c", strconv.FormatInt(rev, 10)}, paths...)
	if err != nil {
		return "", err
	}
	return formatDiffOutput(out, truncated), nil
}

func formatDiffOutput(out []byte, truncated bool) string {
	if !truncated {
		return string(out)
	}
	limit := fmt.Sprintf("%.1f MiB", float64(MaxDiffBytes)/(1<<20))
	if MaxDiffBytes < 1<<20 {
		limit = fmt.Sprintf("%d bytes", MaxDiffBytes)
	}
	return string(out) + fmt.Sprintf("\n[diff truncated at %s — open in editor or run svn diff in terminal for full output]\n", limit)
}
