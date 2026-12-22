package settings

import (
	"image"
	"image/color"
	"strings"

	"gioui.org/font"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/termscheme"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	slotBackground = 0
	slotForeground = 1
	slotCursor     = 2
	slotSelection  = 3
	slotANSI       = 4
	colorSlots     = slotANSI + 16
	editorSwatch   = unit.Dp(28)
	editorGap      = unit.Dp(6)
	editorRowGap   = unit.Dp(10)
	selectedRing   = unit.Dp(2)
	hexFieldWidth  = unit.Dp(120)
	nameFieldWidth = unit.Dp(220)
	defaultName    = "My scheme"
	copySuffix     = " copy"
	selectionShade = 0.25
)

var (
	baseLabels = []string{"Background", "Text", "Cursor", "Selection"}
	ansiLabels = []string{"Black", "Red", "Green", "Yellow", "Blue", "Magenta", "Cyan", "White"}
)

type schemeEditor struct {
	open    bool
	slot    int
	colors  [colorSlots]color.NRGBA
	swatch  [colorSlots]widget.Clickable
	name    widget.Editor
	hex     widget.Editor
	edit    widget.Clickable
	save    widget.Clickable
	discard widget.Clickable
	picker  kit.ColorPicker
}

func (d *Dialog) updateEditor(a base.Host, gtx C) {
	editor := &d.editor
	editor.name.SingleLine, editor.hex.SingleLine = true, true

	if editor.edit.Clicked(gtx) {
		d.startEditing()
	}

	if !editor.open {
		return
	}

	if editor.discard.Clicked(gtx) {
		editor.open = false
	}

	for slot := range editor.swatch {
		if editor.swatch[slot].Clicked(gtx) {
			editor.slot = slot
			editor.hex.SetText(hexText(editor.colors[slot]))
			editor.picker.Set(editor.colors[slot])
		}
	}

	for {
		event, ok := editor.hex.Update(gtx)

		if !ok {
			break
		}

		if _, changed := event.(widget.ChangeEvent); !changed {
			continue
		}

		if value, err := termscheme.ParseColor(editor.hex.Text()); err == nil {
			editor.colors[editor.slot] = rgb(value)
			editor.picker.Set(editor.colors[editor.slot])
		}
	}

	if editor.picker.Changed() {
		editor.colors[editor.slot] = editor.picker.Color()
		editor.hex.SetText(hexText(editor.colors[editor.slot]))
	}

	if editor.save.Clicked(gtx) {
		d.saveScheme(a)
	}
}

func (d *Dialog) startEditing() {
	editor := &d.editor
	background, foreground, ansi := d.previewColors()
	editor.colors[slotBackground] = background
	editor.colors[slotForeground] = foreground
	editor.colors[slotCursor] = foreground
	editor.colors[slotSelection] = theme.Mix(background, foreground, selectionShade)
	copy(editor.colors[slotANSI:], ansi[:])
	editor.slot = slotBackground
	editor.hex.SetText(hexText(background))
	editor.picker.Set(background)
	editor.name.SetText(d.editorStartName())
	editor.open = true
}

func (d *Dialog) editorStartName() string {
	names := theme.Schemes()

	if d.scheme.Value <= 0 || d.scheme.Value >= len(names) {
		return defaultName
	}

	return names[d.scheme.Value] + copySuffix
}

func (d *Dialog) saveScheme(a base.Host) {
	editor := &d.editor
	name := strings.TrimSpace(editor.name.Text())
	scheme := termscheme.Scheme{
		Name:       name,
		Background: packed(editor.colors[slotBackground]),
		Foreground: packed(editor.colors[slotForeground]),
		Cursor:     packed(editor.colors[slotCursor]),
		Selection:  packed(editor.colors[slotSelection]),
		HasCursor:  true,
		HasSelect:  true,
	}

	for slot := range scheme.ANSI {
		scheme.ANSI[slot] = packed(editor.colors[slotANSI+slot])
	}

	dir, err := config.SchemesDir()

	if err == nil {
		_, err = termscheme.Save(dir, scheme)
	}

	if err != nil {
		a.Toasts().Error("Couldn't save the scheme", err.Error())
		return
	}

	ReloadSchemes()
	d.scheme.Value = max(0, index(theme.Schemes(), name))
	editor.open = false
	a.Toasts().Success("Scheme saved", name+" is selected. Apply to use it.")
}

