package term

import (
	caution "github.com/nullentropy/caution"
)

const family = "term"

type WindowOptions struct {
	Fonts    []string
	FontSize float64
	Look     string
	Fg, Bg   string
	OnEmpty  func()
	OnChange func()
}

type Window struct {
	s        *caution.Session
	fg, bg   string
	ink      string
	size     float64
	look     string
	fonts    bool
	onEmpty  func()
	onChange func()

	tabs   []*Term
	active int

	bar     *caution.StackNode
	strip   *caution.PanelNode
	heading *caution.LabelNode
	row     *caution.PanelNode
	centred []centred
	layer   *caution.DockNode
	root    *caution.DockNode
}

func NewWindow(s *caution.Session, o WindowOptions) *Window {
	if o.Fg == "" {
		o.Fg = "#ffffff"
	}
	if o.Bg == "" {
		o.Bg = "#282c34"
	}
	if o.FontSize == 0 {
		o.FontSize = DefaultFontSize
	}
	w := &Window{s: s, fg: o.Fg, bg: o.Bg, size: ClampFontSize(o.FontSize),
		fonts: len(o.Fonts) > 0, onEmpty: o.OnEmpty, onChange: o.OnChange}
	if w.fonts {
		s.AddFont(family, o.Fonts...)
	}
	w.heading = caution.Label("").FontSize(13).Weight(600)
	w.strip = caution.Panel().Bg(o.Bg).Height(32).Dock("top").WindowDrag().Kids(w.heading)
	w.bar = caution.HStack().Pad(2).Anchor(fillAnchor)
	w.row = caution.Panel().Bg(o.Bg).Height(36).Dock("top").
		Kids(caution.Panel().Radius(8).Bg("#0000002e").
			Anchor(caution.A{Left: caution.Px(8), Right: caution.Px(8), Top: caution.Px(2), Bottom: caution.Px(6)}).
			Kids(w.bar))
	w.layer = caution.Dock().Kids(w.strip).Dock("fill")
	w.root = caution.Dock().Kids(w.layer)
	s.OnResize(func(float64, float64) { w.placeTitles() })
	s.SetTheme(map[string]string{"bg": o.Bg})
	w.SetLook(o.Look)
	return w
}

func (w *Window) Node() *caution.DockNode { return w.root }

func (w *Window) Open(o Options) *Term {
	t := newTerm(w, o)
	w.tabs = append(w.tabs, t)
	w.Select(len(w.tabs) - 1)
	return t
}

func (w *Window) Active() *Term {
	if len(w.tabs) == 0 {
		return nil
	}
	return w.tabs[w.active]
}

func (w *Window) Tabs() []*Term { return w.tabs }

func (w *Window) Select(i int) {
	if len(w.tabs) == 0 {
		return
	}
	i = ((i % len(w.tabs)) + len(w.tabs)) % len(w.tabs)
	if old := w.Active(); old != nil && old.grid.Parent() != nil && old != w.tabs[i] {
		old.grid.Remove()
	}
	w.active = i
	t := w.tabs[i]
	if t.grid.Parent() == nil {
		w.layer.Add(t.grid)
	}
	t.grid.Focus()
	w.frameChanged(t)
	w.titleChanged(t)
	w.drawTabs()
}

func (w *Window) Step(d int) { w.Select(w.active + d) }

func (w *Window) Close(t *Term) { t.hangup() }

func (w *Window) exited(t *Term) {
	i := -1
	for j, x := range w.tabs {
		if x == t {
			i = j
		}
	}
	if i < 0 {
		return
	}
	t.grid.Remove()
	w.tabs = append(w.tabs[:i], w.tabs[i+1:]...)
	if len(w.tabs) == 0 {
		w.drawTabs()
		if w.onEmpty != nil {
			w.onEmpty()
		}
		return
	}
	if w.active >= i && w.active > 0 {
		w.active--
	}
	w.Select(w.active)
}

func (w *Window) frameChanged(t *Term) {
	if t != w.Active() {
		return
	}
	w.strip.Bg(t.frame)
	w.row.Bg(t.frame)
	w.s.SetTheme(map[string]string{"bg": t.frame})
	if w.tabInk() != w.ink {
		w.drawTabs()
	}
}

func (w *Window) titleChanged(t *Term) {
	if t == w.Active() {
		w.s.SetTitle(t.Title())
	}
	w.drawTabs()
}

