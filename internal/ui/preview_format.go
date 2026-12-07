package ui

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/maiyangzhan/lazysvn/internal/svn"
)

const (
	untrackedPreviewLimit = 256 << 10 // 256 KiB
	untrackedDirListLimit = 100
	revisionPathsLimit    = 25
)

// previewUntrackedFile builds a synthetic unified diff (or metadata summary)
// for an untracked working-copy path because `svn diff` outputs nothing for
// unversioned entries. Using a complete unified hunk lets syntax coloring,
// search, hunk jump, and `e` open-at-line work identically to tracked files.
func previewUntrackedFile(cwd, relPath string, maxBytes int) (string, error) {
	fullPath := relPath
	if !filepath.IsAbs(fullPath) {
		fullPath = filepath.Join(cwd, relPath)
	}
	info, err := os.Lstat(fullPath)
	if err != nil {
		return "", err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := os.Readlink(fullPath)
		if err != nil {
			return "(untracked symlink)", nil
		}
		return fmt.Sprintf("(untracked symlink -> %s)", target), nil
	}
	if info.IsDir() {
		entries, err := os.ReadDir(fullPath)
		if err != nil {
			return "", err
		}
		var b strings.Builder
		fmt.Fprintf(&b, "(untracked directory: %d item(s))\n", len(entries))
		limit := min(len(entries), untrackedDirListLimit)
		for _, e := range entries[:limit] {
			name := e.Name()
			if e.IsDir() {
				name += "/"
			}
			b.WriteString("  ")
			b.WriteString(name)
			b.WriteByte('\n')
		}
		if len(entries) > limit {
			fmt.Fprintf(&b, "  ... (%d more)\n", len(entries)-limit)
		}
		return b.String(), nil
	}
	if !info.Mode().IsRegular() {
		return fmt.Sprintf("(untracked special file: %s)", info.Mode()), nil
	}
	if info.Size() == 0 {
		return "(empty untracked file)", nil
	}

	f, err := os.Open(fullPath)
	if err != nil {
		return "", err
	}
	defer f.Close()

	data, err := io.ReadAll(io.LimitReader(f, int64(maxBytes)+1))
	if err != nil {
		return "", err
	}
	sample := data[:min(len(data), 8192)]
	if bytes.IndexByte(sample, 0) >= 0 {
		return fmt.Sprintf("(untracked binary file, %d bytes)", info.Size()), nil
	}

	truncated := len(data) > maxBytes
	if truncated {
		data = data[:maxBytes]
		if i := bytes.LastIndexByte(data, '\n'); i >= 0 {
			data = data[:i+1]
		}
	}

	text := string(data)
	hasTrailingNL := strings.HasSuffix(text, "\n")
	trimmed := strings.TrimSuffix(text, "\n")
	lines := strings.Split(trimmed, "\n")

	var b strings.Builder
	b.Grow(len(text) + len(lines) + 128)
	fmt.Fprintf(&b, "--- /dev/null\n+++ %s\n@@ -0,0 +1,%d @@\n", relPath, len(lines))
	for _, line := range lines {
		b.WriteByte('+')
		b.WriteString(line)
		b.WriteByte('\n')
	}
	if !hasTrailingNL && !truncated {
		b.WriteString(`\ No newline at end of file` + "\n")
	}
	if truncated {
		fmt.Fprintf(&b, "\n[untracked file preview truncated at %d KiB — press e to open full file]\n", maxBytes/1024)
	}
	return b.String(), nil
}

// formatRevisionPreview prepends full commit metadata and changed paths above
// a revision diff so multi-line commit messages and touched files are visible
// without leaving lazysvn.
func formatRevisionPreview(entry svn.LogEntry, paths []svn.ChangedPath, diff string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Commit:  r%d\n", entry.Revision)
	if entry.Author != "" {
		fmt.Fprintf(&b, "Author:  %s\n", entry.Author)
	}
	if !entry.Date.IsZero() {
		fmt.Fprintf(&b, "Date:    %s\n", entry.Date.Local().Format("2006-01-02 15:04:05 -0700"))
	}
	if msg := strings.TrimSpace(entry.Message); msg != "" {
		b.WriteByte('\n')
		for line := range strings.SplitSeq(msg, "\n") {
			b.WriteString("    ")
			b.WriteString(strings.TrimSuffix(line, "\r"))
			b.WriteByte('\n')
		}
	}
	if len(paths) > 0 {
		b.WriteString("\nChanged paths:\n")
		limit := min(len(paths), revisionPathsLimit)
		for _, p := range paths[:limit] {
			fmt.Fprintf(&b, "  %s %s", p.Action, p.Path)
			if p.CopyFromPath != "" {
				fmt.Fprintf(&b, " (from %s@r%d)", p.CopyFromPath, p.CopyFromRev)
			}
			b.WriteByte('\n')
		}
		if len(paths) > limit {
			fmt.Fprintf(&b, "  ... (%d more paths)\n", len(paths)-limit)
		}
	}
	b.WriteString("===================================================================\n")
	b.WriteString(diffOrEmpty(diff))
	return b.String()
}
