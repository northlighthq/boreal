package ui

import (
	"image"
	"image/color"

	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/widget"

	"github.com/windgatesh/windgate/internal/common/icons"
	"github.com/windgatesh/windgate/internal/common/kit"
)

type RowOpts struct {
	Lead     Widget
	Title    string
	Subtitle string
	Mono     bool
	Trailing Widget
	Chevron  bool
	Danger   bool
	Value    string
	Dot      color.NRGBA
}

func Section(gtx Context, ui *kit.Kit, caption string, rows ...Widget) Dimensions {
	return SectionMeta(gtx, ui, caption, "", rows...)
}

func SectionMeta(gtx Context, ui *kit.Kit, caption, meta string, rows ...Widget) Dimensions {
	children := []layout.FlexChild{}

	if caption != "" || meta != "" {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 4, Right: 4, Bottom: 8}.Layout(gtx, func(gtx Context) Dimensions { return heading(gtx, ui, caption, meta) })
		}))
	}

	children = append(children, layout.Rigid(func(gtx Context) Dimensions {
		return Card(gtx, ui, func(gtx Context) Dimensions {
			items := make([]layout.FlexChild, 0, 2*len(rows))

			for index, content := range rows {
				if index > 0 {
					items = append(items, layout.Rigid(func(gtx Context) Dimensions { return Divider(gtx, ui) }))
				}

				items = append(items, layout.Rigid(content))
			}

			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, items...)
		})
	}))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func Group(gtx Context, ui *kit.Kit, caption string, items ...Widget) Dimensions {
	children := make([]layout.FlexChild, 0, 2*len(items)+1)

	if caption != "" {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return layout.Inset{Left: 4, Bottom: 10}.Layout(gtx, func(gtx Context) Dimensions { return heading(gtx, ui, caption, "") })
		}))
	}

	for index, it := range items {
		if index > 0 {
			children = append(children, layout.Rigid(Gap(14)))
		}

		children = append(children, layout.Rigid(it))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

func heading(gtx Context, ui *kit.Kit, caption, meta string) Dimensions {
	th := ui.Th
	style := kit.TextStyle{Size: TextSub, Color: th.TextMuted, Weight: font.Medium, MaxLines: 1}

	return layout.Flex{Alignment: layout.Baseline}.Layout(gtx,
		layout.Flexed(1, func(gtx Context) Dimensions { return ui.Label(gtx, style, caption) }),
		layout.Rigid(func(gtx Context) Dimensions {
			if meta == "" {
				return Dimensions{}
			}

			style.Color, style.Weight = th.TextFaint, font.Normal
			return ui.Label(gtx, style, meta)
		}),
	)
}

func Divider(gtx Context, ui *kit.Kit) Dimensions {
	return layout.Inset{Left: Gutter}.Layout(gtx, func(gtx Context) Dimensions {
		height := max(gtx.Dp(1)/2, 1)
		kit.Rect(gtx, image.Rect(0, 0, gtx.Constraints.Max.X, height), ui.Th.Divider)
		return Dimensions{Size: image.Pt(gtx.Constraints.Max.X, height)}
	})
}

func Card(gtx Context, ui *kit.Kit, content Widget) Dimensions {
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	rec := op.Record(gtx.Ops)
	dims := content(gtx)
	call := rec.Stop()
	area := image.Rectangle{Max: dims.Size}
	radius := gtx.Dp(ui.Th.RadiusLarge)
	kit.RRect(gtx, area, radius, ui.Th.Popup)
	defer clip.UniformRRect(area, radius).Push(gtx.Ops).Pop()
	call.Add(gtx.Ops)
	return dims
}

func Row(gtx Context, ui *kit.Kit, clk *widget.Clickable, options RowOpts) Dimensions {
	if clk == nil {
		return rowBody(gtx, ui, nil, options)
	}

	if options.Trailing == nil {
		return clk.Layout(gtx, func(gtx Context) Dimensions {
			Named(gtx, "")
			return rowBody(gtx, ui, clk, options)
		})
	}

	nested := gtx
	nested.Constraints.Min = image.Point{}
	rec := op.Record(gtx.Ops)
	tdims := options.Trailing(nested)
	trailing := rec.Stop()

	options.Trailing = func(gtx Context) Dimensions { return Dimensions{Size: tdims.Size} }
	dims := clk.Layout(gtx, func(gtx Context) Dimensions {
		Named(gtx, "")
		return rowBody(gtx, ui, clk, options)
	})

	off := image.Pt(dims.Size.X-gtx.Dp(8)-tdims.Size.X, (dims.Size.Y-tdims.Size.Y)/2)
	if options.Chevron {
		off.X -= gtx.Dp(24)
	}

	stack := op.Offset(off).Push(gtx.Ops)
	trailing.Add(gtx.Ops)
	stack.Pop()
	return dims
}

func rowBody(gtx Context, ui *kit.Kit, clk *widget.Clickable, options RowOpts) Dimensions {
	th := ui.Th
	gtx.Constraints.Min.X = gtx.Constraints.Max.X
	minH := gtx.Dp(RowHeight)

	if options.Subtitle == "" {
		minH = gtx.Dp(MinTouch + 4)
	}

	rec := op.Record(gtx.Ops)
	dims := layout.Inset{Left: Gutter, Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
		gtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, minH)
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				if options.Lead == nil {
					return Dimensions{}
				}

				return layout.Inset{Right: 12}.Layout(gtx, options.Lead)
			}),
			layout.Flexed(1, func(gtx Context) Dimensions {
				gtx.Constraints.Min.Y = 0
				return layout.Inset{Top: 10, Bottom: 10, Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(func(gtx Context) Dimensions {
							fg := th.Text

							if options.Danger {
								fg = th.Danger
							}

							return ui.Label(gtx, kit.TextStyle{Size: TextBody, Color: fg, MaxLines: 1}, options.Title)
						}),
						layout.Rigid(func(gtx Context) Dimensions {
							if options.Subtitle == "" {
								return Dimensions{}
							}

							return layout.Inset{Top: 2}.Layout(gtx, func(gtx Context) Dimensions {
								return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
									layout.Rigid(func(gtx Context) Dimensions {
										if options.Dot.A == 0 {
											return Dimensions{}
										}

										return layout.Inset{Right: 6}.Layout(gtx, func(gtx Context) Dimensions { return kit.Dot(gtx, options.Dot, 7) })
									}),
									layout.Flexed(1, func(gtx Context) Dimensions {
										return ui.Label(gtx, kit.TextStyle{Size: TextSub, Color: th.TextMuted, MaxLines: 1, Mono: options.Mono}, options.Subtitle)
									}),
								)
							})
						}),
					)
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if options.Value == "" {
					return Dimensions{}
				}

				return layout.Inset{Right: 4}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: TextSub, Color: th.TextFaint, MaxLines: 1}, options.Value)
				})
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if options.Trailing == nil {
					return Dimensions{}
				}

				return options.Trailing(gtx)
			}),
			layout.Rigid(func(gtx Context) Dimensions {
				if !options.Chevron {
					return Dimensions{}
				}

				return layout.Inset{Left: 2, Right: 6}.Layout(gtx, func(gtx Context) Dimensions {
					return icons.ChevronRight.Layout(gtx, 16, th.TextFaint)
				})
			}),
		)
	})
	call := rec.Stop()

	if clk != nil && clk.Pressed() {
		kit.Rect(gtx, image.Rectangle{Max: dims.Size}, th.Pressed)
	}

	call.Add(gtx.Ops)
	return dims
}