func (w *Window) drawTabs() {
	w.bar.Clear()
	w.ink = w.tabInk()
	w.centred = nil
	if t := w.Active(); t != nil {
		w.heading.SetText(t.Title()).Color(w.ink + "d9")
		w.centre(w.heading, t.Title(), 13, 84, 84, func(vw float64) float64 { return vw })
	} else {
		w.heading.SetText("")
	}
	if len(w.tabs) > 1 {
		if w.row.Parent() == nil {
			w.layer.Insert(1, w.row)
		}
		for i, t := range w.tabs {
			if i > 0 {
				w.bar.Add(w.separator(i-1 != w.active && i != w.active))
			}
			w.bar.Add(w.tab(i, t))
		}
	} else if w.row.Parent() != nil {
		w.row.Remove()
	}
	w.placeTitles()
	if w.onChange != nil {
		w.onChange()
	}
}

var fillAnchor = caution.A{Left: caution.Px(0), Right: caution.Px(0), Top: caution.Px(0), Bottom: caution.Px(0)}

const sepW = 9

type centred struct {
	label       *caution.LabelNode
	textW       float64
	left, right float64
	width       func(vw float64) float64
}

func (w *Window) centre(label *caution.LabelNode, text string, size, left, right float64, width func(vw float64) float64) {
	tw, _ := w.s.MeasureText(text, size, caution.TextOpts{Weight: 600})
	w.centred = append(w.centred, centred{label, tw, left, right, width})
}

func (w *Window) placeTitles() {
	vw, _ := w.s.Viewport()
	for _, c := range w.centred {
		pw := c.width(vw)
		if vw > 0 && c.textW <= pw-2*c.left {
			c.label.Anchor(caution.A{Left: caution.Px((pw - c.textW) / 2), CenterY: caution.Px(0)})
		} else {
			c.label.Anchor(caution.A{Left: caution.Px(c.left), Right: caution.Px(c.right), CenterY: caution.Px(0)})
		}
	}
}

func (w *Window) tabWidth(vw float64) float64 {
	n := float64(len(w.tabs))
	return (vw - 2*8 - 2*2 - (n-1)*sepW) / n
}

func (w *Window) separator(visible bool) *caution.PanelNode {
	line := caution.Panel().Width(1).Height(14).Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(0)})
	if visible {
		line.Bg(w.ink + "26")
	}
	return caution.Panel().Height(24).Fixed(sepW).Kids(line)
}

func (w *Window) tab(i int, t *Term) *caution.PanelNode {
	hit := caution.Glass().Anchor(fillAnchor).OnClick(func() { w.Select(i) })
	text := tabLabel(t.Title())
	title := caution.Label(text).FontSize(12)
	w.centre(title, text, 12, 28, 12, w.tabWidth)
	x := caution.Label("×").FontSize(14).Color(w.ink + "80").
		Anchor(caution.A{CenterX: caution.Px(0), CenterY: caution.Px(-1)})
	closer := caution.Panel().Width(16).Height(16).Radius(4).Clips().
		Anchor(caution.A{Left: caution.Px(6), CenterY: caution.Px(0)}).
		Kids(x, caution.Glass().Anchor(fillAnchor).HoverFill(w.ink+"24").Tip("Close Tab").OnClick(func() { w.Close(t) }))
	tab := caution.Panel().Height(24).Radius(6).Clips().Grow(1)
	if i == w.active {
		tab.Bg(w.ink+"2e").Border(w.ink+"14", 1).Shadow(3, 0, 1, "#00000040")
		title.Color(w.ink).Weight(600)
	} else {
		hit.HoverFill(w.ink + "0f")
		title.Color(w.ink + "8c").Weight(600)
		x.Color(w.ink + "59")
	}
	return tab.Kids(hit, title, closer)
}

func (w *Window) tabInk() string {
	if t := w.Active(); t != nil {
		r, g, b, _ := hexColor(t.frame).RGBA()
		if 299*r+587*g+114*b > 1000*0x8000 {
			return "#000000"
		}
	}
	return w.fg
}

func tabLabel(s string) string {
	r := []rune(s)
	if len(r) > 24 {
		return string(r[:23]) + "…"
	}
	return s
}

func (w *Window) FontSize() float64 { return w.size }

func (w *Window) SetFontSize(sz float64) {
	w.size = ClampFontSize(sz)
	for _, t := range w.tabs {
		t.grid.FontSize(w.size)
	}
}

func (w *Window) Look() string { return w.look }

func (w *Window) SetLook(name string) {
	l := Looks[LookIndex(name)]
	w.look = l.Name
	if l.FX != nil {
		w.layer.Effect(*l.FX)
	} else {
		w.layer.ClearEffect()
	}
}
