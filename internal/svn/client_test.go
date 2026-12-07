package svn

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func fakeSVNClient(t *testing.T, script string) *Client {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "svn"), []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return New(dir)
}

func TestStatusVerifiesWorkingCopyOnlyOnWarning(t *testing.T) {
	const script = `
printf '%s\n' "$2" >> calls
case "$2" in
  status)
    printf '<status/>\n'
    if [ -n "$LAZYSVN_TEST_STATUS_WARNING" ]; then
      printf 'svn: warning: %s\n' "$LAZYSVN_TEST_STATUS_WARNING" >&2
    fi
    ;;
  info)
    if [ "$LAZYSVN_TEST_OUTSIDE_WC" = 1 ]; then
      printf 'svn: E155007: current directory is not a working copy\n' >&2
      exit 1
    fi
    printf '<info/>\n'
    ;;
  *) exit 1 ;;
esac
`
	for _, tc := range []struct {
		name    string
		warning string
		outside string
		calls   string
		wantErr bool
	}{
		{name: "ordinary status", calls: "status\n"},
		{name: "unrelated warning", warning: "W123456: unrelated warning", calls: "status\n"},
		{name: "broken external", warning: "W155007: external is not a working copy", calls: "status\ninfo\n"},
		{name: "outside working copy", warning: "W155007: not a working copy", outside: "1", calls: "status\ninfo\n", wantErr: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			client := fakeSVNClient(t, script)
			t.Setenv("LAZYSVN_TEST_STATUS_WARNING", tc.warning)
			t.Setenv("LAZYSVN_TEST_OUTSIDE_WC", tc.outside)
			entries, err := client.Status(t.Context())
			if tc.wantErr {
				if err == nil || !strings.Contains(err.Error(), "not a working copy") {
					t.Fatalf("Status() error = %v, want working-copy diagnostic", err)
				}
			} else if err != nil || len(entries) != 0 {
				t.Fatalf("Status() = %v, %v; want empty successful status", entries, err)
			}
			calls, err := os.ReadFile(filepath.Join(client.CWD(), "calls"))
			if err != nil {
				t.Fatal(err)
			}
			if string(calls) != tc.calls {
				t.Errorf("commands = %q, want %q", calls, tc.calls)
			}
		})
	}
}

func TestNativeSVNTargetArguments(t *testing.T) {
	const script = `
printf '%s\n' "$@" > args
if [ "$2" = log ]; then
  printf '<log/>\n'
fi
`
	client := fakeSVNClient(t, script)
	ctx := t.Context()
	const flagged = "--file@HEAD"
	const trailing = "file ending@"
	check := func(err error, want string) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		args, err := os.ReadFile(filepath.Join(client.CWD(), "args"))
		if err != nil {
			t.Fatal(err)
		}
		want = "--non-interactive\n" + want
		if string(args) != want {
			t.Errorf("svn args = %q, want %q", args, want)
		}
	}

	_, err := client.Diff(ctx, flagged)
	check(err, "diff\n--\n--file@HEAD\n")
	_, err = client.DiffRevision(ctx, 4)
	check(err, "diff\n-c\n4\n--\n")
	_, err = client.DiffRevisionPath(ctx, 4, trailing)
	check(err, "diff\n-c\n4\n--\nfile ending@@\n")
	_, err = client.Log(ctx, 10)
	check(err, "log\n--xml\n--limit\n10\n-r\nHEAD:0\n--\n")
	_, err = client.LogPathBefore(ctx, flagged, 4, 10)
	check(err, "log\n--xml\n--limit\n10\n-r\n3:0\n--\n--file@HEAD@\n")

	targets := []string{flagged, trailing}
	check(client.Add(ctx, targets), "add\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.AddForce(ctx, targets), "add\n--force\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.Revert(ctx, targets), "revert\n--depth=infinity\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.Remove(ctx, targets), "rm\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.RemoveForce(ctx, targets), "rm\n--force\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.Resolved(ctx, targets), "resolve\n--depth=infinity\n--accept\nworking\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.Commit(ctx, targets, "message@"), "commit\n-m\nmessage@\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.CommitFromFile(ctx, targets, "message@"), "commit\n-F\nmessage@\n--\n--file@HEAD@\nfile ending@@\n")
	check(client.Commit(ctx, nil, "default target"), "commit\n-m\ndefault target\n--\n")
}

func TestSVNEnvForcesEnglishMessagesPreservingCType(t *testing.T) {
	base := []string{
		"PATH=/usr/bin",
		"LANG=zh_CN.UTF-8",
		"LC_ALL=zh_CN.UTF-8",
		"LANGUAGE=zh_CN:en_US",
		"LC_MESSAGES=zh_CN.UTF-8",
	}
	got := svnEnv(base)
	env := map[string]string{}
	for _, kv := range got {
		k, v, ok := strings.Cut(kv, "=")
		if ok {
			env[k] = v
		}
	}
	if _, has := env["LC_ALL"]; has {
		t.Errorf("LC_ALL should be stripped, got %q", env["LC_ALL"])
	}
	if _, has := env["LANGUAGE"]; has {
		t.Errorf("LANGUAGE should be stripped, got %q", env["LANGUAGE"])
	}
	if env["LC_MESSAGES"] != "C" {
		t.Errorf("LC_MESSAGES = %q, want C", env["LC_MESSAGES"])
	}
	if env["LC_CTYPE"] != "zh_CN.UTF-8" {
		t.Errorf("LC_CTYPE = %q, want zh_CN.UTF-8 preserved from LC_ALL", env["LC_CTYPE"])
	}
}

func TestDiffTruncatesLargeOutput(t *testing.T) {
	oldMax := MaxDiffBytes
	MaxDiffBytes = 64
	t.Cleanup(func() { MaxDiffBytes = oldMax })

	const script = `
i=0
while [ "$i" -lt 200 ]; do
  printf '+line %04d padding text here\n' "$i"
  i=$((i + 1))
done
`
	client := fakeSVNClient(t, script)
	diff, err := client.Diff(t.Context(), "huge.sv")
	if err != nil {
		t.Fatalf("Diff() error = %v", err)
	}
	if !strings.Contains(diff, "[diff truncated at 64 bytes") {
		t.Fatalf("expected truncation notice in %q", diff)
	}
	if !strings.HasPrefix(diff, "+line 0000") {
		t.Fatalf("expected leading diff line, got %q", diff)
	}
}
