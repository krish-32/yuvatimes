package printer

import "fmt"

// At 203 dpi (8 dpmm), dots = mm * 8.
//
// stickerMarginDots is the 1mm (8 dot) margin kept on every side of a sticker.
const stickerMarginDots = 8

// barcodeGapDots is the gap between a text row and the barcode.
const barcodeGapDots = 6

// stickerRows returns the vertical layout (in dots, relative to the sticker's
// top edge) for a sticker of content height h.
//   - font: text height for the model/price and serial rows.
//   - topY: top text row.
//   - barY: top of the barcode, below the top text row.
//   - barH: barcode height, zoomed to fill the space between the two text rows.
//   - bottomY: serial text row, ending 1mm above the bottom edge.
func stickerRows(h int) (font, topY, barY, barH, bottomY int) {
	font = 30
	if h >= 300 {
		font = 50
	}
	topY = stickerMarginDots
	bottomY = h - stickerMarginDots - font
	barY = topY + font + barcodeGapDots
	barH = bottomY - barcodeGapDots - barY
	return
}

// pageHeightDots returns the physical label height (dots) for a page of the
// given sticker height. 48x24mm stickers sit on a 25mm page and 48x48mm
// stickers on a 50mm page; other heights use mm * 8.
func pageHeightDots(heightMM int) int {
	switch heightMM {
	case 24:
		return 25 * 8
	case 48:
		return 50 * 8
	}
	return heightMM * 8
}

// stickerFields returns the ZPL field commands for one sticker whose top-left
// corner is at (x, dy) on the page. w and h are the sticker width and content
// height in dots.
func stickerFields(x, dy, w, h int, model, price, serial string) string {
	m := stickerMarginDots
	font, topY, barY, barH, bottomY := stickerRows(h)
	return fmt.Sprintf(
		"^FO%d,%d^A0N,%d,%d^FB%d,1,0,L^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS\n"+
			"^FO%d,%d^BY3,3,%d^BCN,%d,N,N,N^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FD%s^FS\n",
		x+m, dy+topY, font, font, w/2-m, model,
		x, dy+topY, font, font, w-m, "Rs. "+price,
		x+m, dy+barY, barH, barH, serial,
		x+m, dy+bottomY, font, font, serial,
	)
}

// GenerateWatchTagZPL builds a ZPL label for a single watch/clock sticker.
// widthMM and heightMM define the physical label size in millimetres.
func GenerateWatchTagZPL(brand, model, price, serial string, widthMM, heightMM int) string {
	w := widthMM * 8
	h := heightMM * 8
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s^XZ",
		w, h, stickerFields(0, 0, w, h, model, price, serial))
}

// GenerateWatchTagZPLPair builds a page with two stickers side by side. The
// page is two sticker widths wide and pageHeightDots(heightMM) tall, and each
// sticker is vertically centred on it.
func GenerateWatchTagZPLPair(brand, model, price, serial1, serial2 string, widthMM, heightMM int) string {
	w := widthMM * 8
	h := heightMM * 8
	page := pageHeightDots(heightMM)
	dy := (page - h) / 2
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s%s^XZ",
		2*w, page,
		stickerFields(0, dy, w, h, model, price, serial1),
		stickerFields(w, dy, w, h, model, price, serial2),
	)
}

// GenerateWatchTagZPLSingleWide builds a page two sticker widths wide with a
// single sticker on the left, used for an odd remaining serial. The page size
// matches GenerateWatchTagZPLPair so every page is the same size.
func GenerateWatchTagZPLSingleWide(brand, model, price, serial string, widthMM, heightMM int) string {
	w := widthMM * 8
	h := heightMM * 8
	page := pageHeightDots(heightMM)
	dy := (page - h) / 2
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s^XZ",
		2*w, page,
		stickerFields(0, dy, w, h, model, price, serial),
	)
}
