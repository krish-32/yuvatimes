package printer

import (
	"strings"
	"testing"
)

// labelWidthDots and the margin constants used by the layout.
const testLeftMarginDots = 2 * dpmm

func TestGenerateWatchTagZPL_LabelDimensions(t *testing.T) {
	tests := []struct {
		name       string
		widthMM    int
		heightMM   int
		wantWidth  int
		wantHeight int
	}{
		{name: "50x25mm", widthMM: 50, heightMM: 25, wantWidth: 400, wantHeight: 200},
		{name: "50x50mm", widthMM: 50, heightMM: 50, wantWidth: 400, wantHeight: 400},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			zpl := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "SN123456", tt.widthMM, tt.heightMM)

			if want := "^PW" + itoa(tt.wantWidth); !strings.Contains(zpl, want) {
				t.Errorf("expected print width %s", want)
			}
			if want := "^LL" + itoa(tt.wantHeight); !strings.Contains(zpl, want) {
				t.Errorf("expected label length %s", want)
			}
		})
	}
}

func TestGenerateWatchTagZPL_SameContentForBothSizes(t *testing.T) {
	small := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "SN123456", 50, 25)
	large := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "SN123456", 50, 50)

	for _, field := range []string{"TestBrand", "TestModel", "Rs. 1500", storeName} {
		if !strings.Contains(small, field) {
			t.Errorf("50x25 label missing field: %s", field)
		}
		if !strings.Contains(large, field) {
			t.Errorf("50x50 label missing field: %s", field)
		}
	}

	for _, label := range []string{"Brand:", "Model:", "Price:", "Serial:"} {
		if strings.Contains(large, label) {
			t.Errorf("unexpected additional detail field: %s", label)
		}
	}
}

func TestGenerateWatchTagZPL_BarcodeSpansFullWidth(t *testing.T) {
	const serial = "A1B2C3D4"
	small := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", serial, 50, 25)
	if strings.Contains(small, "^BCN") {
		t.Error("50x25mm label should keep its existing graphic barcode rendering")
	}
	if strings.Count(small, "^GB") == 0 {
		t.Error("50x25mm label should contain barcode bar boxes")
	}

	large := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", serial, 50, 50)
	if strings.Contains(large, "^BCN") {
		t.Error("50x50mm label should use exact-width graphic Code 128 rendering")
	}
	if strings.Count(large, "^GB") == 0 {
		t.Error("50x50mm label should contain high-quality barcode bars")
	}
}

func TestGenerateWatchTagZPL_LargeLabelLayoutIsIsolated(t *testing.T) {
	small := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 50, 25)
	large := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 50, 50)

	if strings.Contains(small, "^A0N,40,40") {
		t.Error("50x25 label unexpectedly received the 50x50 font size")
	}
	if strings.Contains(small, "^FO32,") {
		t.Error("50x25 label unexpectedly received 50x50 left margin")
	}
	if !strings.Contains(large, "^FO40,24^A0N,40,40") {
		t.Error("50x50 label should retain 5mm left/top margin and 40-dot brand/model text")
	}
	if !strings.Contains(large, "^FO16,76^GB") {
		t.Error("50x50 barcode should use the 50x25mm 16-dot left origin")
	}
	if !strings.Contains(large, ",110,") {
		t.Error("50x50 barcode should use the same 110-dot height as 50x25mm")
	}
	if !strings.Contains(large, "^FO40,220^A0N,72,72^FB336,1,0,C") {
		t.Error("50x50 rupees amount should be closer to the barcode and horizontally centered")
	}
	if !strings.Contains(small, "^FO16,167^A0N,33,33^FB188,1,0,L") {
		t.Error("50x25 rupees amount alignment should remain left")
	}
	if !strings.Contains(large, "^FO40,326^A0N,40,40^FB336,1,0,C^FD"+storeName+"^FS") {
		t.Error("50x50 Yuva Times should have equal spacing from the price and be horizontally centered")
	}
}

