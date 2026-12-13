package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/color"
	"image/png"
	"math"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed clock.png
var clockPNG []byte

var typeface = sync.OnceValues(func() (*opentype.Font, error) { return opentype.Parse(gobold.TTF) })
var mark = sync.OnceValues(func() (image.Image, error) { return png.Decode(bytes.NewReader(clockPNG)) })

// Respect both maximum dimensions supplied by Windows, including tiny
// taskbars and high DPI screens. A full Peek preview uses the client area.
func previewSize(w, h int, peek bool) (int, int) {
	if w <= 0 || h <= 0 {
		return 0, 0
	}
	if peek {
		w = min(w, 2560)
		h = min(h, 1600)
		return w, h
	}
	w = min(w, 2*h, 1024)
	return w, max(1, w/2)
}

func renderPreview(f taskbarFrame, w, h int, peek bool) *image.RGBA {
	w, h = previewSize(w, h, peek)
	if w == 0 || h == 0 {
		return nil
	}
	logo, err := mark()
	if err != nil {
		return nil
	}
	face, err := typeface()
	if err != nil {
		return nil
	}
	paper := image.NewRGBA(image.Rect(0, 0, w, h))
	ink := func(r, g, b uint8) *image.Uniform { return image.NewUniform(color.RGBA{r, g, b, 255}) }
	white := ink(246, 255, 254)
	mint := ink(130, 235, 197)
	status := ink(188, 215, 217)
	switch f.phase {
	case timing:
		status = mint
	case stopped:
		status = ink(255, 188, 163)
	}
	draw.Draw(paper, paper.Bounds(), ink(18, 53, 64), image.Point{}, draw.Src)
	width := w
	if peek {
		width = min(720, w*3/4, h*3/2)
	}
	scale := float64(width) / 480
	x0, y0 := (w-width)/2, (h-width/2)/2
	s := func(n float64) int { return int(math.Round(n * scale)) }
	box := func(x, y, right, bottom float64) image.Rectangle {
		return image.Rect(x0+s(x), y0+s(y), x0+s(right), y0+s(bottom))
	}
	if width < 100 {
		side := min(w, h)
		r := image.Rect((w-side)/2, (h-side)/2, (w-side)/2+side, (h-side)/2+side)
		draw.BiLinear.Scale(paper, r, logo, logo.Bounds(), draw.Over, nil)
		return paper
	}
	draw.BiLinear.Scale(paper, box(29, 22, 83, 76), logo, logo.Bounds(), draw.Over, nil)
	draw.Draw(paper, box(29, 96, 451, 99), ink(44, 79, 89), image.Point{}, draw.Src)

	// Return the actual bounding box so the text can be aligned by its ink.
	write := func(t string, size, x, y float64, align int, col *image.Uniform) image.Rectangle {
		ff, e := opentype.NewFace(face, &opentype.FaceOptions{Size: size * scale, DPI: 72})
		if e != nil {
			return image.Rectangle{}
		}
		defer ff.Close()
		b, _ := font.BoundString(ff, t)
		dot := fixed.P(x0+s(x), y0+s(y))
		switch align {
		case 1:
			dot.X -= (b.Min.X + b.Max.X) / 2
		case 2:
			dot.X -= b.Max.X
		default:
			dot.X -= b.Min.X
		}
		dot.Y -= (b.Min.Y + b.Max.Y) / 2
		d := font.Drawer{Dst: paper, Src: col, Face: ff, Dot: dot}
		d.DrawString(t)
		return image.Rect((dot.X + b.Min.X).Round(), (dot.Y + b.Min.Y).Round(), (dot.X + b.Max.X).Round(), (dot.Y + b.Max.Y).Round())
	}
	write("Lapdesk", 35, 98, 50, 0, white)
	label := write(f.phase, 29, 450, 50, 2, status)
	// Antialias the status dot at fractional display scales.
	cx, cy := label.Min.X-s(20), y0+s(50)
	radius := 7.5 * scale
	r := int(math.Ceil(radius))
	for y := -r; y <= r; y++ {
		for x := -r; x <= r; x++ {
			a := min(1.0, max(0.0, radius+0.5-math.Hypot(float64(x), float64(y))))
			if a > 0 {
				rr := image.Rect(cx+x, cy+y, cx+x+1, cy+y+1)
				draw.DrawMask(paper, rr, status, image.Point{}, image.NewUniform(color.Alpha{uint8(255 * a)}), image.Point{}, draw.Over)
			}
		}
	}
	size := 100.0
	if len(f.clock) > 8 {
		size *= 8 / float64(len(f.clock))
	}
	write(f.clock, size, 240, 166, 1, white)
	return paper
}

// A top-down 32-bit BI_RGB DIB uses BGRA byte order. Previews are opaque.
func writeBGRA(dst []byte, src *image.RGBA) {
	for i := 0; i < len(src.Pix); i += 4 {
		dst[i], dst[i+1], dst[i+2], dst[i+3] = src.Pix[i+2], src.Pix[i+1], src.Pix[i], 255
	}
}
