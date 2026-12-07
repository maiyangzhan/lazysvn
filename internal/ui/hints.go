package ui

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/gdamore/tcell/v2"
	"github.com/rivo/tview"
)

const defaultHintDuration = 3 * time.Second

type Hint struct {
	Key   string
	Label string
}

type HintBar struct {
	view      *tview.TextView
	app       *tview.Application
	duration  time.Duration
	lastHints []Hint
	mu        sync.Mutex
	timer     *time.Timer
	seq       uint64
}

func NewHintBar(app *tview.Application) *HintBar {
	tv := tview.NewTextView()
	tv.SetDynamicColors(true)
	tv.SetBackgroundColor(tcell.ColorDarkSlateGray)
	tv.SetTextAlign(tview.AlignLeft)
	return &HintBar{view: tv, app: app, duration: defaultHintDuration}
}

func (h *HintBar) View() tview.Primitive {
	return h.view
}

func (h *HintBar) Set(hints []Hint) {
	h.mu.Lock()
	h.seq++
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
	h.lastHints = hints
	h.mu.Unlock()
	h.renderHints(hints)
}

func (h *HintBar) Stop() {
	h.mu.Lock()
	h.seq++
	if h.timer != nil {
		h.timer.Stop()
		h.timer = nil
	}
	h.mu.Unlock()
}

func (h *HintBar) ShowError(msg string) {
	h.showTransient(" [red::b]" + tview.Escape(msg) + "[-::-]")
}

func (h *HintBar) ShowInfo(msg string) {
	h.showTransient(" [green::b]" + tview.Escape(msg) + "[-::-]")
}

func (h *HintBar) showTransient(text string) {
	h.view.SetText(text)

	h.mu.Lock()
	h.seq++
	seq := h.seq
	if h.timer != nil {
		h.timer.Stop()
	}
	h.timer = time.AfterFunc(h.duration, func() {
		h.app.QueueUpdateDraw(func() {
			h.mu.Lock()
			stale := h.seq != seq
			hints := h.lastHints
			if !stale {
				h.timer = nil
			}
			h.mu.Unlock()
			if stale {
				return
			}
			h.renderHints(hints)
		})
	})
	h.mu.Unlock()
}

func (h *HintBar) renderHints(hints []Hint) {
	var parts []string
	for _, hint := range hints {
		parts = append(parts, fmt.Sprintf("[yellow]%s[-] %s", tview.Escape(hint.Key), tview.Escape(hint.Label)))
	}
	h.view.SetText(" " + strings.Join(parts, "  "))
}
