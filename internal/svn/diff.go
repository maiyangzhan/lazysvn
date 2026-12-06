package svn

import (
	"context"
	"strconv"
)

func (c *Client) Diff(ctx context.Context, path string) (string, error) {
	// Plain working-copy diff treats @ literally, unlike diff -c.
	out, err := c.run(ctx, "diff", "--", path)
	if err != nil {
		return "", err
	}
	return string(out), nil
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
	out, err := c.runTargets(ctx, []string{"diff", "-c", strconv.FormatInt(rev, 10)}, paths...)
	if err != nil {
		return "", err
	}
	return string(out), nil
}
