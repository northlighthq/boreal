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

func (d *Dialog) loadTermImage(s config.Settings) {
	d.image.path = s.TermImage
	d.image.dim.SingleLine = true
	d.image.dim.Filter = "0123456789"
	d.image.dim.SetText(strconv.Itoa(s.TermImageDim))
	d.image.opacity.SingleLine = true
	d.image.opacity.Filter = "0123456789"
	d.image.opacity.SetText(strconv.Itoa(s.TermImageOpacity))
	d.image.chosen = make(chan string, 1)
}

func (d *Dialog) collectTermImage(s *config.Settings) {
	s.TermImage = d.image.path

	if v, err := strconv.Atoi(d.image.dim.Text()); err == nil {
		s.TermImageDim = min(max(v, config.MinOpacity), config.MaxOpacity)
	}

	if v, err := strconv.Atoi(d.image.opacity.Text()); err == nil {
		s.TermImageOpacity = min(max(v, config.MinOpacity), config.MaxOpacity)
	}
}

func (d *Dialog) updateTermImage(a base.Host, gtx C) {
	d.updateImageThumb(a)

	if d.image.choose.Clicked(gtx) {
		go d.chooseTermImage(a)
	}

	if d.image.remove.Clicked(gtx) {
		d.image.path = ""
	}

	select {
	case path := <-d.image.chosen:
		d.image.path = path
	default:
	}
}

func (d *Dialog) chooseTermImage(a base.Host) {
	file, err := a.Explorer().ChooseFile(imageExtensions...)

	if err != nil {
		return
	}

	data, err := io.ReadAll(file)
	file.Close()

	if err != nil {
		a.Toasts().Error("Couldn't read the image", err.Error())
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
		a.Toasts().Error("Couldn't save the image", err.Error())
		return
	}

	d.image.chosen <- target
	a.Invalidate()
}

func (d *Dialog) termImageRows(p page) []layout.Widget {
	k := p.k
	label := "None"

	if d.image.path != "" {
		label = filepath.Base(d.image.path)
	}

	rows := []layout.Widget{
		p.item("Background image", label, func(gtx C) D {
			return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
				layout.Rigid(func(gtx C) D {
					if d.image.path == "" {
						return D{}
					}

					return layout.Inset{Right: 8}.Layout(gtx, func(gtx C) D {
						return k.Button(gtx, &d.image.remove, kit.Ghost, nil, "Remove")
					})
				}),
				layout.Rigid(func(gtx C) D { return k.Button(gtx, &d.image.choose, kit.Secondary, nil, "Choose…") }),
			)
		}),
	}

	if d.image.path == "" {
		return rows
	}

	rows = append(rows, d.imageThumbView(p))
	rows = append(rows, p.item("Image opacity", "Lower it to let the acrylic or Mica show through the image.", d.slider(p, &d.image.opacity, percentSlider)))

	return append(rows, p.item("Image dim", "How much the terminal color covers the image.", d.slider(p, &d.image.dim, percentSlider)))
}
