package printer

import "fmt"

// At 203 dpi (8 dpmm), dots = mm * 8.
const dpmm = 8

// Label margins in dots.
//   - leftMarginDots: 2mm on the start (left) edge.
//   - edgeMarginDots: 1mm on the right, top and bottom edges.
const (
	leftMarginDots = 2 * dpmm
	edgeMarginDots = 1 * dpmm
	// barcodeRightMarginDots is the right-side margin the barcode may use.
	// It is 0 so the barcode can extend to the right edge of the label.
	barcodeRightMarginDots = 0
)

// rowGapDots is the gap between a text row and the barcode.
const rowGapDots = 4

// shiftDownDots moves the top and bottom text rows and the barcode 1mm down
// from their default positions.
const shiftDownDots = 1 * dpmm

// maxFontDots caps the text height so text in the half-width boxes does not
// overlap on taller labels (50x50mm). 33 dots is the size that fits the
// 50x25mm watch label.
const maxFontDots = 33

// stickerRows returns the vertical layout (dots, from the label's top edge)
// for a label h dots tall. The text rows scale with the height, and the
// barcode takes all the space between them, so the content fills the label
// inside the top and bottom 1mm margins.
//   - font: text height for the model/price row and the serial row.
//   - topY: top text row.
//   - barY: top of the barcode.
//   - barH: barcode height.
//   - bottomY: serial text row, ending 1mm above the bottom edge.
func stickerRows(h int) (font, topY, barY, barH, bottomY int) {
	font = min(h/6, maxFontDots)
	topY = edgeMarginDots + shiftDownDots
	barY = topY + font + rowGapDots
	bottomY = h - edgeMarginDots - font + shiftDownDots
	barH = bottomY - rowGapDots - barY
	return
}

// barcodeModules returns the number of modules in a Code 128 barcode for the
// serial: 11 per character, plus the start (11), check (11) and stop (13)
// symbols.
func barcodeModules(serial string) int {
	return 11*len(serial) + 35
}

// barModuleWidth returns the largest integer module width (dots, 1-6) whose
// barcode still fits between the left and right margins of a w-dot label, so
// the barcode spans as much of the label width as the margins allow.
func barModuleWidth(w int, serial string) int {
	avail := w - leftMarginDots - barcodeRightMarginDots
	b := avail / barcodeModules(serial)
	if b < 1 {
		b = 1
	}
	if b > 6 {
		b = 6
	}
	return b
}

// storeName is printed at the bottom-right corner of every label.
const storeName = "Yuva Times"

// labelFields returns the ZPL field commands for one label. The label is
// w dots wide and h dots tall. Layout:
//   - top-left: brand, top-right: model
//   - barcode and serial at the left margin
//   - bottom-left: price, bottom-right: store name
func labelFields(w, h int, brand, model, price, serial string) string {
	font, topY, barY, barH, bottomY := stickerRows(h)
	avail := w - leftMarginDots - edgeMarginDots
	half := avail / 2
	// Draw the barcode as graphic boxes spanning the full width between the
	// left and right margins. Fall back to the standard ^BCN barcode only if
	// the serial cannot be encoded.
	var bars string
	if boxes, ok := barcodeBoxes(leftMarginDots, barY, avail, barH, serial); ok {
		bars = boxes
	} else {
		bw := barModuleWidth(w, serial)
		bars = fmt.Sprintf("^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS\n",
			leftMarginDots, barY, bw, barH, barH, serial)
	}

	return fmt.Sprintf(
		"^FO%d,%d^A0N,%d,%d^FB%d,1,0,L^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS\n"+
			"%s"+
			"^FO%d,%d^A0N,%d,%d^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,L^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS\n",
		leftMarginDots, topY, font, font, half, brand,
		leftMarginDots+half, topY, font, font, half, model,
		bars,
		leftMarginDots, bottomY-font-rowGapDots, font, font, serial,
		leftMarginDots, bottomY, font, font, half, "Rs. "+price,
		leftMarginDots+half, bottomY, font, font, half, storeName,
	)
}

// GenerateWatchTagZPL builds a ZPL label for a single watch/clock sticker.
// widthMM and heightMM define the physical label size in millimetres. Each
// call produces exactly one label, so each printed page holds one barcode.
func GenerateWatchTagZPL(brand, model, price, serial string, widthMM, heightMM int) string {
	w := widthMM * dpmm
	h := heightMM * dpmm
	return fmt.Sprintf("^XA\n^PW%d\n^LL%d\n%s^XZ",
		w, h, labelFields(w, h, brand, model, price, serial))
}
