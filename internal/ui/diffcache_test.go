package ui

import "testing"

func TestDiffCacheRevLRUAndClearFiles(t *testing.T) {
	cache := newDiffCacheWithLimit(10)
	cache.setFile("a.sv", "wc diff")
	cache.setRev(1, "", "12345") // 5 bytes
	cache.setRev(2, "", "67890") // 10 bytes total

	// Access r1 to make it MRU; inserting r3 (5 bytes) must evict r2.
	if got, ok := cache.getRev(1, ""); !ok || got != "12345" {
		t.Fatalf("getRev(1) = (%q, %v), want (12345, true)", got, ok)
	}
	cache.setRev(3, "", "abcde")
	if _, ok := cache.getRev(2, ""); ok {
		t.Fatal("expected r2 to be evicted as LRU")
	}
	if _, ok := cache.getRev(1, ""); !ok {
		t.Fatal("expected r1 to remain cached")
	}
	if _, ok := cache.getRev(3, ""); !ok {
		t.Fatal("expected r3 to remain cached")
	}

	// Oversized entry is skipped without evicting existing entries.
	cache.setRev(4, "", "01234567890")
	if _, ok := cache.getRev(4, ""); ok {
		t.Fatal("oversized revision diff should not be cached")
	}
	if _, ok := cache.getRev(1, ""); !ok {
		t.Fatal("existing cached entry should survive skipped oversized insert")
	}

	// clearFiles drops WC diffs while preserving revision diffs.
	cache.clearFiles()
	if _, ok := cache.getFile("a.sv"); ok {
		t.Fatal("clearFiles did not drop file diff")
	}
	if _, ok := cache.getRev(3, ""); !ok {
		t.Fatal("clearFiles unexpectedly dropped revision diff")
	}
}