func Tile(gtx Context, ic *icons.Icon, fg, _ color.NRGBA) Dimensions {
	size := image.Pt(gtx.Dp(LeadWidth), gtx.Dp(LeadWidth))
	gtx.Constraints = layout.Exact(size)
	return layout.Center.Layout(gtx, func(gtx Context) Dimensions { return ic.Layout(gtx, LeadSize, fg) })
}

func TileFor(ui *kit.Kit, ic *icons.Icon, tint color.NRGBA) Widget {
	return func(gtx Context) Dimensions {
		fg := ui.Th.TextMuted

		if tint.A > 0 {
			fg = tint
		}

		return Tile(gtx, ic, fg, color.NRGBA{})
	}
}

func Caption(gtx Context, ui *kit.Kit, text string) Dimensions {
	return layout.Inset{Left: 4, Top: 6}.Layout(gtx, func(gtx Context) Dimensions {
		return ui.Label(gtx, kit.TextStyle{Size: TextCaption, Color: ui.Th.TextMuted, MaxLines: 4}, text)
	})
}

func Page(gtx Context, list *widget.List, children ...Widget) Dimensions {
	list.Axis = layout.Vertical
	return list.Layout(gtx, len(children), func(gtx Context, index int) Dimensions {
		in := layout.Inset{Left: Gutter, Right: Gutter, Bottom: SectionGap}

		if index == 0 {
			in.Top = 4
		}

		if index == len(children)-1 {
			in.Bottom = 40
		}

		return in.Layout(gtx, children[index])
	})
}
