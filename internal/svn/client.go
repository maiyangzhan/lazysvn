package svn

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/maiyangzhan/lazysvn/internal/logfile"
)

type Client struct {
	cwd string
}

func New(cwd string) *Client {
	return &Client{cwd: cwd}
}

// CWD returns the working-copy directory the client was configured with.
func (c *Client) CWD() string {
	return c.cwd
}

func (c *Client) run(ctx context.Context, args ...string) ([]byte, error) {
	stdout, _, err := c.runOutput(ctx, args...)
	return stdout, err
}

// runTargets ends option parsing and escapes paths for SVN subcommands that
// recognize peg revisions. A terminal @ indicates an empty peg revision.
func (c *Client) runTargets(ctx context.Context, args []string, paths ...string) ([]byte, error) {
	args = append(args, "--")
	for _, path := range paths {
		if strings.ContainsRune(path, '@') {
			path += "@"
		}
		args = append(args, path)
	}
	return c.run(ctx, args...)
}

func (c *Client) runTargetsLimit(ctx context.Context, maxBytes int, args []string, paths ...string) ([]byte, bool, error) {
	args = append(args, "--")
	for _, path := range paths {
		if strings.ContainsRune(path, '@') {
			path += "@"
		}
		args = append(args, path)
	}
	stdout, _, truncated, err := c.runOutputLimit(ctx, maxBytes, args...)
	return stdout, truncated, err
}

func (c *Client) runOutput(ctx context.Context, args ...string) ([]byte, []byte, error) {
	stdout, stderr, _, err := c.runOutputLimit(ctx, 0, args...)
	return stdout, stderr, err
}

func (c *Client) runOutputLimit(ctx context.Context, maxBytes int, args ...string) ([]byte, []byte, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	subCtx, subCancel := context.WithCancel(ctx)
	defer subCancel()

	full := append([]string{"--non-interactive"}, args...)
	cmd := exec.CommandContext(subCtx, "svn", full...)
	cmd.Dir = c.cwd
	cmd.Env = svnEnv(os.Environ())

	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	argstr := strings.Join(args, " ")
	logfile.Append(fmt.Sprintf("svn %s [cwd=%s] ...", argstr, c.cwd))
	start := time.Now()

	var stdoutBytes []byte
	var truncated bool
	var err error

	if maxBytes <= 0 {
		var stdout bytes.Buffer
		cmd.Stdout = &stdout
		err = cmd.Run()
		stdoutBytes = stdout.Bytes()
	} else {
		var pipe io.ReadCloser
		pipe, err = cmd.StdoutPipe()
		if err == nil {
			err = cmd.Start()
		}
		if err == nil {
			var readErr error
			stdoutBytes, readErr = io.ReadAll(io.LimitReader(pipe, int64(maxBytes)+1))
			if len(stdoutBytes) > maxBytes {
				truncated = true
				stdoutBytes = trimAtLineBoundary(stdoutBytes[:maxBytes])
				subCancel()
			}
			_ = pipe.Close()
			waitErr := cmd.Wait()
			if truncated && ctx.Err() == nil {
				err = nil
			} else if waitErr != nil {
				err = waitErr
			} else {
				err = readErr
			}
		}
	}

	dur := time.Since(start).Round(time.Millisecond)
	if err != nil && ctx.Err() == context.Canceled {
		logfile.Append(fmt.Sprintf("svn %s cancelled after %s", argstr, dur))
		return nil, stderr.Bytes(), false, fmt.Errorf("svn %s cancelled: %w", argstr, context.Canceled)
	}
	if err != nil {
		tail := strings.TrimSpace(stderr.String())
		if len(tail) > 400 {
			tail = tail[:400] + "..."
		}
		logfile.Append(fmt.Sprintf("svn %s FAILED in %s: %v — stderr=%q", argstr, dur, err, tail))
		return nil, stderr.Bytes(), false, fmt.Errorf("svn %v: %w: %s", args, err, stderr.String())
	}
	if truncated {
		logfile.Append(fmt.Sprintf("svn %s truncated at %d bytes in %s", argstr, len(stdoutBytes), dur))
	} else {
		logfile.Append(fmt.Sprintf("svn %s ok in %s (%d bytes stdout)", argstr, dur, len(stdoutBytes)))
	}
	return stdoutBytes, stderr.Bytes(), truncated, nil
}

// svnEnv forces English SVN diagnostic/status wording via LC_MESSAGES=C
// without degrading LC_CTYPE (so UTF-8 paths and diffs keep working).
func svnEnv(base []string) []string {
	var lcAll string
	hasLCCtype := false
	for _, entry := range base {
		switch {
		case strings.HasPrefix(entry, "LC_ALL="):
			lcAll = strings.TrimPrefix(entry, "LC_ALL=")
		case strings.HasPrefix(entry, "LC_CTYPE="):
			hasLCCtype = true
		}
	}
	out := make([]string, 0, len(base)+2)
	for _, entry := range base {
		if strings.HasPrefix(entry, "LC_ALL=") ||
			strings.HasPrefix(entry, "LC_MESSAGES=") ||
			strings.HasPrefix(entry, "LANGUAGE=") {
			continue
		}
		out = append(out, entry)
	}
	if !hasLCCtype && lcAll != "" {
		out = append(out, "LC_CTYPE="+lcAll)
	}
	out = append(out, "LC_MESSAGES=C")
	return out
}

func trimAtLineBoundary(b []byte) []byte {
	if i := bytes.LastIndexByte(b, '\n'); i >= 0 {
		return b[:i+1]
	}
	return b
}
