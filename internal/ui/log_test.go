package ui

import (
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/maiyangzhan/lazysvn/internal/svn"
)

func TestFormatLogEntryUTF8MultilineEscapeAndLocalTime(t *testing.T) {
	ts := time.Date(2026, 5, 1, 10, 15, 30, 0, time.UTC)
	longCN := "[HNA] 修复一致性协议在三拍背靠背流水线下的双重替换缺陷与状态机边界条件校验逻辑补充测试案例验证确认完成通过并追加回归检查覆盖所有异常路径"
	entry := svn.LogEntry{
		Revision: 42,
		Author:   "alice[dev]",
		Date:     ts,
		Message:  longCN + "\nsecond line should not appear",
	}

	got := formatLogEntry(entry)
	if !utf8.ValidString(got) {
		t.Fatalf("formatLogEntry produced invalid UTF-8: %q", got)
	}
	if strings.Contains(got, "\n") || strings.Contains(got, "second line") {
		t.Fatalf("formatLogEntry leaked multiline content: %q", got)
	}
	if !strings.Contains(got, "[HNA[]") || !strings.Contains(got, "alice[dev[]") {
		t.Fatalf("formatLogEntry did not escape tview tags: %q", got)
	}
	if !strings.Contains(got, ts.Local().Format("01-02 15:04")) {
		t.Fatalf("formatLogEntry did not format date in local timezone: %q", got)
	}
	if !strings.HasSuffix(got, "...") {
		t.Fatalf("expected truncated suffix '...', got %q", got)
	}

	zero := formatLogEntry(svn.LogEntry{Revision: 0, Author: "", Message: ""})
	if !strings.Contains(zero, "---- --:--") {
		t.Fatalf("zero date placeholder missing in %q", zero)
	}
}
