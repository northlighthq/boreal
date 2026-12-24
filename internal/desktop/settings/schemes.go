package settings

import (
	"image/color"
	"io"
	"os"

	"gioui.org/layout"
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
	importedName      = "scheme"
	schemesFolderPerm = 0o700
	ansiRed           = 1
	ansiGreen         = 2
	ansiYellow        = 3
	ansiBlue          = 4
	ansiMagenta       = 5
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

func (dialog *Dialog) updateSchemes(app base.Host, gtx Context) {
	if dialog.schemes.imported == nil {
		dialog.schemes.imported = make(chan string, 1)
	}

	if dialog.schemes.importScheme.Clicked(gtx) {
		go dialog.importScheme(app)
	}

	if dialog.schemes.openFolder.Clicked(gtx) {
		openSchemesFolder(app)
	}

	select {
	case name := <-dialog.schemes.imported:
		dialog.scheme.Value = max(0, index(theme.Schemes(), name))
	default:
	}
}

func (dialog *Dialog) importScheme(app base.Host) {
	file, err := app.Explorer().ChooseFile(termscheme.Extensions...)

	if err != nil {
		return
	}

	data, err := io.ReadAll(file)
	file.Close()

	if err != nil {
		app.Toasts().Error("Couldn't read the file", err.Error())
		return
	}

	name := importedName

	if named, ok := file.(interface{ Name() string }); ok {
		name = named.Name()
	}

	dir, err := config.SchemesDir()

	if err != nil {
		app.Toasts().Error("Couldn't find the themes folder", err.Error())
		return
	}

	imported, err := termscheme.Import(dir, name, data)

	if err != nil {
		app.Toasts().Error("Couldn't import the scheme", err.Error())
		return
	}

	ReloadSchemes()
	dialog.schemes.imported <- imported[0].Name
	app.Toasts().Success("Scheme imported", imported[0].Name+" is ready. Apply to use it.")
	app.Invalidate()
}

func ReloadSchemes() {
	dir, err := config.SchemesDir()

	if err != nil {
		return
	}

	schemes, _ := termscheme.Load(dir)
	theme.SetCustomSchemes(schemes)
}

func openSchemesFolder(app base.Host) {
	dir, err := config.SchemesDir()

	if err == nil {
		err = os.MkdirAll(dir, schemesFolderPerm)
	}

	if err == nil {
		err = open.File(dir)
	}

	if err != nil {
		app.Toasts().Error("Couldn't open the themes folder", err.Error())
	}
}

func (dialog *Dialog) schemeActions(page page) layout.Widget {
	ui := page.ui

	return func(gtx Context) Dimensions {
		return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Button(gtx, &dialog.schemes.openFolder, kit.Ghost, nil, "Open folder")
			}),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Button(gtx, &dialog.editor.edit, kit.Secondary, nil, "Edit colors")
			}),
			layout.Rigid(kit.Gap(8)),
			layout.Rigid(func(gtx Context) Dimensions {
				return ui.Button(gtx, &dialog.schemes.importScheme, kit.Secondary, icons.Download, "Import…")
			}),
		)
	}
}

func (dialog *Dialog) previewColors() (background, foreground color.NRGBA, ansi [16]color.NRGBA) {
	if editedBackground, editedForeground, edited, ok := dialog.editorColors(); ok {
		return editedBackground, editedForeground, edited
	}

	names := theme.Schemes()

	if dialog.scheme.Value > 0 && dialog.scheme.Value < len(names) {
		if bg, fg, palette, ok := theme.SchemePreview(names[dialog.scheme.Value]); ok {
			for slot, value := range palette {
				ansi[slot] = rgb(value)
			}

			return rgb(bg), rgb(fg), ansi
		}
	}

	if dialog.schemes.themeColors == nil {
		dialog.schemes.themeColors = theme.Build(dialog.saved.Theme, theme.Options{})
	}

	colors := dialog.schemes.themeColors
	return colors.Background, colors.Foreground, colors.ANSI
}

func previewLine(ui *kit.Kit, gtx Context, spans []previewSpan) Dimensions {
	children := make([]layout.FlexChild, 0, len(spans))

	for _, span := range spans {
		children = append(children, layout.Rigid(func(gtx Context) Dimensions {
			return ui.Label(gtx, kit.TextStyle{Mono: true, Color: span.color, MaxLines: 1}, span.text)
		}))
	}

	return layout.Flex{}.Layout(gtx, children...)
}

func rgb(value uint32) color.NRGBA {
	return color.NRGBA{R: uint8(value >> 16), G: uint8(value >> 8), B: uint8(value), A: 0xff}
}
