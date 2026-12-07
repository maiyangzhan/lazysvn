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

func TestResolveEditorEnvPrefersVisual(t *testing.T) {
	t.Setenv("VISUAL", "nvim -u NONE")
	t.Setenv("EDITOR", "vim")
	if got := resolveEditorEnv(); got != "nvim -u NONE" {
		t.Fatalf("resolveEditorEnv() = %q, want nvim -u NONE", got)
	}

	t.Setenv("VISUAL", "   ")
	if got := resolveEditorEnv(); got != "vim" {
		t.Fatalf("resolveEditorEnv() fallback = %q, want vim", got)
	}

	t.Setenv("EDITOR", "")
	if got := resolveEditorEnv(); got != "" {
		t.Fatalf("resolveEditorEnv() empty = %q, want empty", got)
	}
}