func (d *Dialog) editorColors() (background, foreground color.NRGBA, ansi [16]color.NRGBA, ok bool) {
	editor := &d.editor

	if !editor.open {
		return background, foreground, ansi, false
	}

	copy(ansi[:], editor.colors[slotANSI:])
	return editor.colors[slotBackground], editor.colors[slotForeground], ansi, true
}

func (d *Dialog) schemeEditorView(p page) layout.Widget {
	return p.block(func(gtx C) D {
		k := p.k
		th := k.Th
		editor := &d.editor
		rowLabel := func(label string) layout.FlexChild {
			return layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx C) D {
					return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, label)
				})
			})
		}
		swatchRow := func(first, count int) layout.FlexChild {
			return layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: editorRowGap}.Layout(gtx, func(gtx C) D { return d.swatchRow(k, gtx, first, count) })
			})
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			rowLabel("Base"),
			swatchRow(slotBackground, len(baseLabels)),
			rowLabel("Normal"),
			swatchRow(slotANSI, len(ansiLabels)),
			rowLabel("Bright"),
			swatchRow(slotANSI+len(ansiLabels), len(ansiLabels)),
			layout.Rigid(func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx C) D { return k.ColorPicker(gtx, &editor.picker) }),
					layout.Rigid(kit.Gap(20)),
					layout.Flexed(1, func(gtx C) D {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								return k.Label(gtx, kit.TextStyle{Color: th.Text, Weight: font.Medium}, slotName(editor.slot))
							}),
							layout.Rigid(kit.Gap(8)),
							layout.Rigid(p.width(hexFieldWidth, func(gtx C) D {
								return k.Field(gtx, &editor.hex, kit.FieldOpts{Hint: "#rrggbb", Mono: true})
							})),
							layout.Rigid(kit.Gap(18)),
							layout.Rigid(func(gtx C) D {
								return k.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, "Name")
							}),
							layout.Rigid(kit.Gap(6)),
							layout.Rigid(p.width(nameFieldWidth, func(gtx C) D {
								return k.Field(gtx, &editor.name, kit.FieldOpts{Hint: "Scheme name"})
							})),
						)
					}),
				)
			}),
			layout.Rigid(kit.Gap(editorRowGap)),
			layout.Rigid(func(gtx C) D {
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D { return D{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(func(gtx C) D { return k.Button(gtx, &editor.discard, kit.Ghost, nil, "Cancel") }),
					layout.Rigid(kit.Gap(8)),
					layout.Rigid(func(gtx C) D { return k.Button(gtx, &editor.save, kit.Primary, nil, "Save scheme") }),
				)
			}),
		)
	})
}

func (d *Dialog) swatchRow(k *kit.Kit, gtx C, first, count int) D {
	th := k.Th
	editor := &d.editor
	children := make([]layout.FlexChild, 0, 2*count)

	for slot := first; slot < first+count; slot++ {
		if slot > first {
			children = append(children, layout.Rigid(kit.Gap(editorGap)))
		}

		children = append(children, layout.Rigid(func(gtx C) D {
			return editor.swatch[slot].Layout(gtx, func(gtx C) D {
				size := gtx.Dp(editorSwatch)
				box := image.Rectangle{Max: image.Pt(size, size)}
				radius := gtx.Dp(th.RadiusSmall)
				kit.RRect(gtx, box, radius, editor.colors[slot])
				kit.Border(gtx, box, radius, 1, th.Border)

				if slot == editor.slot {
					ring := gtx.Dp(selectedRing)
					kit.Border(gtx, box.Inset(-ring), radius+ring, float32(ring), th.Text)
				}

				kit.Cursor(gtx, box.Max, pointer.CursorPointer)
				return D{Size: box.Max}
			})
		}))
	}

	return layout.Flex{}.Layout(gtx, children...)
}

func slotName(slot int) string {
	if slot < slotANSI {
		return baseLabels[slot]
	}

	ansi := slot - slotANSI

	if ansi >= len(ansiLabels) {
		return "Bright " + strings.ToLower(ansiLabels[ansi-len(ansiLabels)])
	}

	return ansiLabels[ansi]
}

func hexText(c color.NRGBA) string {
	return termscheme.FormatColor(packed(c))
}

func packed(c color.NRGBA) uint32 {
	return uint32(c.R)<<16 | uint32(c.G)<<8 | uint32(c.B)
}

func (d *Dialog) schemeTools(p page) layout.Widget {
	if d.editor.open {
		return d.schemeEditorView(p)
	}

	return p.item("Your schemes", "Edit a copy of this scheme, or import Warp (.yaml) and Windows Terminal (.json) schemes.", d.schemeActions(p))
}
