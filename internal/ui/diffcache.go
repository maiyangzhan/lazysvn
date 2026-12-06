package ui

// diffCache is accessed only on the UI thread.
type diffCache struct {
	files map[string]string // key: working-copy path; dropped on refresh
	revs  map[revisionDiffKey]string
}

type revisionDiffKey struct {
	revision int64
	path     string // Empty for the repository-wide log.
}

func newDiffCache() *diffCache {
	return &diffCache{
		files: map[string]string{},
		revs:  map[revisionDiffKey]string{},
	}
}

func (c *diffCache) getFile(path string) (string, bool) {
	v, ok := c.files[path]
	return v, ok
}

func (c *diffCache) setFile(path, diff string) {
	c.files[path] = diff
}

func (c *diffCache) getRev(rev int64, path string) (string, bool) {
	v, ok := c.revs[revisionDiffKey{rev, path}]
	return v, ok
}

func (c *diffCache) setRev(rev int64, path, diff string) {
	c.revs[revisionDiffKey{rev, path}] = diff
}

// clearFiles drops cached file diffs. Working-copy state can change between
// refreshes, so per-path cache is invalidated on every refresh. Revision
// diffs are immutable and retained.
func (c *diffCache) clearFiles() {
	c.files = map[string]string{}
}
