package printer

import (
	"fmt"

	"github.com/boombuler/barcode/code128"
)

// barcodeBoxes draws a Code 128 barcode for serial as ZPL graphic boxes
// (^GB), scaled so the bars span exactly x..x+width dots, with each bar
// barH dots tall starting at y. It returns false if the serial cannot be
// encoded, in which case the caller should fall back to ^BCN.
func barcodeBoxes(x, y, width, barH int, serial string) (string, bool) {
	bc, err := code128.Encode(serial)
	if err != nil {
		return "", false
	}
	b := bc.Bounds()
	mods := b.Dx()
	if mods <= 0 || width <= 0 || barH <= 0 {
		return "", false
	}

	isDark := func(px int) bool {
		r, _, _, _ := bc.At(px, b.Min.Y).RGBA()
		return r < 0x8000
	}

	var out string
	start := -1
	for i := 0; i <= mods; i++ {
		dark := i < mods && isDark(b.Min.X+i)
		if dark && start < 0 {
			start = i
		}
		if !dark && start >= 0 {
			// Map module columns onto the full width so the first and last
			// bars land exactly on the left and right margins.
			x0 := x + start*width/mods
			x1 := x + i*width/mods
			w := x1 - x0
			if w < 1 {
				w = 1
			}
			t := w
			if barH > t {
				t = barH
			}
			out += fmt.Sprintf("^FO%d,%d^GB%d,%d,%d^FS\n", x0, y, w, barH, t)
			start = -1
		}
	}
	if out == "" {
		return "", false
	}
	return out, true
}
