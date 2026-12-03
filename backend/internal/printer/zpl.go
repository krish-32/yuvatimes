package printer

import "fmt"

// At 203 dpi (8 dpmm), dots = mm * 8.
const dpmm = 8

// stickerMarginDots is the 1mm (8 dot) margin kept on every side of a label.
const stickerMarginDots = 8

// rowGapDots is the gap between a text row and the barcode.
const rowGapDots = 4

// stickerRows returns the vertical layout (dots, from the label's top edge)
// for a label h dots tall. The text rows scale with the height, and the
// barcode takes all the space between them, so the content fills the label
// inside the 1mm margins.
//   - font: text height for the model/price row and the serial row.
//   - topY: top text row.
//   - barY: top of the barcode.
//   - barH: barcode height.
//   - bottomY: serial text row, ending 1mm above the bottom edge.
func stickerRows(h int) (font, topY, barY, barH, bottomY int) {
	m := stickerMarginDots
	font = h / 6
	topY = m
	barY = topY + font + rowGapDots
	bottomY = h - m - font
	barH = bottomY - rowGapDots - barY
	return
}

// barModuleWidth returns the largest Code 128 module width (dots) whose barcode
// still fits between the left and right 1mm margins, so the barcode spans the
// label width. Code 128 uses 11 modules per character, plus the start (11),
// check (11) and stop (13) symbols.
func barModuleWidth(w int, serial string) int {
	modules := 11*len(serial) + 35
	b := (w - 2*stickerMarginDots) / modules
	if b < 1 {
		b = 1
	}
	if b > 6 {
		b = 6
	}
	return b
}

// labelFields returns the ZPL field commands for one label. The label is
// w dots wide and h dots tall, and its content sits inside the 1mm margins.
func labelFields(w, h int, model, price, serial string) string {
	m := stickerMarginDots
	font, topY, barY, barH, bottomY := stickerRows(h)
	half := (w - 2*m) / 2
	bw := barModuleWidth(w, serial)
	return fmt.Sprintf(
		"^FO%d,%d^A0N,%d,%d^FB%d,1,0,L^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS\n"+
			"^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FD%s^FS\n",
		m, topY, font, font, half, model,
		m+half, topY, font, font, half, "Rs. "+price,
		m, barY, bw, barH, barH, serial,
		m, bottomY, font, font, serial,
	)
}

// GenerateWatchTagZPL builds a ZPL label for a single watch/clock sticker.
// widthMM and heightMM define the physical label size in millimetres. Each
// call produces exactly one label, so each printed page holds one barcode.
func GenerateWatchTagZPL(brand, model, price, serial string, widthMM, heightMM int) string {
	w := widthMM * dpmm
	h := heightMM * dpmm
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s^XZ",
		w, h, labelFields(w, h, model, price, serial))
}
