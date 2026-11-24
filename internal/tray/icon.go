package tray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// iconSize is the rendered edge length. Panels draw tray icons at 16–24
// logical pixels, so 64 leaves room for HiDPI scaling without blurring.
const iconSize = 64

// The glyph is a mouse outline in the light tone panel icons use on GNOME's
// dark top bar; a dot in its corner carries the state. Coordinates are in
// pixels on the iconSize canvas.
var (
	glyphColor = color.NRGBA{0xF2, 0xF2, 0xF2, 0xFF}

	dotColors = map[Icon]color.NRGBA{
		IconConnected: {0x2E, 0xC2, 0x7E, 0xFF}, // green
		IconWaiting:   {0xF5, 0xC2, 0x11, 0xFF}, // amber
		IconError:     {0xE0, 0x1B, 0x24, 0xFF}, // red
	}
)

const (
	bodyX, bodyY         = 27.0, 31.0 // body center
	bodyHalfW, bodyHalfH = 14.5, 22.0
	bodyStroke           = 5.0

	wheelX, wheelTop, wheelBottom = 27.0, 18.0, 25.0
	wheelRadius                   = 2.5

	dotX, dotY  = 48.5, 48.5
	dotRadius   = 11.5
	dotGap      = 3.0 // clear ring that separates the dot from the outline
	stoppedFade = 0.6 // glyph opacity while the client is not running
)

// iconPNGs holds the encoded icon for every state, rendered once at startup.
var iconPNGs = func() map[Icon][]byte {
	m := make(map[Icon][]byte)
	for _, icon := range []Icon{IconStopped, IconWaiting, IconConnected, IconError} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, renderIcon(icon)); err != nil {
			panic(err) // encoding an in-memory NRGBA image cannot fail
		}
		m[icon] = buf.Bytes()
	}
	return m
}()

// iconPNG returns the PNG-encoded tray icon for icon.
func iconPNG(icon Icon) []byte { return iconPNGs[icon] }

// renderIcon draws the glyph with signed distance fields, which gives
// anti-aliased edges without an image asset or a vector library.
func renderIcon(icon Icon) *image.NRGBA {
	img := image.NewNRGBA(image.Rect(0, 0, iconSize, iconSize))
	dot, hasDot := dotColors[icon]
	fade := 1.0
	if icon == IconStopped {
		fade = stoppedFade
	}

	for y := 0; y < iconSize; y++ {
		for x := 0; x < iconSize; x++ {
			px, py := float64(x)+0.5, float64(y)+0.5

			body := coverage(math.Abs(roundBoxDist(px-bodyX, py-bodyY, bodyHalfW, bodyHalfH, bodyHalfW)) - bodyStroke/2)
			wheel := coverage(segmentDist(px, py, wheelX, wheelTop, wheelX, wheelBottom) - wheelRadius)
			glyphA := math.Max(body, wheel) * fade

			dotA := 0.0
			if hasDot {
				d := math.Hypot(px-dotX, py-dotY)
				glyphA *= 1 - coverage(d-dotRadius-dotGap)
				dotA = coverage(d - dotRadius)
			}

			img.SetNRGBA(x, y, over(dot, dotA, glyphColor, glyphA))
		}
	}
	return img
}

// coverage converts a signed distance in pixels (negative inside) to the
// fraction of a pixel the shape covers.
func coverage(d float64) float64 {
	return math.Max(0, math.Min(1, 0.5-d))
}

// roundBoxDist is the signed distance from (x, y) to a rectangle centered on
// the origin with half extents (hw, hh) and corner radius r.
func roundBoxDist(x, y, hw, hh, r float64) float64 {
	qx := math.Abs(x) - hw + r
	qy := math.Abs(y) - hh + r
	return math.Hypot(math.Max(qx, 0), math.Max(qy, 0)) + math.Min(math.Max(qx, qy), 0) - r
}

// segmentDist is the distance from (px, py) to the segment (ax, ay)–(bx, by).
func segmentDist(px, py, ax, ay, bx, by float64) float64 {
	dx, dy := bx-ax, by-ay
	t := ((px-ax)*dx + (py-ay)*dy) / (dx*dx + dy*dy)
	t = math.Max(0, math.Min(1, t))
	return math.Hypot(px-ax-t*dx, py-ay-t*dy)
}

// over composites top (with coverage topA) over bottom (with coverage
// bottomA) and returns a non-premultiplied color.
func over(top color.NRGBA, topA float64, bottom color.NRGBA, bottomA float64) color.NRGBA {
	a := topA + bottomA*(1-topA)
	if a == 0 {
		return color.NRGBA{}
	}
	mix := func(t, b uint8) uint8 {
		return uint8(math.Round((float64(t)*topA + float64(b)*bottomA*(1-topA)) / a))
	}
	return color.NRGBA{
		R: mix(top.R, bottom.R),
		G: mix(top.G, bottom.G),
		B: mix(top.B, bottom.B),
		A: uint8(math.Round(a * 255)),
	}
}
