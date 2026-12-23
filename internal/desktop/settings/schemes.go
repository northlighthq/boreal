package settings

import (
	"image/color"
	"io"
	"os"

	"gioui.org/layout"
	"gioui.org/unit"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/icons"
	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/common/theme"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/core/termscheme"
	"github.com/northlighthq/windgate/internal/desktop/base"
	"github.com/northlighthq/windgate/internal/platform/open"
)

const (
	previewPadding    = unit.Dp(14)
	previewLineGap    = unit.Dp(4)
	swatchTopGap      = unit.Dp(12)
	importedName      = "scheme"
	schemesFolderPerm = 0o700
	ansiRed           = 1
	ansiGreen         = 2
	ansiYellow        = 3
	ansiBlue          = 4
	ansiMagenta       = 5
	ansiBrightBlack   = 8
)

type schemeImport struct {
	importScheme widget.Clickable
	openFolder   widget.Clickable
	imported     chan string
	themeColors  *theme.Theme
}

type previewSpan struct {
	text  string
	color color.NRGBA
}

func (d *Dialog) updateSchemes(a base.Host, gtx C) {
	if d.schemes.imported == nil {
		d.schemes.imported = make(chan string, 1)
	}

	if d.schemes.importScheme.Clicked(gtx) {
		go d.importScheme(a)
	}

	if d.schemes.openFolder.Clicked(gtx) {
		openSchemesFolder(a)
	}

	select {
	case name := <-d.schemes.imported:
		d.scheme.Value = max(0, index(theme.Schemes(), name))
	default:
	}
}

func (d *Dialog) importScheme(a base.Host) {
	file, err := a.Explorer().ChooseFile(termscheme.Extensions...)

	if err != nil {
		return
	}

	data, err := io.ReadAll(file)
	file.Close()

	if err != nil {
		a.Toasts().Error("Couldn't read the file", err.Error())
		return
	}

	name := importedName

	if named, ok := file.(interface{ Name() string }); ok {
		name = named.Name()
	}

	dir, err := config.SchemesDir()

	if err != nil {
		a.Toasts().Error("Couldn't find the themes folder", err.Error())
		return
	}

	imported, err := termscheme.Import(dir, name, data)

	if err != nil {
		a.Toasts().Error("Couldn't import the scheme", err.Error())
		return
	}

	ReloadSchemes()
	d.schemes.imported <- imported[0].Name
	a.Toasts().Success("Scheme imported", imported[0].Name+" is ready. Apply to use it.")
	a.Invalidate()
}

func ReloadSchemes() {
	dir, err := config.SchemesDir()

	if err != nil {
		return
	}

	schemes, _ := termscheme.Load(dir)
	theme.SetCustomSchemes(schemes)
}

func openSchemesFolder(a base.Host) {
	dir, err := config.SchemesDir()

	if err == nil {
		err = os.MkdirAll(dir, schemesFolderPerm)
	}

	if err == nil {
		err = open.File(dir)
	}

	if err != nil {
		a.Toasts().Error("Couldn't open the themes folder", err.Error())
	}
}

func (d *Dialog) schemeActions(p page) layout.Widget {
	k := p.k

	return func(gtx C) D {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D { return k.Button(gtx, &d.schemes.openFolder, kit.Ghost, nil, "Open folder") }),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(func(gtx C) D { return k.Button(gtx, &d.editor.edit, kit.Secondary, nil, "Edit colors") }),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(func(gtx C) D {
				return k.Button(gtx, &d.schemes.importScheme, kit.Secondary, icons.Download, "Import…")
			}),
		)
	}
}

func (d *Dialog) previewColors() (background, foreground color.NRGBA, ansi [16]color.NRGBA) {
	if editedBackground, editedForeground, edited, ok := d.editorColors(); ok {
		return editedBackground, editedForeground, edited
	}

	names := theme.Schemes()

	if d.scheme.Value > 0 && d.scheme.Value < len(names) {
		if bg, fg, palette, ok := theme.SchemePreview(names[d.scheme.Value]); ok {
			for slot, value := range palette {
				ansi[slot] = rgb(value)
			}

			return rgb(bg), rgb(fg), ansi
		}
	}

	if d.schemes.themeColors == nil {
		d.schemes.themeColors = theme.Build(d.s.Theme, theme.Options{})
	}

	colors := d.schemes.themeColors
	return colors.Background, colors.Foreground, colors.ANSI
}

func previewLine(k *kit.Kit, gtx C, spans []previewSpan) D {
	children := make([]layout.FlexChild, 0, len(spans))

	for _, span := range spans {
		children = append(children, layout.Rigid(func(gtx C) D {
			return k.Label(gtx, kit.TextStyle{Mono: true, Color: span.color, MaxLines: 1}, span.text)
		}))
	}

	return layout.Flex{}.Layout(gtx, children...)
}

func rgb(value uint32) color.NRGBA {
	return color.NRGBA{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 0xff}
}
