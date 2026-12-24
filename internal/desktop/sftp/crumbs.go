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

	for index := len(widths) - 1; index >= 0; index-- {
		used += widths[index]
		limit := room

		if index > 0 {
			limit -= more
		}

		if used > limit {
			break
		}

		first = index
	}

	return max(first, 0)
}

func (panel *Panel) editPath(gtx Context, cwd string) {
	panel.address.open, panel.address.focused = true, false
	panel.path.SetText(cwd)
	panel.path.SetCaret(len([]rune(cwd)), 0)
	gtx.Execute(key.FocusCmd{Tag: &panel.path})
}

func (panel *Panel) pathBar(app base.Host, gtx Context, conn *sftpConn, cwd string) Dimensions {
	if panel.address.blank.Clicked(gtx) {
		panel.editPath(gtx, cwd)
	}

	if !panel.address.open {
		return panel.crumbBar(app, gtx, conn, cwd)
	}

	for {
		ev, ok := gtx.Event(key.Filter{Focus: &panel.path, Name: key.NameEscape})

		if !ok {
			break
		}

		if keyEvent, ok := ev.(key.Event); ok && keyEvent.State == key.Press {
			panel.address.open = false
			gtx.Execute(key.FocusCmd{Tag: panel})
		}
	}

	focused := gtx.Focused(&panel.path)

	if panel.address.focused && !focused {
		panel.address.open = false
	}

	panel.address.focused = focused
	return app.Kit().Field(gtx, &panel.path, kit.FieldOpts{Mono: true, Icon: icons.FolderOpen})
}

func (panel *Panel) crumbBar(app base.Host, gtx Context, conn *sftpConn, cwd string) Dimensions {
	th := app.Kit().Th
	size := image.Pt(gtx.Constraints.Max.X, gtx.Dp(th.FieldHeight))
	bounds := image.Rectangle{Max: size}
	kit.RRect(gtx, bounds, gtx.Dp(th.Radius), th.Field)
	kit.Border(gtx, bounds, gtx.Dp(th.Radius), 1, th.FieldLine)
	defer clip.Rect(bounds).Push(gtx.Ops).Pop()

	blank := gtx
	blank.Constraints = layout.Exact(size)
	panel.address.blank.Layout(blank, func(gtx Context) Dimensions {
		kit.Cursor(gtx, size, pointer.CursorText)
		return Dimensions{Size: size}
	})

	if panel.address.parts == nil {
		panel.address.parts = map[string]*widget.Clickable{}
	}

	parts := crumbs(cwd)

	if len(parts) == 0 {
		return Dimensions{Size: size}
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

	for index, part := range parts {
		calls[index], sizes[index] = panel.crumb(app, gtx, conn, part.name, part.dir, index == len(parts)-1, room)
		widths[index] = sizes[index].X

		if index > 0 {
			widths[index] += gtx.Dp(crumbArrow)
		}
	}

	parent := parts[max(len(parts)-2, 0)].dir
	more, moreSize := panel.crumb(app, gtx, conn, crumbMore, parent, false, room)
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

	for index := first; index < len(parts); index++ {
		draw(calls[index], sizes[index], index > 0)
	}

	return Dimensions{Size: size}
}

func (panel *Panel) crumb(app base.Host, gtx Context, conn *sftpConn, name, dir string, current bool, room int) (op.CallOp, image.Point) {
	ui := app.Kit()
	th := ui.Th
	gtx.Constraints = layout.Constraints{Max: image.Pt(max(room, 0), gtx.Constraints.Max.Y)}
	style := kit.TextStyle{Color: th.TextMuted, MaxLines: 1}

	text := func(gtx Context) Dimensions {
		return layout.Inset{Left: crumbPad, Right: crumbPad, Top: 3, Bottom: 3}.Layout(gtx, func(gtx Context) Dimensions { return ui.Label(gtx, style, name) })
	}

	rec := op.Record(gtx.Ops)

	if current {
		style.Color, style.Weight = th.Text, font.Medium
		dims := text(gtx)
		return rec.Stop(), dims.Size
	}

	id := name + dir
	clk := panel.address.parts[id]

	if clk == nil {
		clk = &widget.Clickable{}
		panel.address.parts[id] = clk
	}

	if clk.Clicked(gtx) {
		panel.load(app, conn, dir)
	}

	dims := clk.Layout(gtx, func(gtx Context) Dimensions {
		hover := ui.Hover(gtx, kit.Key(clk, 0), clk.Hovered())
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
