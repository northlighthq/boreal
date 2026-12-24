package icons

import (
	"math"
	"strconv"

	"gioui.org/f32"
)

type segment struct {
	kind byte
	pts  [3]f32.Point
}

func parsePath(folder string) []segment {
	var out []segment
	sc := pathScanner{text: folder}
	var cur, start, ctrl f32.Point
	var cmd, prev byte

	for last := -1; sc.position != last; {
		last = sc.position

		if command, ok := sc.command(); ok {
			cmd = command
		} else if !sc.more() {
			break
		}

		rel := cmd >= 'a'
		abs := func(point f32.Point) f32.Point {
			if rel {
				return point.Add(cur)
			}

			return point
		}
		up := cmd &^ 0x20

		switch up {
		case 'M':
			cur = abs(sc.point())
			start = cur
			out = append(out, segment{kind: 'M', pts: [3]f32.Point{cur}})

			if rel {
				cmd = 'l'
			} else {
				cmd = 'L'
			}
		case 'L':
			cur = abs(sc.point())
			out = append(out, segment{kind: 'L', pts: [3]f32.Point{cur}})
		case 'H':
			x := sc.number()

			if rel {
				x += cur.X
			}

			cur.X = x
			out = append(out, segment{kind: 'L', pts: [3]f32.Point{cur}})
		case 'V':
			y := sc.number()

			if rel {
				y += cur.Y
			}

			cur.Y = y
			out = append(out, segment{kind: 'L', pts: [3]f32.Point{cur}})
		case 'C':
			c1, c2, end := abs(sc.point()), abs(sc.point()), abs(sc.point())
			out = append(out, segment{kind: 'C', pts: [3]f32.Point{c1, c2, end}})
			ctrl, cur = c2, end
		case 'S':
			c1 := cur

			if value := prev &^ 0x20; value == 'C' || value == 'S' {
				c1 = cur.Mul(2).Sub(ctrl)
			}

			c2, end := abs(sc.point()), abs(sc.point())
			out = append(out, segment{kind: 'C', pts: [3]f32.Point{c1, c2, end}})
			ctrl, cur = c2, end
		case 'Q', 'T':
			var point f32.Point

			if up == 'Q' {
				point = abs(sc.point())
			} else if value := prev &^ 0x20; value == 'Q' || value == 'T' {
				point = cur.Mul(2).Sub(ctrl)
			} else {
				point = cur
			}

			end := abs(sc.point())
			out = append(out, quadToCubic(cur, point, end))
			ctrl, cur = point, end
		case 'A':
			rx, ry := sc.number(), sc.number()
			rot := sc.number()
			large, sweep := sc.flag(), sc.flag()
			end := abs(sc.point())
			out = append(out, arcToCubics(cur, end, rx, ry, rot, large, sweep)...)
			cur = end
		case 'Z':
			out = append(out, segment{kind: 'Z'})
			cur = start
		default:
			return out
		}

		prev = cmd
	}

	return out
}

func quadToCubic(p0, point, p1 f32.Point) segment {
	c1 := p0.Add(point.Sub(p0).Mul(2.0 / 3))
	c2 := p1.Add(point.Sub(p1).Mul(2.0 / 3))
	return segment{kind: 'C', pts: [3]f32.Point{c1, c2, p1}}
}

