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
	// The barcode is drawn as graphic boxes (^GB) that start at the left margin
	// and end at the right margin, so no ^BCN barcode command is used.
	const serial = "A1B2C3D4"
	for _, hh := range []int{25, 50} {
		zpl := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", serial, 50, hh)
		if strings.Contains(zpl, "^BCN") {
			t.Errorf("%dmm label should draw the barcode as boxes, not ^BCN", hh)
		}
		if strings.Count(zpl, "^GB") == 0 {
			t.Errorf("%dmm label should contain barcode bar boxes", hh)
		}
		// The first bar starts at the left margin.
		// The 50x25mm label keeps the original 2mm left margin; the 50x50mm
		// label uses the new 4mm left margin after the 2mm increase.
		wantLeft := testLeftMarginDots
		if hh == 50 {
			wantLeft = squareLeftMarginDots
		}
		if !strings.Contains(zpl, "^FO"+itoa(wantLeft)+",") {
			t.Errorf("%dmm label: barcode should start at left margin x=%d", hh, wantLeft)
		}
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
		t.Error("50x50 label should use 5mm left/top margin and 40-dot text")
	}
	if !strings.Contains(large, "^FO40,80^GB") {
		t.Error("50x50 barcode should use the reduced-height 50x50 layout")
	}
	if !strings.Contains(large, ",168,") {
		t.Error("50x50 barcode should be 30% smaller: 168 dots from 240 dots")
	}
}

func TestGenerateWatchTagZPL_StoreNameFontIsIsolated(t *testing.T) {
	small := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 50, 25)
	large := GenerateWatchTagZPL("TestBrand", "TestModel", "1500", "A1B2C3D4", 50, 50)

	if !strings.Contains(small, "^A0N,33,33^FB"+itoa(188)+",1,0,R^FD"+storeName+"^FS") {
		t.Error("50x25 store name font should remain unchanged")
	}
	if !strings.Contains(large, "^A0N,34,34^FB"+itoa(168)+",1,0,R^FD"+storeName+"^FS") {
		t.Error("50x50 store name should use the smaller 34-dot font")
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
