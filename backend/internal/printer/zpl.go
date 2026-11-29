package printer

import "fmt"

// watchLayout holds the layout values for a single sticker.
//   - marginX: left x position (dots) of model, barcode and serial text.
//   - pricePad: dots kept clear on the right edge for the price text.
type watchLayout struct {
	topFont, bottomFont, barWidth, barcodeHeight, topY, barcodeY, bottomY, marginX, pricePad int
}

// layoutFor returns the layout for a given label height (mm).
// 48x48mm extends the barcode up and down to fill the label height.
// 48x24mm (22mm = 176 dots) fills the label top to bottom with a 1mm (8 dot)
// side margin on both stickers.
// Bar width stays 3 so barcode quality is preserved.
func layoutFor(heightMM int) watchLayout {
	if heightMM > 24 {
		return watchLayout{50, 50, 3, 236, 20, 84, 330, 10, 0}
	}
	// 48x24mm: top text at 2, barcode at 38 (6-dot gap to text), bottom text
	// at 144 (6-dot gap to barcode), ending at 174. Side margin is 8 dots (1mm).
	return watchLayout{30, 30, 3, 100, 2, 38, 144, 8, 8}
}

// labelLengthDots returns the ^LL value in dots for a label height (mm).
// The 48x24mm sticker is measured at 22mm, so it uses 176 dots (22 * 8).
// Other heights use the nominal value of mm * 8.
func labelLengthDots(heightMM int) int {
	if heightMM == 24 {
		return 22 * 8
	}
	return heightMM * 8
}

// GenerateWatchTagZPL builds a ZPL label for a watch/clock barcode sticker.
// widthMM and heightMM define the physical label size in millimetres.
// At 203 dpi (8 dpmm), dots = mm * 8.
func GenerateWatchTagZPL(brand, model, price, serial string, widthMM, heightMM int) string {
	width := widthMM * 8
	height := labelLengthDots(heightMM)
	l := layoutFor(heightMM)

	zpl := fmt.Sprintf(`^XA
^PW%d
^LL%d
^FO%d,%d^A0N,%d,%d^FB250,1,0,L^FD%s^FS
^FO0,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS
^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS
^FO%d,%d^A0N,%d,%d^FD%s^FS
^XZ`,
		width, height,
		l.marginX, l.topY, l.topFont, l.topFont, model,
		l.topY, l.topFont, l.topFont, width-l.pricePad, "Rs. "+price,
		l.marginX, l.barcodeY, l.barWidth, l.barcodeHeight, l.barcodeHeight, serial,
		l.marginX, l.bottomY, l.bottomFont, l.bottomFont, serial,
	)
	return zpl
}

// GenerateWatchTagZPLPair builds a ZPL label with two stickers side by side on
// a single (2x width) x height label. Each sticker keeps the standard layout
// and barcode size/quality for the given height.
func GenerateWatchTagZPLPair(brand, model, price, serial1, serial2 string, widthMM, heightMM int) string {
	stickerWidth := widthMM * 8
	totalWidth := widthMM * 2 * 8
	height := labelLengthDots(heightMM)
	l := layoutFor(heightMM)

	zpl := fmt.Sprintf(`^XA
^PW%d
^LL%d
^FO%d,%d^A0N,%d,%d^FB250,1,0,L^FD%s^FS
^FO0,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS
^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS
^FO%d,%d^A0N,%d,%d^FD%s^FS
^FO%d,%d^A0N,%d,%d^FB250,1,0,L^FD%s^FS
^FO%d,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS
^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS
^FO%d,%d^A0N,%d,%d^FD%s^FS
^XZ`,
		totalWidth, height,
		l.marginX, l.topY, l.topFont, l.topFont, model,
		l.topY, l.topFont, l.topFont, stickerWidth-l.pricePad, "Rs. "+price,
		l.marginX, l.barcodeY, l.barWidth, l.barcodeHeight, l.barcodeHeight, serial1,
		l.marginX, l.bottomY, l.bottomFont, l.bottomFont, serial1,
		stickerWidth+l.marginX, l.topY, l.topFont, l.topFont, model,
		stickerWidth, l.topY, l.topFont, l.topFont, stickerWidth-l.pricePad, "Rs. "+price,
		stickerWidth+l.marginX, l.barcodeY, l.barWidth, l.barcodeHeight, l.barcodeHeight, serial2,
		stickerWidth+l.marginX, l.bottomY, l.bottomFont, l.bottomFont, serial2,
	)
	return zpl
}

// GenerateWatchTagZPLSingleWide builds a single-sticker label for an odd
// remaining serial. For 48x24mm it is a double-width page with the sticker on
// the left. For 48x48mm the page is sized to the sticker plus a 10mm margin so
// no large blank area is left on the next page.
func GenerateWatchTagZPLSingleWide(brand, model, price, serial string, widthMM, heightMM int) string {
	stickerWidth := widthMM * 8
	totalWidth := widthMM * 2 * 8
	if heightMM > 24 {
		totalWidth = stickerWidth + 10*8
	}
	height := labelLengthDots(heightMM)
	l := layoutFor(heightMM)

	zpl := fmt.Sprintf(`^XA
^PW%d
^LL%d
^FO%d,%d^A0N,%d,%d^FB250,1,0,L^FD%s^FS
^FO0,%d^A0N,%d,%d^FB%d,1,0,R^FD%s^FS
^FO%d,%d^BY%d,3,%d^BCN,%d,N,N,N^FD%s^FS
^FO%d,%d^A0N,%d,%d^FD%s^FS
^XZ`,
		totalWidth, height,
		l.marginX, l.topY, l.topFont, l.topFont, model,
		l.topY, l.topFont, l.topFont, stickerWidth-l.pricePad, "Rs. "+price,
		l.marginX, l.barcodeY, l.barWidth, l.barcodeHeight, l.barcodeHeight, serial,
		l.marginX, l.bottomY, l.bottomFont, l.bottomFont, serial,
	)
	return zpl
}
