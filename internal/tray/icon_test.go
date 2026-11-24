package tray

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

var allIcons = []Icon{IconStopped, IconWaiting, IconConnected, IconError}

func decodeIcon(t *testing.T, icon Icon) image.Image {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(iconPNG(icon)))
	if err != nil {
		t.Fatalf("icon %v is not a valid PNG: %v", icon, err)
	}
	if b := img.Bounds(); b.Dx() != iconSize || b.Dy() != iconSize {
		t.Fatalf("icon %v is %dx%d, want %dx%d", icon, b.Dx(), b.Dy(), iconSize, iconSize)
	}
	return img
}

func nrgbaAt(img image.Image, x, y float64) color.NRGBA {
	// Shape coordinates refer to pixel centers, so truncation picks the pixel
	// whose center lies at (x+0.5, y+0.5).
	return color.NRGBAModel.Convert(img.At(int(x), int(y))).(color.NRGBA)
}

func TestIconsAreDistinctPNGs(t *testing.T) {
	seen := map[string]Icon{}
	for _, icon := range allIcons {
		decodeIcon(t, icon)
		key := string(iconPNG(icon))
		if prev, dup := seen[key]; dup {
			t.Fatalf("icons %v and %v render identically", prev, icon)
		}
		seen[key] = icon
	}
}

func TestIconDotCarriesState(t *testing.T) {
	for icon, want := range dotColors {
		if got := nrgbaAt(decodeIcon(t, icon), dotX, dotY); got != want {
			t.Errorf("icon %v dot center = %v, want %v", icon, got, want)
		}
	}
	if got := nrgbaAt(decodeIcon(t, IconStopped), dotX, dotY); got.A != 0 {
		t.Errorf("stopped icon has a dot: %v", got)
	}
}

func TestIconOutlineIsDrawnAndFadedWhenStopped(t *testing.T) {
	// The body's left edge runs through this pixel's center.
	x, y := bodyX-bodyHalfW, bodyY

	if got := nrgbaAt(decodeIcon(t, IconConnected), x, y); got != glyphColor {
		t.Errorf("connected outline pixel = %v, want %v", got, glyphColor)
	}
	stopped := nrgbaAt(decodeIcon(t, IconStopped), x, y)
	if stopped.A == 0 || stopped.A >= glyphColor.A {
		t.Errorf("stopped outline alpha = %d, want faded but visible", stopped.A)
	}
	if got := nrgbaAt(decodeIcon(t, IconConnected), bodyX, bodyY+8); got.A != 0 {
		t.Errorf("body interior is not transparent: %v", got)
	}
}
