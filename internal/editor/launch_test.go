package editor

import (
	"slices"
	"testing"
)

func TestEditorCommandLineJump(t *testing.T) {
	const path = "/working copy/changed file.txt"
	for _, tc := range []struct {
		command string
		line    int
		want    []string
	}{
		{"vim -u NONE", 12, []string{"vim", "-u", "NONE", "+12", path}},
		{"/usr/bin/nvim --", 12, []string{"/usr/bin/nvim", "+12", "--", path}},
		{"", 12, []string{"vi", "+12", path}},
		{"vim", 0, []string{"vim", path}},
		{"nano -m", 12, []string{"nano", "-m", path}},
	} {
		if got := editorCommand(tc.command, path, tc.line); !slices.Equal(got, tc.want) {
			t.Errorf("editorCommand(%q, %d) = %q, want %q", tc.command, tc.line, got, tc.want)
		}
	}
}
