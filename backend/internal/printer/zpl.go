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

// shiftDownDots moves the bottom text row 1mm down for 50x25mm labels.
const shiftDownDots = 1 * dpmm

// maxFontDots caps the text height so text in the half-width boxes does not
// overlap on taller labels (50x50mm). 33 dots is the size that fits the
// 50x25mm watch label.
const maxFontDots = 33

// squareLabelMarginDots adds 2mm to every existing side margin for 50x50mm
// labels.  The 50x25mm label continues to use leftMarginDots and edgeMarginDots.
const squareLabelMarginDots = 3 * dpmm

// squareLeftMarginDots gives the 50x50mm label an extra 1mm left margin
// beyond the existing 2mm margin increase.  squareRightMarginDots retains
// the 50x50mm right-side margin from the previous layout.
const (
	squareLeftMarginDots  = 5 * dpmm
	squareRightMarginDots = 3 * dpmm
)

// stickerRows returns the vertical layout (dots, from the label's top edge).
// 50x50mm labels use a separate layout so the established 50x25mm layout is
// left completely unchanged.
func stickerRows(w, h int) (font, topY, barY, barH, bottomY int) {
	if w == 400 && h == 400 {
		font = 40
		topY = squareLabelMarginDots
		barY = topY + font + rowGapDots + dpmm
		bottomY = h - squareLabelMarginDots - font
		// Match the proven 50x25mm barcode height (110 dots at 203 dpi).
		barH = 110
		if barH < 1 {
			barH = 1
		}
		return
	}

	if w == 384 && h == 192 {
		// 48x24mm: 1mm top margin, and a shorter barcode leaves room for the
		// serial row between the barcode and the bottom text.
		font = 32
		topY = edgeMarginDots
		barY = topY + font + rowGapDots
		barH = 84
		bottomY = h - edgeMarginDots - font + shiftDownDots
		return
	}

	font = min(h/6, maxFontDots)
	topY = 0
	barY = topY + font + rowGapDots
	bottomY = h - edgeMarginDots - font + shiftDownDots
	barH = 110
	if barH < 1 {
		barH = 1
	}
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

// clockPriceHeightDots and clockPriceWidthDots size the single-row price on
// the 48x48mm label. clockSerialDots is the height of the serial text printed
// directly under the barcode.
const (
	clockPriceHeightDots   = 150
	clockPriceWidthDots    = 74
	clockSerialDots        = 24
	clockSerialSpacingDots = 1 * dpmm
)

// serialRowFields prints serial as one field per character, each advancing by
// the character size plus 1mm (ZPL has no letter-spacing command). The run is
// centered within avail dots starting at x, on the row at y.
func serialRowFields(x, y, avail int, serial string) string {
	runes := []rune(serial)
	advance := clockSerialDots + clockSerialSpacingDots
	total := len(runes)*advance - clockSerialSpacingDots
	startX := x + (avail-total)/2
	var out string
	for i, ch := range runes {
		out += fmt.Sprintf("^FO%d,%d^A0N,%d,%d^FD%c^FS\n", startX+i*advance, y, clockSerialDots, clockSerialDots, ch)
	}
	return out
}

// labelFields returns the ZPL field commands for one label. The label is
// w dots wide and h dots tall. Layout:
//   - top-left: brand, top-right: model
//   - barcode and serial at the left margin
//   - bottom-left: price, bottom-right: store name
func labelFields(w, h int, brand, model, price, serial string) string {
	font, topY, barY, barH, bottomY := stickerRows(w, h)

	leftMargin := leftMarginDots
	rightMargin := edgeMarginDots
	if w == 400 && h == 400 {
		leftMargin = squareLeftMarginDots
		rightMargin = squareRightMarginDots
	}

	avail := w - leftMargin - rightMargin
	half := avail / 2
	var bars string
	if w == 400 && h == 400 {
		// Copy the proven 50x25mm barcode geometry exactly: 376-dot width,
		// 110-dot height, and 16-dot left origin. Only the 50x50mm label uses
		// this alternate barcode call; 50x25mm remains on its original path.
		const referenceBarcodeWidthDots = 376
		const referenceBarcodeHeightDots = 110
		if boxes, ok := barcodeBoxes(leftMarginDots, barY, referenceBarcodeWidthDots, referenceBarcodeHeightDots, serial); ok {
			bars = boxes
		} else {
			bars = fmt.Sprintf("^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS\n",
				leftMarginDots, barY, barModuleWidth(400, serial), referenceBarcodeHeightDots, referenceBarcodeHeightDots, serial)
		}
	} else if boxes, ok := barcodeBoxes(leftMargin, barY, avail, barH, serial); ok {
		bars = boxes
	} else {
		bw := barModuleWidth(w, serial)
		bars = fmt.Sprintf("^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS\n",
			leftMargin, barY, bw, barH, barH, serial)
	}

	storeFont := font
	amountFont := font
	amountFontW := font
	amountWidth := half
	amountY := bottomY
	storeY := bottomY
	storeWidth := half
	storeAlignment := "R"
	storeX := leftMargin + half
	amountAlignment := "L"
	if w == 400 && h == 400 {
		amountAlignment = "C"
		storeFont = font
		amountFont = 72
		amountFontW = 72
		amountWidth = avail
		amountY = 220
		storeY = 326
		storeWidth = avail
		storeAlignment = "C"
		storeX = leftMargin
	}
	if w == 384 && h == 192 {
		// 48x24mm: the serial sits in its own row between the barcode and the
		// bottom text.
		bars += serialRowFields(leftMargin, barY+barH+rowGapDots, avail, serial)
	}
	if w == 384 && h == 384 {
		// 48x48mm (Clock): the barcode is followed by its serial as readable
		// text, then the price as one full-width row in a large font. The store
		// name keeps its font and alignment but sits 2mm higher.
		serialY := barY + barH + rowGapDots
		bars += serialRowFields(leftMargin, serialY, avail, serial)
		amountFont = clockPriceHeightDots
		amountFontW = clockPriceWidthDots
		amountWidth = avail
		amountY = serialY + clockSerialDots + rowGapDots
		amountAlignment = "C"
		storeWidth = avail
		storeX = leftMargin
		storeY = bottomY - 2*dpmm
	}

	return fmt.Sprintf(
		"^FO%d,%d^A0N,%d,%d^FB%d,1,0,L^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS\n"+
			"%s"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,%s^FD%s^FS\n"+
			"^FO%d,%d^A0N,%d,%d^FB%d,1,0,%s^FD%s^FS\n",
		leftMargin, topY, font, font, half, brand,
		leftMargin+half, topY, font, font, half, model,
		bars,
		leftMargin, amountY, amountFont, amountFontW, amountWidth, amountAlignment, "Rs. "+price,
		storeX, storeY, storeFont, storeFont, storeWidth, storeAlignment, storeName,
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
