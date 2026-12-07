package editor

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/rivo/tview"

	"github.com/maiyangzhan/lazysvn/internal/logfile"
)

// Launch opens `path` in the user's editor and blocks until they close it.
//
// If $VIM_SERVERNAME is set (the vim-plugin can export it when the user
// opts in with g:lazysvn_vim_remote=1), Launch first tries `vim
// --servername X --remote-wait-silent path` so the file opens in the
// already-running parent vim. This fails for vim builds without
// +clientserver, for Neovim, and for user configs whose autocmds
// misbehave with remote-open; when it fails lazysvn falls back to the
// default path.
//
// The default path suspends tview and runs $EDITOR (or `vi`) directly in
// the same terminal. It works everywhere at the cost of opening a nested
// editor when lazysvn itself is running inside a vim terminal popup.
func Launch(app *tview.Application, path string) error {
	return LaunchAt(app, path, 0)
}

// LaunchAt opens path and starts on line for Vim-compatible editors. For line
// zero or editors without the +number convention, it opens the file normally.
func LaunchAt(app *tview.Application, path string, line int) error {
	if strings.HasPrefix(path, "-") || strings.HasPrefix(path, "+") {
		path = "." + string(filepath.Separator) + path
	}
	if servername := os.Getenv("VIM_SERVERNAME"); servername != "" {
		logfile.Append(fmt.Sprintf("editor: trying vim --servername %q --remote-wait-silent %s", servername, path))
		args := fileArgs([]string{"--servername", servername, "--remote-wait-silent"}, path, line)
		cmd := exec.Command("vim", args...)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			logfile.Append("editor: remote-wait-silent ok")
			return nil
		} else {
			logfile.Append(fmt.Sprintf("editor: remote FAILED (%v); stderr=%q; falling back to $EDITOR", err, strings.TrimSpace(stderr.String())))
		}
	}

	command := editorCommand(resolveEditorEnv(), path, line)
	logfile.Append(fmt.Sprintf("editor: launching %q (suspended tview)", command))

	var cmdErr error
	app.Suspend(func() {
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Stdin = os.Stdin
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		cmdErr = cmd.Run()
	})
	if cmdErr != nil {
		logfile.Append(fmt.Sprintf("editor: %s exited with %v", command[0], cmdErr))
	}
	return cmdErr
}

func resolveEditorEnv() string {
	if v := strings.TrimSpace(os.Getenv("VISUAL")); v != "" {
		return v
	}
	return strings.TrimSpace(os.Getenv("EDITOR"))
}

func editorCommand(editor, path string, line int) []string {
	command := strings.Fields(editor)
	if len(command) == 0 {
		command = []string{"vi"}
	}
	switch filepath.Base(command[0]) {
	case "vim", "nvim", "vi", "gvim":
	default:
		line = 0
	}
	return fileArgs(command, path, line)
}

func fileArgs(args []string, path string, line int) []string {
	if line > 0 {
		index := slices.Index(args, "--")
		if index < 0 {
			index = len(args)
		}
		args = slices.Insert(args, index, "+"+strconv.Itoa(line))
	}
	return append(args, path)
}

// ForCommitFile opens a temp file in the editor and returns its path when the
// user wrote a non-empty message. The caller is responsible for removing the
// returned file after passing it to `svn commit -F`. Returns ("", nil) if the
// user wrote nothing (treated by the caller as cancellation), cleaning up the
// temp file automatically.
func ForCommitFile(app *tview.Application) (string, error) {
	f, err := os.CreateTemp("", "lazysvn-commit-*.txt")
	if err != nil {
		return "", err
	}
	tmpPath := f.Name()
	f.Close()

	if err := Launch(app, tmpPath); err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}

	content, err := os.ReadFile(tmpPath)
	if err != nil {
		_ = os.Remove(tmpPath)
		return "", err
	}
	if strings.TrimSpace(string(content)) == "" {
		_ = os.Remove(tmpPath)
		return "", nil
	}
	return tmpPath, nil
}

// ForCommit opens a temp file in the editor and returns the trimmed
// contents as the commit message. Returns empty string if user wrote
// nothing (treated by the caller as cancellation).
func ForCommit(app *tview.Application) (string, error) {
	tmpPath, err := ForCommitFile(app)
	if err != nil || tmpPath == "" {
		return "", err
	}
	defer os.Remove(tmpPath)

	content, err := os.ReadFile(tmpPath)
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(content)), nil
}
