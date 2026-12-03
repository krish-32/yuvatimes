package printer

import "fmt"

// At 203 dpi (8 dpmm), dots = mm * 8.
const dpmm = 8

// stickerMarginDots is the 1mm (8 dot) margin kept on every side of a sticker.
const stickerMarginDots = 8

// rowGapDots is the gap between a text row and the barcode.
const rowGapDots = 4

// stickerRows returns the vertical layout (dots, from the sticker's top edge)
// for a sticker h dots tall. The text rows scale with the height, and the
// barcode takes all the space between the two text rows, so the content fills
// the sticker inside the 1mm margins.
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
// still fits from the sticker's left margin to its right margin, so the barcode
// spans the sticker width. Code 128 uses 11 modules per character, plus the
// start (11), check (11) and stop (13) symbols.
func barModuleWidth(w int, serial string) int {
	modules := 11*len(serial) + 35
	b := (w - stickerMarginDots) / modules
	if b < 1 {
		b = 1
	}
	if b > 6 {
		b = 6
	}
	return b
}

// stickerFields returns the ZPL field commands for one sticker whose top-left
// corner is at (x, dy) on the page. w and h are the sticker width and height
// in dots.
func stickerFields(x, dy, w, h int, model, price, serial string) string {
	m := stickerMarginDots
	font, topY, barY, barH, bottomY := stickerRows(h)
	half := (w - 2*m) / 2
	bw := barModuleWidth(w, serial)
	return fmt.Sprintf(
		"^FO%d,%d^A0N,%d,%d^FB%d,1,0,L^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS\n"+
			"^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FD%s^FS\n",
		x+m, dy+topY, font, font, half, model,
		x+m+half, dy+topY, font, font, half, "Rs. "+price,
		x+m, dy+barY, bw, barH, barH, serial,
		x+m, dy+bottomY, font, font, serial,
	)
}

// GenerateWatchTagZPL builds a ZPL label for a single watch/clock sticker.
// widthMM and heightMM define the physical label size in millimetres.
func GenerateWatchTagZPL(brand, model, price, serial string, widthMM, heightMM int) string {
	w := widthMM * dpmm
	h := heightMM * dpmm
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s^XZ",
		w, h, stickerFields(0, 0, w, h, model, price, serial))
}

// GenerateWatchTagZPLPair builds a page with two stickers side by side. The
// page is two sticker widths wide and exactly one sticker height tall, so the
// printed label has no extra blank strip.
func GenerateWatchTagZPLPair(brand, model, price, serial1, serial2 string, widthMM, heightMM int) string {
	w := widthMM * dpmm
	h := heightMM * dpmm
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s%s^XZ",
		2*w, h,
		stickerFields(0, 0, w, h, model, price, serial1),
		stickerFields(w, 0, w, h, model, price, serial2),
	)
}

// GenerateWatchTagZPLSingleWide builds a page two sticker widths wide with a
// single sticker on the left, used for an odd remaining serial. The page size
// matches GenerateWatchTagZPLPair so every page is the same size.
func GenerateWatchTagZPLSingleWide(brand, model, price, serial string, widthMM, heightMM int) string {
	w := widthMM * dpmm
	h := heightMM * dpmm
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s^XZ",
		2*w, h,
		stickerFields(0, 0, w, h, model, price, serial),
	)
}