func TestGenerateWatchTagZPL_StoreNameFontIsIsolated(t *testing.T) {
	small := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 50, 25)
	large := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 50, 50)

	if !strings.Contains(small, "^FO16,167^A0N,33,33^FB188,1,0,L^FD") {
		t.Error("50x25 price font and layout should remain unchanged")
	}
	if !strings.Contains(small, "^A0N,33,33^FB"+itoa(188)+",1,0,R^FD"+storeName+"^FS") {
		t.Error("50x25 store name font and alignment should remain unchanged")
	}
	if !strings.Contains(large, "^A0N,40,40^FB"+itoa(336)+",1,0,C^FD"+storeName+"^FS") {
		t.Error("50x50 store name should match the 40-dot brand/model text and be centered")
	}
}

func TestGenerateWatchTagZPL_BarcodeRenderingIsIsolated(t *testing.T) {
	const serial = "A1B2C3D4"

	small := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", serial, 50, 25)
	if strings.Contains(small, "^BCN") {
		t.Error("50x25mm label should keep its existing graphic barcode rendering")
	}
	if strings.Count(small, "^GB") == 0 {
		t.Error("50x25mm label should contain barcode bar boxes")
	}
	if !strings.Contains(small, "^FO"+itoa(testLeftMarginDots)+",") {
		t.Errorf("50x25mm label should keep left margin x=%d", testLeftMarginDots)
	}

	large := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", serial, 50, 50)
	if strings.Contains(large, "^BCN") {
		t.Error("50x50mm label should use exact-width graphic Code 128 rendering")
	}
	if strings.Count(large, "^GB") == 0 {
		t.Error("50x50mm label should contain high-quality barcode bars")
	}
}

func TestGenerateWatchTagZPL_50x25mmTopTextAndBarcodeMoveUpward(t *testing.T) {
	small := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 50, 25)

	if !strings.Contains(small, "^FO16,0^A0N,33,33") {
		t.Error("50x25 top text should be at the top edge")
	}
	if !strings.Contains(small, "^FO16,37^GB") {
		t.Error("50x25 barcode should move 2mm upward")
	}
}

func TestGenerateWatchTagZPL_Clock48x48PriceRow(t *testing.T) {
	clock := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 48, 48)

	if !strings.Contains(clock, "^FO16,37^GB") {
		t.Error("48x48 barcode should keep its existing position")
	}
	if !strings.Contains(clock, "^FO72,151^A0N,24,24^FDA^FS") || !strings.Contains(clock, "^FO296,151^A0N,24,24^FD4^FS") {
		t.Error("48x48 serial should be centered text with 1mm letter spacing directly below the barcode")
	}
	if !strings.Contains(clock, "^FO16,179^A0N,150,74^FB360,1,0,C^FDRs. 1500^FS") {
		t.Error("48x48 price should sit below the serial in a centered, slightly smaller font")
	}
	if !strings.Contains(clock, "^FO16,335^A0N,33,33^FB360,1,0,R^FD"+storeName+"^FS") {
		t.Error("48x48 Yuva Times should sit 2mm higher (y=351 -> 335) at the existing font size")
	}
}

func TestGenerateWatchTagZPL_48x24SerialRow(t *testing.T) {
	watch := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 48, 24)

	if !strings.Contains(watch, "^FO16,8^A0N,32,32^FB180,1,0,L^FDTestBrand^FS") {
		t.Error("48x24 brand should start at the 1mm top margin (y=8)")
	}
	if !strings.Contains(watch, "^FO16,44^GB5,84,5^FS") {
		t.Error("48x24 barcode should start at y=44 with an 84-dot height")
	}
	if strings.Contains(watch, ",110,") {
		t.Error("48x24 barcode should no longer use the 110-dot height")
	}
	if !strings.Contains(watch, "^FO72,132^A0N,24,24^FDA^FS") || !strings.Contains(watch, "^FO296,132^A0N,24,24^FD4^FS") {
		t.Error("48x24 serial should be centered with 1mm letter spacing on its own row (y=132)")
	}
}

func TestGenerateWatchTagZPL_48x24LayoutUnchanged(t *testing.T) {
	watch := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 48, 24)

	if !strings.Contains(watch, "^FO16,160^A0N,32,32^FB180,1,0,L^FDRs. 1500^FS") {
		t.Error("48x24 price layout should remain unchanged")
	}
	if !strings.Contains(watch, "^FO196,160^A0N,32,32^FB180,1,0,R^FD"+storeName+"^FS") {
		t.Error("48x24 store name layout should remain unchanged")
	}
}

// itoa formats an int without pulling in strconv for a single helper.
func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		b = append([]byte{'-'}, b...)
	}
	return string(b)
}
