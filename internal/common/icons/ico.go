package icons

import (
	"bytes"
	"encoding/binary"
	"image"
	"image/color"
	"image/draw"

	"gioui.org/f32"
	"golang.org/x/image/vector"
)

const (
	icoHeaderSize = 6
	icoEntrySize  = 16
	dibHeaderSize = 40
	icoType       = 1
	icoDepth      = 32
)

var icoSizes = []int{16, 20, 24, 32, 40, 48, 64}

type icoEntry struct {
	Width, Height, Colors, Reserved uint8
	Planes, Depth                   uint16
	Size, Offset                    uint32
}

type dibHeader struct {
	Size          uint32
	Width, Height int32
	Planes, Depth uint16
	Rest          [6]uint32
}

func (icon *Icon) ICO(tint color.NRGBA, inset float32) []byte {
	rasters := make([]*image.NRGBA, len(icoSizes))

	for index, size := range icoSizes {
		rasters[index] = icon.raster(size, tint, inset)
	}

	return EncodeICO(rasters)
}

func EncodeICO(rasters []*image.NRGBA) []byte {
	var entries, images bytes.Buffer
	offset := icoHeaderSize + icoEntrySize*len(rasters)

	binary.Write(&entries, binary.LittleEndian, []uint16{0, icoType, uint16(len(rasters))})

	for _, raster := range rasters {
		size := raster.Rect.Dx()
		start := images.Len()
		writeDIB(&images, raster)
		binary.Write(&entries, binary.LittleEndian, icoEntry{
			Width:  uint8(size),
			Height: uint8(size),
			Planes: 1,
			Depth:  icoDepth,
			Size:   uint32(images.Len() - start),
			Offset: uint32(offset + start),
		})
	}

	return append(entries.Bytes(), images.Bytes()...)
}

func (icon *Icon) raster(size int, tint color.NRGBA, inset float32) *image.NRGBA {
	scale := float32(size) * (1 - 2*inset) / viewBox
	margin := float32(size) * inset
	at := func(point f32.Point) (float32, float32) {
		return point.X*scale + margin, point.Y*scale + margin
	}

	rasterizer := vector.NewRasterizer(size, size)

	for _, sg := range icon.segs {
		x, y := at(sg.pts[0])

		switch sg.kind {
		case 'M':
			rasterizer.ClosePath()
			rasterizer.MoveTo(x, y)
		case 'L':
			rasterizer.LineTo(x, y)
		case 'C':
			secondX, secondY := at(sg.pts[1])
			endX, endY := at(sg.pts[2])
			rasterizer.CubeTo(x, y, secondX, secondY, endX, endY)
		case 'Z':
			rasterizer.ClosePath()
		}
	}

	rasterizer.ClosePath()
	mask := image.NewAlpha(image.Rect(0, 0, size, size))
	rasterizer.DrawOp = draw.Src
	rasterizer.Draw(mask, mask.Bounds(), image.Opaque, image.Point{})

	out := image.NewNRGBA(mask.Bounds())

	for index, coverage := range mask.Pix {
		copy(out.Pix[index*4:], []uint8{tint.R, tint.G, tint.B, coverage})
	}

	return out
}

func writeDIB(out *bytes.Buffer, img *image.NRGBA) {
	size := img.Rect.Dx()
	binary.Write(out, binary.LittleEndian, dibHeader{Size: dibHeaderSize, Width: int32(size), Height: int32(2 * size), Planes: 1, Depth: icoDepth})

	for y := size - 1; y >= 0; y-- {
		for x := range size {
			pixel := img.NRGBAAt(x, y)
			out.Write([]byte{pixel.B, pixel.G, pixel.R, pixel.A})
		}
	}

	maskStride := (size + 31) / 32 * 4
	out.Write(make([]byte, maskStride*size))
}
