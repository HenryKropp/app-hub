//go:build ignore

// gerar writes the Ziv app icons (ADR 054) into frontend/public/icons: the
// official Ziv icon (BRAND.md: Logo Petrol square, Logo Sand "i" stem, coral
// dot with three rays), drawn with 4x4 supersampling.
//
//	ziv-192.png, ziv-512.png  the icon as the browser shows it (rounded square)
//	ziv-maskable-512.png      full-bleed square, the i shrunk into the safe zone
//	                          (Android cuts it into its own shape)
//	apple-touch-icon.png      180px full-bleed square (iOS rounds it itself)
//
// Run from the repo root: go run scripts/pwa-icons/gerar.go
package main

import (
	"image"
	"image/color"
	"image/png"
	"math"
	"os"
	"path/filepath"
)

var (
	petrol = color.RGBA{0x0e, 0x3b, 0x43, 0xff}
	sand   = color.RGBA{0xf4, 0xef, 0xe6, 0xff}
	coral  = color.RGBA{0xff, 0x6b, 0x4a, 0xff}
)

const out = "frontend/public/icons"

func main() {
	if err := os.MkdirAll(out, 0o755); err != nil {
		panic(err)
	}
	write("ziv-192.png", draw(192, 12, 1, 0))
	write("ziv-512.png", draw(512, 12, 1, 0))
	// Safe zone of a maskable icon is the centre circle of radius 40%: the
	// glyph (y 3.5..38.5 of 48) is shrunk and moved down to sit in its middle.
	write("ziv-maskable-512.png", draw(512, 0, 0.72, 3))
	write("apple-touch-icon.png", draw(180, 0, 0.86, 2))
}

func write(name string, img image.Image) {
	f, err := os.Create(filepath.Join(out, name))
	if err != nil {
		panic(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		panic(err)
	}
}

// draw paints the icon at n pixels. rx is the square's corner radius in
// 48-unit space (0 = full bleed), scale shrinks the glyph around the centre
// and dy moves it down (both in 48-unit space).
func draw(n int, rx, scale, dy float64) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, n, n))
	const ss = 4
	for py := 0; py < n; py++ {
		for px := 0; px < n; px++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					x := (float64(px) + (float64(sx)+0.5)/ss) * 48 / float64(n)
					y := (float64(py) + (float64(sy)+0.5)/ss) * 48 / float64(n)
					c, ok := sample(x, y, rx, scale, dy)
					if ok {
						r += float64(c.R)
						g += float64(c.G)
						b += float64(c.B)
						a += 255
					}
				}
			}
			k := float64(ss * ss)
			if a == 0 {
				continue
			}
			// Premultiplied: colour sums already weight by coverage.
			img.SetRGBA(px, py, color.RGBA{uint8(r / k), uint8(g / k), uint8(b / k), uint8(a / k)})
		}
	}
	return img
}

// sample returns the colour at (x, y) in 48-unit space, or false outside the square.
func sample(x, y, rx, scale, dy float64) (color.RGBA, bool) {
	if !inRoundRect(x, y, rx) {
		return color.RGBA{}, false
	}
	// Map into glyph space (the official 48-unit geometry).
	gx := 24 + (x-24)/scale
	gy := 24 + (y-24-dy)/scale
	switch {
	case dist(gx, gy, 24, 13.5) <= 4:
		return coral, true
	case segDist(gx, gy, 24, 22, 24, 36) <= 2.5:
		return sand, true
	case segDist(gx, gy, 24, 6, 24, 3.5) <= 0.7,
		segDist(gx, gy, 18.7, 8.2, 16.93, 6.43) <= 0.7,
		segDist(gx, gy, 29.3, 8.2, 31.07, 6.43) <= 0.7:
		return coral, true
	}
	return petrol, true
}

func inRoundRect(x, y, rx float64) bool {
	if rx == 0 {
		return true
	}
	cx := math.Min(math.Max(x, rx), 48-rx)
	cy := math.Min(math.Max(y, rx), 48-rx)
	return dist(x, y, cx, cy) <= rx
}

func dist(x1, y1, x2, y2 float64) float64 { return math.Hypot(x1-x2, y1-y2) }

func segDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return dist(px, py, ax+t*dx, ay+t*dy)
}
