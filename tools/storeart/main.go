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

	"github.com/Pimptasty/Ultimate-Guild-Roster-Helper-App/internal/appicon"
)

var (
	bg     = appicon.Background
	orange = appicon.Orange
	light  = appicon.Light
	muted  = appicon.Muted
)

func main() {
	write("build/appicon.png", appicon.Icon(1024))
	for _, s := range []int{300, 150, 71} {
		write(filepath.Join("docs/store", sizeName("tile", s, s)), appicon.Icon(s))
	}
	write("docs/store/box-2160x2160.png", boxArt(2160))
	write("docs/store/box-1080x1080.png", boxArt(1080))
	write("docs/store/poster-1440x2160.png", poster(1440, 2160))
	write("docs/store/poster-720x1080.png", poster(720, 1080))
}

func sizeName(kind string, w, h int) string {
	return fmt.Sprintf("%s-%dx%d.png", kind, w, h)
}

// boxArt is the 1:1 Store logo: the icon above the app's name.
func boxArt(s int) *image.RGBA {
	dst := canvas(s, s)
	f := float32(s)
	appicon.Draw(dst, f*0.24, f*0.11, f*0.52)
	title(dst, f*0.74, f*0.075, s)
	return dst
}

// poster is the 9:16 Store logo: the icon, the app's name and what it does.
func poster(w, h int) *image.RGBA {
	dst := canvas(w, h)
	fw, fh := float32(w), float32(h)
	appicon.Draw(dst, fw*0.17, fh*0.12, fw*0.66)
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
