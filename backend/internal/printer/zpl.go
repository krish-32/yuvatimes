package printer

import "fmt"

// watchLayout holds the layout values for a single sticker.
//   - marginX: left x position (dots) of model, barcode and serial text.
//   - pricePad: dots kept clear on the right edge for the price text.
type watchLayout struct {
	topFont, bottomFont, barWidth, barcodeHeight, topY, barcodeY, bottomY, marginX, pricePad int
}

// layoutFor returns the layout for a given label height (mm).
// 48x48mm (384 dots) extends the barcode up and down to fill the label height.
// 48x24mm (192 dots) fills the label top to bottom.
// Every label uses a 1mm (8 dot) side margin. Bar width stays 3 so barcode
// quality is preserved.
func layoutFor(heightMM int) watchLayout {
	if heightMM > 24 {
		return watchLayout{50, 50, 3, 236, 20, 84, 330, 8, 8}
	}
	// 48x24mm (192 dots): top text at 6, barcode at 44 (8-dot gap to text),
	// bottom text at 152 (8-dot gap to barcode), ending at 182.
	return watchLayout{30, 30, 3, 100, 6, 44, 152, 8, 8}
}

// GenerateWatchTagZPL builds a ZPL label for a watch/clock barcode sticker.
// widthMM and heightMM define the physical label size in millimetres.
// At 203 dpi (8 dpmm), dots = mm * 8.
func GenerateWatchTagZPL(brand, model, price, serial string, widthMM, heightMM int) string {
	width := widthMM * 8
	height := heightMM * 8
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
	height := heightMM * 8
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
// remaining serial. It is a double-width page with the sticker on the left,
// the same for 48x24mm and 48x48mm, so every page has the same size and the
// remaining sticker is not centred.
func GenerateWatchTagZPLSingleWide(brand, model, price, serial string, widthMM, heightMM int) string {
	stickerWidth := widthMM * 8
	totalWidth := widthMM * 2 * 8
	height := heightMM * 8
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
