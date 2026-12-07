package ui

import "container/list"

const defaultMaxRevCacheBytes = 32 << 20 // 32 MiB

// diffCache is accessed only on the UI thread.
type diffCache struct {
	files       map[string]string // key: working-copy path; dropped on refresh
	revs        map[revisionDiffKey]*list.Element
	revOrder    *list.List // front = most recently used
	revBytes    int
	maxRevBytes int
}

type revisionDiffKey struct {
	revision int64
	path     string // Empty for the repository-wide log.
}

type revCacheEntry struct {
	key  revisionDiffKey
	diff string
}

func newDiffCache() *diffCache {
	return newDiffCacheWithLimit(defaultMaxRevCacheBytes)
}

func newDiffCacheWithLimit(maxRevBytes int) *diffCache {
	return &diffCache{
		files:       map[string]string{},
		revs:        map[revisionDiffKey]*list.Element{},
		revOrder:    list.New(),
		maxRevBytes: maxRevBytes,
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
	elem, ok := c.revs[revisionDiffKey{rev, path}]
	if !ok {
		return "", false
	}
	c.revOrder.MoveToFront(elem)
	return elem.Value.(*revCacheEntry).diff, true
}

func (c *diffCache) setRev(rev int64, path, diff string) {
	if c.maxRevBytes <= 0 || len(diff) > c.maxRevBytes {
		return
	}
	key := revisionDiffKey{rev, path}
	if elem, ok := c.revs[key]; ok {
		entry := elem.Value.(*revCacheEntry)
		c.revBytes += len(diff) - len(entry.diff)
		entry.diff = diff
		c.revOrder.MoveToFront(elem)
	} else {
		elem := c.revOrder.PushFront(&revCacheEntry{key: key, diff: diff})
		c.revs[key] = elem
		c.revBytes += len(diff)
	}
	for c.revBytes > c.maxRevBytes {
		oldest := c.revOrder.Back()
		if oldest == nil {
			break
		}
		entry := oldest.Value.(*revCacheEntry)
		delete(c.revs, entry.key)
		c.revOrder.Remove(oldest)
		c.revBytes -= len(entry.diff)
	}
}

// clearFiles drops cached file diffs. Working-copy state can change between
// refreshes, so per-path cache is invalidated on every refresh. Revision
// diffs are immutable and retained (within the LRU byte budget).
func (c *diffCache) clearFiles() {
	c.files = map[string]string{}
}
