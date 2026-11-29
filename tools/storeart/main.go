// Command storeart draws the app icon and the Microsoft Store logo images, so
// they can be redrawn whenever the design changes. Run from the repo root:
//
//	go run ./tools/storeart
//
// It writes build/appicon.png (the source of every app and package icon) and
// the Store images into docs/store/. Drawing uses golang.org/x/image (the Go
// team's vector rasterizer and the BSD-licensed Go fonts), so no other tool or
// font licence is involved.
package main

import (
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
	"golang.org/x/image/vector"
)

// The app's own colours (frontend/public/style.css); orange is the addon's
// title colour.
var (
	bg     = color.NRGBA{0x12, 0x12, 0x18, 0xff}
	plate  = color.NRGBA{0x1c, 0x1c, 0x25, 0xff}
	orange = color.NRGBA{0xff, 0x80, 0x00, 0xff}
	light  = color.NRGBA{0xec, 0xec, 0xf3, 0xff}
	muted  = color.NRGBA{0x9a, 0x9a, 0xb0, 0xff}
)

func main() {
	write("build/appicon.png", icon(1024))
	for _, s := range []int{300, 150, 71} {
		write(filepath.Join("docs/store", sizeName("tile", s, s)), icon(s))
	}
	write("docs/store/box-2160x2160.png", boxArt(2160))
	write("docs/store/box-1080x1080.png", boxArt(1080))
	write("docs/store/poster-1440x2160.png", poster(1440, 2160))
	write("docs/store/poster-720x1080.png", poster(720, 1080))
}

func sizeName(kind string, w, h int) string {
	return fmt.Sprintf("%s-%dx%d.png", kind, w, h)
}

// icon is the square app icon on a transparent background.
func icon(s int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, s, s))
	drawIcon(dst, 0, 0, float32(s))
	return dst
}

// boxArt is the 1:1 Store logo: the icon above the app's name.
func boxArt(s int) *image.RGBA {
	dst := canvas(s, s)
	f := float32(s)
	drawIcon(dst, f*0.24, f*0.11, f*0.52)
	title(dst, f*0.74, f*0.075, s)
	return dst
}

// poster is the 9:16 Store logo: the icon, the app's name and what it does.
func poster(w, h int) *image.RGBA {
	dst := canvas(w, h)
	fw, fh := float32(w), float32(h)
	drawIcon(dst, fw*0.17, fh*0.12, fw*0.66)
	title(dst, fh*0.62, fw*0.07, w)
	line(dst, goregular.TTF, "Your guild's Armory data,", fh*0.78, fw*0.045, w, muted)
	line(dst, goregular.TTF, "in game", fh*0.78+fw*0.065, fw*0.045, w, muted)
	return dst
}

func canvas(w, h int) *image.RGBA {
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.NewUniform(bg), image.Point{}, draw.Src)
	return dst
}

// drawIcon draws the icon in an s by s square at (x, y): a rounded plate
// holding an orange guild shield, with a three-row roster list cut into it.
func drawIcon(dst *image.RGBA, x, y, s float32) {
	at := func(u, v float32) (float32, float32) { return x + u*s, y + v*s }

	fill(dst, func(z *vector.Rasterizer) { roundRect(z, x, y, x+s, y+s, 0.2*s) }, plate)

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
	}, orange)

	t := 0.065 * s // row thickness
	for i, end := range []float32{0.68, 0.68, 0.60} {
		cy := y + (0.31+float32(i)*0.15)*s
		bx, _ := at(0.32, 0)
		ex, _ := at(end, 0)
		lx, _ := at(0.43, 0)
		fill(dst, func(z *vector.Rasterizer) { roundRect(z, bx, cy-t/2, bx+t, cy+t/2, t/2) }, plate)
		fill(dst, func(z *vector.Rasterizer) { roundRect(z, lx, cy-t/2, ex, cy+t/2, t/2) }, plate)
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

// title writes the app's name on two lines, "Ultimate Guild Roster" in orange
// and "Helper" in white, the first baseline at y.
func title(dst *image.RGBA, y, size float32, w int) {
	line(dst, gobold.TTF, "Ultimate Guild Roster", y, size, w, orange)
	line(dst, gobold.TTF, "Helper", y+size*1.25, size, w, light)
}

// line writes text centred across a canvas w wide, shrinking the font until it
// fits inside a 6% margin on each side.
func line(dst *image.RGBA, ttf []byte, text string, y, size float32, w int, c color.Color) {
	f, err := opentype.Parse(ttf)
	if err != nil {
		log.Fatal(err)
	}
	max := fixed.I(int(float32(w) * 0.88))
	for ; size > 4; size *= 0.95 {
		face, err := opentype.NewFace(f, &opentype.FaceOptions{Size: float64(size), DPI: 72, Hinting: font.HintingNone})
		if err != nil {
			log.Fatal(err)
		}
		d := font.Drawer{Dst: dst, Src: image.NewUniform(c), Face: face}
		width := d.MeasureString(text)
		if width > max {
			continue
		}
		d.Dot = fixed.Point26_6{X: (fixed.I(w) - width) / 2, Y: fixed.I(int(y))}
		d.DrawString(text)
		return
	}
}

func write(path string, img image.Image) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		log.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		log.Fatal(err)
	}
	if err := png.Encode(f, img); err != nil {
		log.Fatal(err)
	}
	if err := f.Close(); err != nil {
		log.Fatal(err)
	}
	log.Printf("wrote %s", path)
}