func arcToCubics(p0, p1 f32.Point, rx, ry, rotDeg float32, large, sweep bool) []segment {
	if p0 == p1 {
		return nil
	}

	if rx == 0 || ry == 0 {
		return []segment{{kind: 'L', pts: [3]f32.Point{p1}}}
	}

	x0, y0, x1, y1 := float64(p0.X), float64(p0.Y), float64(p1.X), float64(p1.Y)
	first, second := math.Abs(float64(rx)), math.Abs(float64(ry))
	phi := float64(rotDeg) * math.Pi / 180
	cp, sp := math.Cos(phi), math.Sin(phi)

	dx, dy := (x0-x1)/2, (y0-y1)/2
	x1p := cp*dx + sp*dy
	y1p := -sp*dx + cp*dy

	if length := x1p*x1p/(first*first) + y1p*y1p/(second*second); length > 1 {
		first *= math.Sqrt(length)
		second *= math.Sqrt(length)
	}

	num := first*first*second*second - first*first*y1p*y1p - second*second*x1p*x1p
	den := first*first*y1p*y1p + second*second*x1p*x1p
	co := math.Sqrt(math.Max(0, num/den))

	if large == sweep {
		co = -co
	}

	cxp, cyp := co*first*y1p/second, -co*second*x1p/first
	cx := cp*cxp - sp*cyp + (x0+x1)/2
	cy := sp*cxp + cp*cyp + (y0+y1)/2

	angle := func(ux, uy, vx, vy float64) float64 {
		return math.Atan2(ux*vy-uy*vx, ux*vx+uy*vy)
	}
	t1 := angle(1, 0, (x1p-cxp)/first, (y1p-cyp)/second)
	dt := angle((x1p-cxp)/first, (y1p-cyp)/second, (-x1p-cxp)/first, (-y1p-cyp)/second)

	if !sweep && dt > 0 {
		dt -= 2 * math.Pi
	} else if sweep && dt < 0 {
		dt += 2 * math.Pi
	}

	count := int(math.Ceil(math.Abs(dt) / (math.Pi / 2)))
	step := dt / float64(count)
	alpha := 4.0 / 3 * math.Tan(step/4)
	at := func(progress float64) (x, y, ddx, ddy float64) {
		ct, st := math.Cos(progress), math.Sin(progress)
		x = cx + first*ct*cp - second*st*sp
		y = cy + first*ct*sp + second*st*cp
		ddx = -first*st*cp - second*ct*sp
		ddy = -first*st*sp + second*ct*cp
		return
	}

	out := make([]segment, 0, count)
	progress := t1

	for index := 0; index < count; index++ {
		ax, ay, adx, ady := at(progress)
		bx, by, bdx, bdy := at(progress + step)
		c1 := f32.Pt(float32(ax+alpha*adx), float32(ay+alpha*ady))
		c2 := f32.Pt(float32(bx-alpha*bdx), float32(by-alpha*bdy))
		end := f32.Pt(float32(bx), float32(by))

		if index == count-1 {
			end = p1
		}

		out = append(out, segment{kind: 'C', pts: [3]f32.Point{c1, c2, end}})
		progress += step
	}

	return out
}

type pathScanner struct {
	text     string
	position int
}

func (sc *pathScanner) skip() {
	for sc.position < len(sc.text) {
		switch sc.text[sc.position] {
		case ' ', ',', '\t', '\n', '\r':
			sc.position++
		default:
			return
		}
	}
}

func (sc *pathScanner) more() bool {
	sc.skip()
	return sc.position < len(sc.text)
}

func (sc *pathScanner) command() (byte, bool) {
	sc.skip()

	if sc.position >= len(sc.text) {
		return 0, false
	}

	letter := sc.text[sc.position]

	if (letter >= 'A' && letter <= 'Z') || (letter >= 'a' && letter <= 'z') {
		if letter == 'e' || letter == 'E' {
			return 0, false
		}

		sc.position++
		return letter, true
	}

	return 0, false
}

func (sc *pathScanner) number() float32 {
	sc.skip()
	next := sc.position

	if next < len(sc.text) && (sc.text[next] == '-' || sc.text[next] == '+') {
		next++
	}

	dot := false

	for next < len(sc.text) {
		letter := sc.text[next]

		switch {
		case letter >= '0' && letter <= '9':
		case letter == '.' && !dot:
			dot = true
		case letter == 'e' || letter == 'E':
			next++

			if next < len(sc.text) && (sc.text[next] == '-' || sc.text[next] == '+') {
				next++
			}

			continue
		default:
			goto done
		}

		next++
	}

done:
	number, _ := strconv.ParseFloat(sc.text[sc.position:next], 32)
	sc.position = next
	return float32(number)
}

func (sc *pathScanner) flag() bool {
	sc.skip()

	if sc.position < len(sc.text) {
		letter := sc.text[sc.position]
		sc.position++
		return letter == '1'
	}

	return false
}

func (sc *pathScanner) point() f32.Point {
	x := sc.number()
	y := sc.number()
	return f32.Pt(x, y)
}
