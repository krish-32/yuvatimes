package handlers_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	// Registers the sqlite driver that the repository's test setup depends on.
	_ "github.com/mattn/go-sqlite3"

	"backend/internal/handlers"
	"backend/internal/repository"
	"backend/internal/router"
)

func setup(t *testing.T) (http.Handler, *repository.Repository) {
	t.Helper()
	repo, err := repository.NewRepository(filepath.Join(t.TempDir(), "test.db"), "", "")
	if err != nil {
		t.Fatalf("NewRepository: %v", err)
	}
	t.Cleanup(func() { repo.DB.Close() })
	return router.New(handlers.NewHandler(repo)), repo
}

// TestRejectsZPLControlCharacters ensures ^ and ~ never reach the ZPL generator.
func TestRejectsZPLControlCharacters(t *testing.T) {
	h, _ := setup(t)
	generate := `{"productType":"Watch","brand":"Seiko^XZ","model":"M","quantity":1,"purchasePrice":1,"sellingPrice":2}`
	if rec := call(h, http.MethodPost, "/api/inventory/barcode-batches", generate); rec.Code != http.StatusBadRequest {
		t.Fatalf("generate: status %d, want %d", rec.Code, http.StatusBadRequest)
	}
	print := `{"brand":"Seiko","serials":["A1^FS"]}`
	if rec := call(h, http.MethodPost, "/api/v1/barcodes/print-zpl", print); rec.Code != http.StatusBadRequest {
		t.Fatalf("print: status %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

// stock creates a product with the given serials and commits them to IN_STOCK.
func stock(t *testing.T, repo *repository.Repository, batch, model string, sellingPrice float64, serials ...string) {
	t.Helper()
	ctx := context.Background()
	if _, err := repo.CreateBarcodeBatch(ctx, batch, "Watch", "Seiko", model, 1, sellingPrice, serials); err != nil {
		t.Fatalf("CreateBarcodeBatch: %v", err)
	}
	if _, err := repo.CommitBatch(ctx, batch); err != nil {
		t.Fatalf("CommitBatch: %v", err)
	}
}

func call(h http.Handler, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", "test-"+method+"-"+path)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// envelope decodes the APIResponse shape used by most handlers.
func envelope(t *testing.T, rec *httptest.ResponseRecorder) (message string, data map[string]interface{}) {
	t.Helper()
	var body struct {
		Message string                 `json:"message"`
		Data    map[string]interface{} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode response %q: %v", rec.Body.String(), err)
	}
	return body.Message, body.Data
}

func expectError(t *testing.T, rec *httptest.ResponseRecorder, status int, message string) {
	t.Helper()
	if rec.Code != status {
		t.Fatalf("status = %d, want %d (body %s)", rec.Code, status, rec.Body.String())
	}
	if got, _ := envelope(t, rec); got != message {
		t.Errorf("message = %q, want %q", got, message)
	}
}

func TestStageItemClientMessages(t *testing.T) {
	h, repo := setup(t)
	stock(t, repo, "a", "Model A", 10, "A1")

	if rec := call(h, http.MethodPost, "/api/checkout/sessions/s1/items", `{"barcode":"A1"}`); rec.Code != http.StatusCreated {
		t.Fatalf("first stage: status %d, body %s", rec.Code, rec.Body.String())
	}
	if rec := call(h, http.MethodPost, "/api/checkout/sessions/s1/items", `{"barcode":"A1"}`); rec.Code != http.StatusCreated {
		t.Errorf("re-stage in same session: status %d, want 201", rec.Code)
	}
	expectError(t, call(h, http.MethodPost, "/api/checkout/sessions/s2/items", `{"barcode":"A1"}`), http.StatusConflict, "This item is already in another cart.")
	expectError(t, call(h, http.MethodPost, "/api/checkout/sessions/s1/items", `{"barcode":"NOPE"}`), http.StatusNotFound, "This barcode was not found in inventory.")
}

func TestCheckoutResponseAndErrors(t *testing.T) {
	h, repo := setup(t)
	stock(t, repo, "b", "Model B", 10, "B1")

	expectError(t, call(h, http.MethodPost, "/api/checkout/sessions/empty/complete", `{"discountAmount":0}`), http.StatusConflict, "The cart is empty. Add items before checking out.")

	call(h, http.MethodPost, "/api/checkout/sessions/s3/items", `{"barcode":"B1"}`)
	if rec := call(h, http.MethodPost, "/api/checkout/sessions/s3/complete", `{"discountAmount":11}`); rec.Code != http.StatusUnprocessableEntity {
		t.Errorf("discount over total: status %d, want 422", rec.Code)
	}

	rec := call(h, http.MethodPost, "/api/checkout/sessions/s3/complete", `{"discountAmount":0}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("checkout: status %d, body %s", rec.Code, rec.Body.String())
	}
	_, data := envelope(t, rec)
	if data["receiptPrintJobId"] != "receipt-print-job-id" {
		t.Errorf("receiptPrintJobId = %v, want placeholder kept", data["receiptPrintJobId"])
	}
	if data["inventoryItemsSold"] != float64(1) {
		t.Errorf("inventoryItemsSold = %v, want 1", data["inventoryItemsSold"])
	}
}

func TestCommitTwiceAndDeleteStagedMessages(t *testing.T) {
	h, repo := setup(t)
	if _, err := repo.CreateBarcodeBatch(context.Background(), "c", "Watch", "Seiko", "Model C", 1, 10, []string{"C1"}); err != nil {
		t.Fatal(err)
	}
	if rec := call(h, http.MethodPost, "/api/inventory/barcode-batches/c/commit", ""); rec.Code != http.StatusCreated {
		t.Fatalf("first commit: status %d, body %s", rec.Code, rec.Body.String())
	}
	expectError(t, call(h, http.MethodPost, "/api/inventory/barcode-batches/c/commit", ""), http.StatusConflict, "This batch has already been added to inventory or has no items left to add.")

	call(h, http.MethodPost, "/api/checkout/sessions/s4/items", `{"barcode":"C1"}`)
	expectError(t, call(h, http.MethodDelete, "/api/inventory/barcodes/C1", ""), http.StatusConflict,
		"Only items in stock can be deleted. This item is in a cart or has already been sold.")
}

func TestReleaseFromCartEndpoint(t *testing.T) {
	h, repo := setup(t)
	stock(t, repo, "e", "Model E", 10, "E1")
	call(h, http.MethodPost, "/api/checkout/sessions/other/items", `{"barcode":"E1"}`)

	if rec := call(h, http.MethodPost, "/api/inventory/barcodes/E1/release", ""); rec.Code != http.StatusOK {
		t.Fatalf("release: status %d, body %s", rec.Code, rec.Body.String())
	}
	expectError(t, call(h, http.MethodPost, "/api/inventory/barcodes/E1/release", ""), http.StatusNotFound, "This item is not in any cart.")
}

func TestExportKeepsRowsUntilPurge(t *testing.T) {
	h, repo := setup(t)
	stock(t, repo, "d", "Model D", 1000000, "D1")
	call(h, http.MethodPost, "/api/checkout/sessions/s5/items", `{"barcode":"D1"}`)
	call(h, http.MethodPost, "/api/checkout/sessions/s5/complete", `{"discountAmount":0}`)

	_, data := envelope(t, call(h, http.MethodPost, "/api/sales/export", ""))
	csv, _ := data["csv"].(string)
	// Prices use fmt %v formatting, as the original export did
	if !strings.Contains(csv, "D1") || !strings.Contains(csv, ",1e+06") {
		t.Errorf("csv missing expected row or price format:\n%s", csv)
	}
	if serials, _ := data["serials"].([]interface{}); len(serials) != 1 {
		t.Fatalf("serials = %v, want [D1]", data["serials"])
	}

	// Export is read-only, so a second export still returns the sale
	_, again := envelope(t, call(h, http.MethodPost, "/api/sales/export", ""))
	if serials, _ := again["serials"].([]interface{}); len(serials) != 1 {
		t.Fatalf("second export serials = %v, want the sale still present", again["serials"])
	}

	if rec := call(h, http.MethodPost, "/api/sales/purge", `{"serials":["D1"]}`); rec.Code != http.StatusOK {
		t.Fatalf("purge: status %d, body %s", rec.Code, rec.Body.String())
	}
	_, after := envelope(t, call(h, http.MethodPost, "/api/sales/export", ""))
	if serials, _ := after["serials"].([]interface{}); len(serials) != 0 {
		t.Errorf("after purge serials = %v, want none", after["serials"])
	}
}
