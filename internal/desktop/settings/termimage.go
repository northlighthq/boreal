package settings

import (
	"io"
	"os"
	"path/filepath"
	"strconv"

	"gioui.org/layout"
	"gioui.org/widget"

	"github.com/northlighthq/windgate/internal/common/kit"
	"github.com/northlighthq/windgate/internal/core/config"
	"github.com/northlighthq/windgate/internal/desktop/base"
)

const (
	imagesFolderPerm  = 0o700
	imageFilePerm     = 0o600
	imageFallbackName = "background.png"
)

var imageExtensions = []string{".png", ".jpg", ".jpeg"}

type termImagePicker struct {
	path    string
	dim     widget.Editor
	opacity widget.Editor
	choose  widget.Clickable
	remove  widget.Clickable
	chosen  chan string
	thumb   imageThumb
}

func (dialog *Dialog) loadTermImage(settings config.Settings) {
	dialog.image.path = settings.TermImage
	dialog.image.dim.SingleLine = true
	dialog.image.dim.Filter = "0123456789"
	dialog.image.dim.SetText(strconv.Itoa(settings.TermImageDim))
	dialog.image.opacity.SingleLine = true
	dialog.image.opacity.Filter = "0123456789"
	dialog.image.opacity.SetText(strconv.Itoa(settings.TermImageOpacity))
	dialog.image.chosen = make(chan string, 1)
}

func (dialog *Dialog) collectTermImage(settings *config.Settings) {
	settings.TermImage = dialog.image.path

	if number, err := strconv.Atoi(dialog.image.dim.Text()); err == nil {
		settings.TermImageDim = min(max(number, config.MinOpacity), config.MaxOpacity)
	}

	if number, err := strconv.Atoi(dialog.image.opacity.Text()); err == nil {
		settings.TermImageOpacity = min(max(number, config.MinOpacity), config.MaxOpacity)
	}
}

func (dialog *Dialog) updateTermImage(app base.Host, gtx Context) {
	dialog.updateImageThumb(app)

	if dialog.image.choose.Clicked(gtx) {
		go dialog.chooseTermImage(app)
	}

	if dialog.image.remove.Clicked(gtx) {
		dialog.image.path = ""
	}

	select {
	case path := <-dialog.image.chosen:
		dialog.image.path = path
	default:
	}
}

func (dialog *Dialog) chooseTermImage(app base.Host) {
	file, err := app.Explorer().ChooseFile(imageExtensions...)

	if err != nil {
		return
	}

	data, err := io.ReadAll(file)
	file.Close()

	if err != nil {
		app.Toasts().Error("Couldn't read the image", err.Error())
		return
	}

	name := imageFallbackName

	if named, ok := file.(interface{ Name() string }); ok {
		name = filepath.Base(named.Name())
	}

	dir, err := config.ImagesDir()

	if err == nil {
		err = os.MkdirAll(dir, imagesFolderPerm)
	}

	target := filepath.Join(dir, name)

	if err == nil {
		err = os.WriteFile(target, data, imageFilePerm)
	}

	if err != nil {
		app.Toasts().Error("Couldn't save the image", err.Error())
		return
	}

	dialog.image.chosen <- target
	app.Invalidate()
}

func (dialog *Dialog) termImageRows(page page) []layout.Widget {
	ui := page.ui
	label := "None"

	if dialog.image.path != "" {
		label = filepath.Base(dialog.image.path)
	}

	rows := []layout.Widget{
		page.item("Background image", label, func(gtx Context) Dimensions {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx Context) Dimensions {
					if dialog.image.path == "" {
						return Dimensions{}
					}

					return layout.Inset{Right: 8}.Layout(gtx, func(gtx Context) Dimensions {
						return ui.Button(gtx, &dialog.image.remove, kit.Ghost, nil, "Remove")
					})
				}),
				layout.Rigid(func(gtx Context) Dimensions {
					return ui.Button(gtx, &dialog.image.choose, kit.Secondary, nil, "Choose…")
				}),
			)
		}),
	}

	if dialog.image.path == "" {
		return rows
	}

	rows = append(rows, dialog.imageThumbView(page))
	rows = append(rows, page.item("Image opacity", "Lower it to let the acrylic or Mica show through the image.", dialog.slider(page, &dialog.image.opacity, percentSlider)))

	return append(rows, page.item("Image dim", "How much the terminal color covers the image.", dialog.slider(page, &dialog.image.dim, percentSlider)))
}
