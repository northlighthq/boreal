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

func (dialog *Dialog) updateEditor(app base.Host, gtx Context) {
	editor := &dialog.editor
	editor.name.SingleLine, editor.hex.SingleLine = true, true

	if editor.edit.Clicked(gtx) {
		dialog.startEditing()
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
		dialog.saveScheme(app)
	}
}

func (dialog *Dialog) startEditing() {
	editor := &dialog.editor
	background, foreground, ansi := dialog.previewColors()
	editor.colors[slotBackground] = background
	editor.colors[slotForeground] = foreground
	editor.colors[slotCursor] = foreground
	editor.colors[slotSelection] = theme.Mix(background, foreground, selectionShade)
	copy(editor.colors[slotANSI:], ansi[:])
	editor.slot = slotBackground
	editor.hex.SetText(hexText(background))
	editor.picker.Set(background)
	editor.name.SetText(dialog.editorStartName())
	editor.open = true
}

func (dialog *Dialog) editorStartName() string {
	names := theme.Schemes()

	if dialog.scheme.Value <= 0 || dialog.scheme.Value >= len(names) {
		return defaultName
	}

	return names[dialog.scheme.Value] + copySuffix
}

func (dialog *Dialog) saveScheme(app base.Host) {
	editor := &dialog.editor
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
		app.Toasts().Error("Couldn't save the scheme", err.Error())
		return
	}

	ReloadSchemes()
	dialog.scheme.Value = max(0, index(theme.Schemes(), name))
	editor.open = false
	app.Toasts().Success("Scheme saved", name+" is selected. Apply to use it.")
}

func (dialog *Dialog) editorColors() (background, foreground color.NRGBA, ansi [16]color.NRGBA, ok bool) {
	editor := &dialog.editor

	if !editor.open {
		return background, foreground, ansi, false
	}

	copy(ansi[:], editor.colors[slotANSI:])
	return editor.colors[slotBackground], editor.colors[slotForeground], ansi, true
}

func (dialog *Dialog) schemeEditorView(page page) layout.Widget {
	return page.block(func(gtx Context) Dimensions {
		ui := page.ui
		th := ui.Th
		editor := &dialog.editor
		rowLabel := func(label string) layout.FlexChild {
			return layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Bottom: 6}.Layout(gtx, func(gtx Context) Dimensions {
					return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, label)
				})
			})
		}
		swatchRow := func(first, count int) layout.FlexChild {
			return layout.Rigid(func(gtx Context) Dimensions {
				return layout.Inset{Bottom: editorRowGap}.Layout(gtx, func(gtx Context) Dimensions { return dialog.swatchRow(ui, gtx, first, count) })
			})
		}

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			rowLabel("Base"),
			swatchRow(slotBackground, len(baseLabels)),
			rowLabel("Normal"),
			swatchRow(slotANSI, len(ansiLabels)),
			rowLabel("Bright"),
			swatchRow(slotANSI+len(ansiLabels), len(ansiLabels)),
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Rigid(func(gtx Context) Dimensions { return ui.ColorPicker(gtx, &editor.picker) }),
					layout.Rigid(kit.Gap(20)),
					layout.Flexed(1, func(gtx Context) Dimensions {
						return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
							layout.Rigid(func(gtx Context) Dimensions {
								return ui.Label(gtx, kit.TextStyle{Color: th.Text, Weight: font.Medium}, slotName(editor.slot))
							}),
							layout.Rigid(kit.Gap(8)),
							layout.Rigid(page.width(hexFieldWidth, func(gtx Context) Dimensions {
								return ui.Field(gtx, &editor.hex, kit.FieldOpts{Hint: "#rrggbb", Mono: true})
							})),
							layout.Rigid(kit.Gap(18)),
							layout.Rigid(func(gtx Context) Dimensions {
								return ui.Label(gtx, kit.TextStyle{Size: th.TextSizeSmall, Color: th.TextFaint, Weight: font.Medium}, "Name")
							}),
							layout.Rigid(kit.Gap(6)),
							layout.Rigid(page.width(nameFieldWidth, func(gtx Context) Dimensions {
								return ui.Field(gtx, &editor.name, kit.FieldOpts{Hint: "Scheme name"})
							})),
						)
					}),
				)
			}),
			layout.Rigid(kit.Gap(editorRowGap)),
			layout.Rigid(func(gtx Context) Dimensions {
				return layout.Flex{}.Layout(gtx,
					layout.Flexed(1, func(gtx Context) Dimensions { return Dimensions{Size: image.Pt(gtx.Constraints.Min.X, 0)} }),
					layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &editor.discard, kit.Ghost, nil, "Cancel") }),
					layout.Rigid(kit.Gap(8)),
					layout.Rigid(func(gtx Context) Dimensions { return ui.Button(gtx, &editor.save, kit.Primary, nil, "Save scheme") }),
				)
			}),
		)
	})
}

func (dialog *Dialog) swatchRow(ui *kit.Kit, gtx Context, first, count int) Dimensions {
	th := ui.Th
	editor := &dialog.editor
	children := make([]layout.FlexChild, 0, 2*count)

	for slot := first; slot < first+count; slot++ {
		if slot > first {
			children = append(children, layout.Rigid(kit.Gap(editorGap)))
		}

		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return editor.swatch[slot].Layout(gtx, func(gtx Context) Dimensions {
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
				return Dimensions{Size: box.Max}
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

func hexText(tint color.NRGBA) string {
	return termscheme.FormatColor(packed(tint))
}

func packed(tint color.NRGBA) uint32 {
	return uint32(tint.R)<<16 | uint32(tint.G)<<8 | uint32(tint.B)
}

func (dialog *Dialog) schemeTools(page page) layout.Widget {
	if dialog.editor.open {
		return dialog.schemeEditorView(page)
	}

	return page.item("Your schemes", "Edit a copy of this scheme, or import Warp (.yaml) and Windows Terminal (.json) schemes.", dialog.schemeActions(page))
}
