package printer

import (
	"fmt"

	"github.com/boombuler/barcode/code128"
)

// barcodeBoxes draws a Code 128 barcode for serial as ZPL graphic boxes
// (^GB). Each run of dark modules becomes one bar, and the modules are scaled
// so the whole symbol spans exactly x..x+width dots. Bars are barH dots tall
// starting at y. It returns false if the serial cannot be encoded, in which
// case the caller should fall back to ^BCN.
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

	dark := make([]bool, mods)
	for i := 0; i < mods; i++ {
		r, _, _, _ := bc.At(b.Min.X+i, b.Min.Y).RGBA()
		dark[i] = r < 0x8000
	}

	// Map module index m (0..mods) to a dot offset across the full width, so
	// the first bar starts at x and the last bar ends at x+width.
	dot := func(m int) int { return x + m*width/mods }

	out := ""
	for i := 0; i < mods; {
		if !dark[i] {
			i++
			continue
		}
		j := i
		for j < mods && dark[j] {
			j++
		}
		x0 := dot(i)
		w := dot(j) - x0
		if w < 1 {
			w = 1
		}
		// ^GB{width},{height},{border}: a border equal to the width fills the
		// box solid, so each bar is a solid rectangle of its own width.
		out += fmt.Sprintf("^FO%d,%d^GB%d,%d,%d^FS\n", x0, y, w, barH, w)
		i = j
	}
	if out == "" {
		return "", false
	}
	return out, true
}

// barcodeBoxesClean renders a barcode with no sub-dot bars. It is intended
// only for the 50x50mm layout; the existing barcodeBoxes renderer remains
// unchanged for 50x25mm labels.
func barcodeBoxesClean(x, y, width, barH int, serial string) (string, bool) {
	bc, err := code128.Encode(serial)
	if err != nil {
		return "", false
	}
	b := bc.Bounds()
	mods := b.Dx()
	if mods <= 0 || width <= 0 || barH <= 0 {
		return "", false
	}

	dark := make([]bool, mods)
	for i := 0; i < mods; i++ {
		r, _, _, _ := bc.At(b.Min.X+i, b.Min.Y).RGBA()
		dark[i] = r < 0x8000
	}

	dot := func(m int) int { return x + m*width/mods }
	out := ""
	for i := 0; i < mods; {
		if !dark[i] {
			i++
			continue
		}
		j := i
		for j < mods && dark[j] {
			j++
		}
		x0 := dot(i)
		w := dot(j) - x0
		if w < 2 {
			w = 2
		}
		if x0+w > x+width {
			w = x + width - x0
		}
		if w > 0 {
			out += fmt.Sprintf("^FO%d,%d^GB%d,%d,%d^FS\n", x0, y, w, barH, w)
		}
		i = j
	}
	if out == "" {
		return "", false
	}
	return out, true
}

// barcodeBoxesHighQuality draws the 50x50mm barcode at the full available
// content width. Module boundaries are mapped proportionally to dots, and
// printer quiet zones are kept around the symbol for reliable scanning.
func barcodeBoxesHighQuality(x, y, width, barH int, serial string) (string, bool) {
	bc, err := code128.Encode(serial)
	if err != nil {
		return "", false
	}
	bounds := bc.Bounds()
	mods := bounds.Dx()
	if mods <= 0 || width <= 0 || barH <= 0 {
		return "", false
	}

	const quietDots = 12
	barcodeWidth := width - 2*quietDots
	if barcodeWidth < mods {
		return "", false
	}

	dark := make([]bool, mods)
	for i := 0; i < mods; i++ {
		r, _, _, _ := bc.At(bounds.Min.X+i, bounds.Min.Y).RGBA()
		dark[i] = r < 0x8000
	}

	// Map each module exactly across the full barcode width. This preserves
	// the total symbol width instead of reducing it to 2-dot or 3-dot native modules.
	dot := func(m int) int { return x + quietDots + m*barcodeWidth/mods }
	out := ""
	for i := 0; i < mods; {
		if !dark[i] {
			i++
			continue
		}
		j := i
		for j < mods && dark[j] {
			j++
		}
		x0 := dot(i)
		w := dot(j) - x0
		if w < 1 {
			w = 1
		}
		out += fmt.Sprintf("^FO%d,%d^GB%d,%d,%d^FS\n", x0, y, w, barH, w)
		i = j
	}
	if out == "" {
		return "", false
	}
	return out, true
}
