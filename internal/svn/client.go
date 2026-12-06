package svn

import (
	"bytes"
	"context"
	"fmt"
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

func (c *Client) runOutput(ctx context.Context, args ...string) ([]byte, []byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	full := append([]string{"--non-interactive"}, args...)
	cmd := exec.CommandContext(ctx, "svn", full...)
	cmd.Dir = c.cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	argstr := strings.Join(args, " ")
	logfile.Append(fmt.Sprintf("svn %s [cwd=%s] ...", argstr, c.cwd))
	start := time.Now()
	err := cmd.Run()
	dur := time.Since(start).Round(time.Millisecond)
	if err != nil && ctx.Err() == context.Canceled {
		logfile.Append(fmt.Sprintf("svn %s cancelled after %s", argstr, dur))
		return nil, stderr.Bytes(), fmt.Errorf("svn %s cancelled: %w", argstr, context.Canceled)
	}
	if err != nil {
		tail := strings.TrimSpace(stderr.String())
		if len(tail) > 400 {
			tail = tail[:400] + "..."
		}
		logfile.Append(fmt.Sprintf("svn %s FAILED in %s: %v — stderr=%q", argstr, dur, err, tail))
		return nil, stderr.Bytes(), fmt.Errorf("svn %v: %w: %s", args, err, stderr.String())
	}
	logfile.Append(fmt.Sprintf("svn %s ok in %s (%d bytes stdout)", argstr, dur, stdout.Len()))
	return stdout.Bytes(), stderr.Bytes(), nil
}
