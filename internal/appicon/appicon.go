// Package appicon draws the app's icon at any size: a rounded plate holding an
// orange guild shield, with a three-row roster list cut into it. Drawing it at
// each size, rather than shrinking one large image, keeps the small taskbar
// sizes sharp.
package appicon

import (
	"image"
	"image/color"

	"golang.org/x/image/vector"
)

// The app's own colours (frontend/public/style.css); orange is the addon's
// title colour.
var (
	Background = color.NRGBA{0x12, 0x12, 0x18, 0xff}
	Plate      = color.NRGBA{0x1c, 0x1c, 0x25, 0xff}
	Orange     = color.NRGBA{0xff, 0x80, 0x00, 0xff}
	Light      = color.NRGBA{0xec, 0xec, 0xf3, 0xff}
	Muted      = color.NRGBA{0x9a, 0x9a, 0xb0, 0xff}
)

// Icon is the square icon, s pixels across, on a transparent background.
func Icon(s int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, s, s))
	Draw(dst, 0, 0, float32(s))
	return dst
}

// Draw draws the icon in an s by s square at (x, y) on dst.
func Draw(dst *image.RGBA, x, y, s float32) {
	at := func(u, v float32) (float32, float32) { return x + u*s, y + v*s }

	fill(dst, func(z *vector.Rasterizer) { roundRect(z, x, y, x+s, y+s, 0.2*s) }, Plate)

	fill(dst, func(z *vector.Rasterizer) {
		z.MoveTo(at(0.22, 0.16))
		z.LineTo(at(0.78, 0.16))
		z.LineTo(at(0.78, 0.50))
		cx, cy := at(0.78, 0.76)
		px, py := at(0.50, 0.89)
		z.QuadTo(cx, cy, px, py)
		cx, cy = at(0.22, 0.76)
		px, py = at(0.22, 0.50)
		z.QuadTo(cx, cy, px, py)
		z.ClosePath()
	}, Orange)

	t := 0.065 * s // row thickness
	for i, end := range []float32{0.68, 0.68, 0.60} {
		cy := y + (0.31+float32(i)*0.15)*s
		bx, _ := at(0.32, 0)
		ex, _ := at(end, 0)
		lx, _ := at(0.43, 0)
		fill(dst, func(z *vector.Rasterizer) { roundRect(z, bx, cy-t/2, bx+t, cy+t/2, t/2) }, Plate)
		fill(dst, func(z *vector.Rasterizer) { roundRect(z, lx, cy-t/2, ex, cy+t/2, t/2) }, Plate)
	}
}

// fill rasterizes the path that shape draws and paints it in c.
func fill(dst *image.RGBA, shape func(z *vector.Rasterizer), c color.Color) {
	b := dst.Bounds()
	z := vector.NewRasterizer(b.Dx(), b.Dy())
	shape(z)
	z.Draw(dst, b, image.NewUniform(c), image.Point{})
}

// roundRect adds a rectangle with corners of radius r, as cubic arcs.
func roundRect(z *vector.Rasterizer, x0, y0, x1, y1, r float32) {
	k := 0.5523 * r
	z.MoveTo(x0+r, y0)
	z.LineTo(x1-r, y0)
	z.CubeTo(x1-r+k, y0, x1, y0+r-k, x1, y0+r)
	z.LineTo(x1, y1-r)
	z.CubeTo(x1, y1-r+k, x1-r+k, y1, x1-r, y1)
	z.LineTo(x0+r, y1)
	z.CubeTo(x0+r-k, y1, x0, y1-r+k, x0, y1-r)
	z.LineTo(x0, y0+r)
	z.CubeTo(x0, y0+r-k, x0+r-k, y0, x0+r, y0)
	z.ClosePath()
}
