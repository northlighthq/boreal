package icons

import (
	"gioui.org/f32"
	"gioui.org/op"
	"gioui.org/op/clip"
)

const curveSamples = 8

func mingcute(name string) *Icon {
	d, ok := mingcutePaths[name]

	if !ok {
		panic("icons: no such icon " + name)
	}

	segs := evenOdd(parsePath(d))

	return outlined(func(ops *op.Ops, s float32) clip.PathSpec {
		return build(ops, segs, s/24)
	})
}

func build(ops *op.Ops, segs []segment, k float32) clip.PathSpec {
	var p clip.Path
	p.Begin(ops)

	for _, sg := range segs {
		switch sg.kind {
		case 'M':
			p.MoveTo(sg.pts[0].Mul(k))
		case 'L':
			p.LineTo(sg.pts[0].Mul(k))
		case 'C':
			p.CubeTo(sg.pts[0].Mul(k), sg.pts[1].Mul(k), sg.pts[2].Mul(k))
		case 'Z':
			p.Close()
		}
	}

	return p.End()
}

func evenOdd(segs []segment) []segment {
	contours := splitContours(segs)
	polygons := make([][]f32.Point, len(contours))

	for i, contour := range contours {
		polygons[i] = flatten(contour)
	}

	var out []segment

	for i, contour := range contours {
		depth := 0

		for j, other := range polygons {
			if j != i && len(polygons[i]) > 0 && inside(polygons[i][0], other) {
				depth++
			}
		}

		clockwise := signedArea(polygons[i]) > 0

		if clockwise != (depth%2 == 0) {
			contour = reverse(contour)
		}

		out = append(out, contour...)
	}

	return out
}

func splitContours(segs []segment) [][]segment {
	var contours [][]segment

	for _, sg := range segs {
		if sg.kind == 'M' || len(contours) == 0 {
			contours = append(contours, nil)
		}

		contours[len(contours)-1] = append(contours[len(contours)-1], sg)
	}

	return contours
}

func flatten(contour []segment) []f32.Point {
	var points []f32.Point
	var cur f32.Point

	for _, sg := range contour {
		switch sg.kind {
		case 'M', 'L':
			cur = sg.pts[0]
			points = append(points, cur)
		case 'C':
			for step := 1; step <= curveSamples; step++ {
				t := float32(step) / curveSamples
				u := 1 - t
				points = append(points, cur.Mul(u*u*u).Add(sg.pts[0].Mul(3*u*u*t)).Add(sg.pts[1].Mul(3*u*t*t)).Add(sg.pts[2].Mul(t*t*t)))
			}

			cur = sg.pts[2]
		}
	}

	return points
}

func signedArea(polygon []f32.Point) float32 {
	area := float32(0)

	for i, point := range polygon {
		next := polygon[(i+1)%len(polygon)]
		area += point.X*next.Y - next.X*point.Y
	}

	return area / 2
}

func inside(point f32.Point, polygon []f32.Point) bool {
	in := false

	for i, current := range polygon {
		previous := polygon[(i+len(polygon)-1)%len(polygon)]

		if (current.Y > point.Y) == (previous.Y > point.Y) {
			continue
		}

		crossX := previous.X + (point.Y-previous.Y)/(current.Y-previous.Y)*(current.X-previous.X)

		if point.X < crossX {
			in = !in
		}
	}

	return in
}

func reverse(contour []segment) []segment {
	var points []f32.Point
	var cur f32.Point

	for _, sg := range contour {
		switch sg.kind {
		case 'M', 'L':
			cur = sg.pts[0]
		case 'C':
			cur = sg.pts[2]
		default:
			continue
		}

		points = append(points, cur)
	}

	if len(points) == 0 {
		return contour
	}

	out := []segment{{kind: 'M', pts: [3]f32.Point{points[len(points)-1]}}}
	drawn := 0

	for i := len(contour) - 1; i >= 0; i-- {
		sg := contour[i]

		if sg.kind == 'M' || sg.kind == 'Z' {
			continue
		}

		drawn++
		to := points[len(points)-1-drawn]

		if sg.kind == 'C' {
			out = append(out, segment{kind: 'C', pts: [3]f32.Point{sg.pts[1], sg.pts[0], to}})
			continue
		}

		out = append(out, segment{kind: 'L', pts: [3]f32.Point{to}})
	}

	return append(out, segment{kind: 'Z'})
}
