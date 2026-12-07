package logfile

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

const defaultMaxBytes int64 = 2 << 20 // 2 MiB

var (
	mu       sync.Mutex
	logPath  string
	maxBytes = defaultMaxBytes
)

func init() {
	home, err := os.UserHomeDir()
	if err != nil {
		return
	}
	logPath = filepath.Join(home, ".cache", "lazysvn", "log")
}

func Append(msg string) {
	mu.Lock()
	defer mu.Unlock()
	if logPath == "" {
		return
	}
	if err := os.MkdirAll(filepath.Dir(logPath), 0o700); err != nil {
		return
	}
	if maxBytes > 0 {
		if info, err := os.Stat(logPath); err == nil && info.Size() >= maxBytes {
			_ = os.Rename(logPath, logPath+".1")
		}
	}
	f, err := os.OpenFile(logPath, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	if info, err := f.Stat(); err == nil && info.Mode().Perm()&0o077 != 0 {
		_ = f.Chmod(0o600)
	}
	_, _ = fmt.Fprintf(f, "[%s] %s\n", time.Now().Format(time.RFC3339), msg)
}
