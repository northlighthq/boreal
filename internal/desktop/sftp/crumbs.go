package sftp

import (
	"image"
	"path"
	"strings"

	"gioui.org/font"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	crumbIcon  = unit.Dp(16)
	crumbArrow = unit.Dp(12)
	crumbPad   = unit.Dp(4)
	crumbEdge  = unit.Dp(10)
	crumbMore  = "…"
)

type crumb struct {
	name string
	dir  string
}

type address struct {
	open    bool
	focused bool
	blank   widget.Clickable
	parts   map[string]*widget.Clickable
}

func crumbs(dir string) []crumb {
	var out []crumb
	at := ""

	if strings.HasPrefix(dir, "/") {
		out = append(out, crumb{name: "/", dir: "/"})
		at = "/"
	}

	for _, name := range strings.Split(strings.Trim(dir, "/"), "/") {
		if name == "" {
			continue
		}

		at = path.Join(at, name)

		if strings.HasSuffix(at, ":") {
			at += "/"
		}

		out = append(out, crumb{name: name, dir: at})
	}

	return out
}

func firstShown(widths []int, more, room int) int {
	first := len(widths) - 1
	used := 0

	for i := len(widths) - 1; i >= 0; i-- {
		used += widths[i]
		limit := room

		if i > 0 {
			limit -= more
		}

		if used > limit {
			break
		}

		first = i
	}

	return max(first, 0)
}

func (p *Panel) editPath(gtx C, cwd string) {
	p.address.open, p.address.focused = true, false
	p.path.SetText(cwd)
	p.path.SetCaret(len([]rune(cwd)), 0)
	gtx.Execute(key.FocusCmd{Tag: &p.path})
}

func (p *Panel) pathBar(a base.Host, gtx C, c *sftpConn, cwd string) D {
	if p.address.blank.Clicked(gtx) {
		p.editPath(gtx, cwd)
	}

	if !p.address.open {
		return p.crumbBar(a, gtx, c, cwd)
	}

	for {
		ev, ok := gtx.Event(key.Filter{Focus: &p.path, Name: key.NameEscape})

		if !ok {
			break
		}

		if e, ok := ev.(key.Event); ok && e.State == key.Press {
			p.address.open = false
			gtx.Execute(key.FocusCmd{Tag: p})
		}
	}

	focused := gtx.Focused(&p.path)

	if p.address.focused && !focused {
		p.address.open = false
	}

	p.address.focused = focused
	return a.Kit().Field(gtx, &p.path, kit.FieldOpts{Mono: true, Icon: icons.FolderOpen})
}

func (p *Panel) crumbBar(a base.Host, gtx C, c *sftpConn, cwd string) D {
	th := a.Kit().Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.FieldHeight))
	bounds := image.Rectangle{Max: size}
	kit.RRect(gtx, bounds, gtx.Dp(th.Radius), th.Field)
	kit.Border(gtx, bounds, gtx.Dp(th.Radius), 1, th.FieldLine)
	defer clip.Rect(bounds).Push(gtx.Ops).Pop()

	blank := gtx
	blank.Constraints = layout.Exact(size)
	p.address.blank.Layout(blank, func(gtx C) D {
		kit.Cursor(gtx, size, pointer.CursorText)
		return D{Size: size}
	})

	if p.address.parts == nil {
		p.address.parts = map[string]*widget.Clickable{}
	}

	parts := crumbs(cwd)

	if len(parts) == 0 {
		return D{Size: size}
	}

	left := gtx.Dp(crumbEdge)
	icon := op.Offset(image.Pt(left, (size.Y-gtx.Dp(crumbIcon))/2)).Push(gtx.Ops)
	icons.FolderOpen.Layout(gtx, crumbIcon, th.TextFaint)
	icon.Pop()
	left += gtx.Dp(crumbIcon) + gtx.Dp(crumbPad)

	calls := make([]op.CallOp, len(parts))
	sizes := make([]image.Point, len(parts))
	widths := make([]int, len(parts))
	room := size.X - left - gtx.Dp(crumbEdge)

	for i, part := range parts {
		calls[i], sizes[i] = p.crumb(a, gtx, c, part.name, part.dir, i == len(parts)-1, room)
		widths[i] = sizes[i].X

		if i > 0 {
			widths[i] += gtx.Dp(crumbArrow)
		}
	}

	parent := parts[max(len(parts)-2, 0)].dir
	more, moreSize := p.crumb(a, gtx, c, crumbMore, parent, false, room)
	first := firstShown(widths, moreSize.X, room)
	x := left

	draw := func(call op.CallOp, part image.Point, arrow bool) {
		if arrow {
			off := op.Offset(image.Pt(x, (size.Y-gtx.Dp(crumbArrow))/2)).Push(gtx.Ops)
			icons.ChevronRight.Layout(gtx, crumbArrow, th.TextFaint)
			off.Pop()
			x += gtx.Dp(crumbArrow)
		}

		off := op.Offset(image.Pt(x, (size.Y-part.Y)/2)).Push(gtx.Ops)
		call.Add(gtx.Ops)
		off.Pop()
		x += part.X
	}

	if first > 0 {
		draw(more, moreSize, false)
	}

	for i := first; i < len(parts); i++ {
		draw(calls[i], sizes[i], i > 0)
	}

	return D{Size: size}
}

func (p *Panel) crumb(a base.Host, gtx C, c *sftpConn, name, dir string, current bool, room int) (op.CallOp, image.Point) {
	k := a.Kit()
	th := k.Th
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(room, 0), gtx.Constraints.Max.Y)}
	style := kit.TextStyle{Color: th.TextMuted, MaxLines: 1}

	text := func(gtx C) D {
		return layout.Inset{Left: crumbPad, Right: crumbPad, Top: 3, Bottom: 3}.Layout(gtx, func(gtx C) D { return k.Label(gtx, style, name) })
	}

	rec := op.Record(gtx.Ops)

	if current {
		style.Color, style.Weight = th.Text, font.Medium
		dims := text(gtx)
		return rec.Stop(), dims.Size
	}

	id := name + dir
	clk := p.address.parts[id]

	if clk == nil {
		clk = &widget.Clickable{}
		p.address.parts[id] = clk
	}

	if clk.Clicked(gtx) {
		p.load(a, c, dir)
	}

	dims := clk.Layout(gtx, func(gtx C) D {
		hover := k.Hover(gtx, kit.Key(clk, 0), clk.Hovered())
		style.Color = kit.Lerp(th.TextMuted, th.Text, hover)
		inner := op.Record(gtx.Ops)
		dims := text(gtx)
		call := inner.Stop()
		kit.RRect(gtx, image.Rectangle{Max: dims.Size}, gtx.Dp(th.RadiusSmall), kit.Fade(th.Hover, hover))
		call.Add(gtx.Ops)
		kit.Cursor(gtx, dims.Size, pointer.CursorPointer)
		return dims
	})

	return rec.Stop(), dims.Size
}
