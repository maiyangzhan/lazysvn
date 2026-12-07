package svn

import "context"

func (c *Client) Commit(ctx context.Context, paths []string, msg string) error {
	_, err := c.runTargets(ctx, []string{"commit", "-m", msg}, paths...)
	return err
}

func (c *Client) CommitFromFile(ctx context.Context, paths []string, msgFile string) error {
	_, err := c.runTargets(ctx, []string{"commit", "-F", msgFile}, paths...)
	return err
}

func (c *Client) Revert(ctx context.Context, paths []string) error {
	// --depth=infinity makes `svn revert` recurse into directories.
	// Harmless on plain files. Without it, reverting a marked directory
	// only resets the directory's own properties, not its contents.
	_, err := c.runTargets(ctx, []string{"revert", "--depth=infinity"}, paths...)
	return err
}

func (c *Client) Add(ctx context.Context, paths []string) error {
	_, err := c.runTargets(ctx, []string{"add"}, paths...)
	return err
}

// AddForce runs `svn add --force`, which recurses into already-versioned
// directories to add untracked children while still respecting svn:ignore.
func (c *Client) AddForce(ctx context.Context, paths []string) error {
	_, err := c.runTargets(ctx, []string{"add", "--force"}, paths...)
	return err
}

func (c *Client) Remove(ctx context.Context, paths []string) error {
	_, err := c.runTargets(ctx, []string{"rm"}, paths...)
	return err
}

func (c *Client) RemoveForce(ctx context.Context, paths []string) error {
	_, err := c.runTargets(ctx, []string{"rm", "--force"}, paths...)
	return err
}

func (c *Client) Resolved(ctx context.Context, paths []string) error {
	return c.Resolve(ctx, paths, "working")
}

// Resolve runs `svn resolve --accept=<mode>` on the given paths. Valid modes
// are the same as svn's --accept flag: working, base, mine-conflict,
// theirs-conflict, mine-full, theirs-full. --depth=infinity ensures
// recursion when a path is a directory.
func (c *Client) Resolve(ctx context.Context, paths []string, mode string) error {
	_, err := c.runTargets(ctx, []string{"resolve", "--depth=infinity", "--accept", mode}, paths...)
	return err
}
