package ui

import "github.com/rivo/tview"

const compactWidth = 96

// panelLayout shows only the active panel when a split would leave too little
// room for the diff. Both layouts retain the same panel instances.
type panelLayout struct {
	*tview.Flex
	wide    *tview.Flex
	panels  []tview.Primitive
	active  int
	compact bool
}

func newPanelLayout(panels []focusable) *panelLayout {
	layout := &panelLayout{Flex: tview.NewFlex()}
	for _, panel := range panels {
		layout.panels = append(layout.panels, panel.View())
	}
	left := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(layout.panels[filesPane], 0, 1, false).
		AddItem(layout.panels[logPane], 0, 1, false)
	layout.wide = tview.NewFlex().
		AddItem(left, 0, 1, false).
		AddItem(layout.panels[diffPane], 0, 2, false)
	layout.AddItem(layout.wide, 0, 1, false)
	return layout
}

func (p *panelLayout) SetRect(x, y, width, height int) {
	p.Flex.SetRect(x, y, width, height)
	compact := width < compactWidth
	if compact == p.compact {
		return
	}
	p.compact = compact
	if compact {
		p.showActive()
	} else {
		p.Clear().AddItem(p.wide, 0, 1, false)
	}
}

func (p *panelLayout) Focus(delegate func(tview.Primitive)) {
	delegate(p.panels[p.active])
}

func (p *panelLayout) setActive(index int) {
	if index != p.active {
		p.active = index
		if p.compact {
			p.showActive()
		}
	}
}

func (p *panelLayout) showActive() {
	for i, panel := range p.panels {
		if i != p.active {
			panel.SetRect(0, 0, 0, 0)
		}
	}
	p.Clear().AddItem(p.panels[p.active], 0, 1, false)
}

type centeredModal struct {
	*tview.Flex
	row     *tview.Flex
	content tview.Primitive
	width   int
	height  int
}

func newCenteredModal(content tview.Primitive, width, height int) *centeredModal {
	row := tview.NewFlex().
		AddItem(nil, 0, 1, false).
		AddItem(content, width, 0, true).
		AddItem(nil, 0, 1, false)
	root := tview.NewFlex().SetDirection(tview.FlexRow).
		AddItem(nil, 0, 1, false).
		AddItem(row, height, 0, true).
		AddItem(nil, 0, 1, false)
	return &centeredModal{Flex: root, row: row, content: content, width: width, height: height}
}

func (m *centeredModal) SetRect(x, y, width, height int) {
	m.Flex.SetRect(x, y, width, height)
	m.row.ResizeItem(m.content, min(m.width, max(1, width-2)), 0)
	m.ResizeItem(m.row, min(m.height, max(1, height-2)), 0)
}
