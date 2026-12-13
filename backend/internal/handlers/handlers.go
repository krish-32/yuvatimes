package handlers

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"backend/internal/models"
	"backend/internal/repository"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Handler struct {
	Repo *repository.Repository
}

func NewHandler(repo *repository.Repository) *Handler {
	return &Handler{Repo: repo}
}

func respondJSON(w http.ResponseWriter, status int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		// Headers already written; log the encoding failure for debugging
		fmt.Printf("[WARN] failed to encode JSON response: %v\n", err)
	}
}

func respondError(w http.ResponseWriter, status int, message string) {
	respondJSON(w, status, models.APIResponse{Status: "error", Message: message})
}

// serverError logs the underlying error and returns only a fixed message to the client.
func serverError(w http.ResponseWriter, message string, err error) {
	fmt.Printf("[ERROR] response=%q: %v\n", message, err)
	respondError(w, http.StatusInternalServerError, message)
}

// hasZPLControlChars reports whether any value contains ^ or ~, which ZPL reads
// as command characters when the value is written into a label.
func hasZPLControlChars(values ...string) bool {
	for _, value := range values {
		if strings.ContainsAny(value, "^~") {
			return true
		}
	}
	return false
}

// brandModelLengthError returns a client message when brand or model is longer than the limit
// for the product type, or "" when both fit. Clock labels allow fewer characters than watches
// and other categories. The limits match the frontend in utils/productForm.js.
func brandModelLengthError(productType, brand, model string) string {
	brandMax, modelMax := 12, 11
	if strings.EqualFold(strings.TrimSpace(productType), "clock") {
		brandMax, modelMax = 8, 11
	}
	if utf8.RuneCountInString(brand) > brandMax {
		return fmt.Sprintf("Brand must be %d characters or fewer.", brandMax)
	}
	if utf8.RuneCountInString(model) > modelMax {
		return fmt.Sprintf("Model must be %d characters or fewer.", modelMax)
	}
	return ""
}

func (h *Handler) GenerateBarcodes(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ProductType   string  `json:"productType"`
		Brand         string  `json:"brand"`
		Model         string  `json:"model"`
		Quantity      int     `json:"quantity"`
		PurchasePrice float64 `json:"purchasePrice"`
		SellingPrice  float64 `json:"sellingPrice"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "The request could not be read. Please refresh the page and try again.")
		return
	}
	if req.Quantity <= 0 || req.ProductType == "" || req.Brand == "" || req.Model == "" {
		respondError(w, http.StatusBadRequest, "Product type, brand, model and quantity are required.")
		return
	}
	if req.Quantity > 500 {
		respondError(w, http.StatusBadRequest, "You can generate at most 500 barcodes at a time.")
		return
	}
	if len(req.ProductType) > 100 {
		respondError(w, http.StatusBadRequest, "Product type must be 100 characters or fewer.")
		return
	}
	if msg := brandModelLengthError(req.ProductType, req.Brand, req.Model); msg != "" {
		respondError(w, http.StatusBadRequest, msg)
		return
	}
	if req.PurchasePrice < 0 || req.SellingPrice < 0 {
		respondError(w, http.StatusBadRequest, "Prices cannot be negative.")
		return
	}

	if hasZPLControlChars(req.Brand, req.Model) {
		respondError(w, http.StatusBadRequest, "Brand and model cannot contain ^ or ~.")
		return
	}

	batchID := uuid.New().String()

	// Generate all candidate serials in memory first (no DB calls)
	barcodes := make([]string, 0, req.Quantity)
	seen := make(map[string]bool, req.Quantity)
	for len(barcodes) < req.Quantity {
		uid := strings.ToUpper(strings.Split(uuid.New().String(), "-")[0])
		if !seen[uid] {
			seen[uid] = true
			barcodes = append(barcodes, uid)
		}
	}

	// Single batch DB query to check for collisions, then regenerate any conflicts
	existing, err := h.Repo.FilterExistingSerials(r.Context(), barcodes)
	if err != nil {
		serverError(w, "Could not generate barcodes right now. Please try again.", err)
		return
	}
	if len(existing) > 0 {
		// Replace colliding serials with fresh ones
		for i := range barcodes {
			if existing[barcodes[i]] {
				delete(seen, barcodes[i])
				for {
					candidate := strings.ToUpper(strings.Split(uuid.New().String(), "-")[0])
					if !seen[candidate] && !existing[candidate] {
						barcodes[i] = candidate
						seen[candidate] = true
						break
					}
				}
			}
		}
	}

	resBarcodes := make([]map[string]interface{}, 0, req.Quantity)
	for _, serial := range barcodes {
		resBarcodes = append(resBarcodes, map[string]interface{}{
			"serial": serial, "barcodeFormat": "CODE128", "barcodeValue": serial,
		})
	}

	prod, err := h.Repo.CreateBarcodeBatch(r.Context(), batchID, req.ProductType, req.Brand, req.Model, req.PurchasePrice, req.SellingPrice, barcodes)
	if err != nil {
		if errors.Is(err, repository.ErrConflict) {
			respondError(w, http.StatusConflict, err.Error())
			return
		}
		serverError(w, "Could not save the barcode batch. Please try again.", err)
		return
	}

	res := map[string]interface{}{
		"batchId":      batchID,
		"productDraft": map[string]interface{}{"productType": prod.ProductType, "brand": prod.Brand, "model": prod.Model, "purchasePrice": prod.PurchasePrice, "sellingPrice": prod.SellingPrice},
		"barcodes":     resBarcodes,
	}
	respondJSON(w, http.StatusCreated, models.APIResponse{Status: "success", Data: res})
}

func (h *Handler) CommitBatch(w http.ResponseWriter, r *http.Request) {
	batchID := chi.URLParam(r, "batchId")
	idemKey := r.Header.Get("Idempotency-Key")
	if idemKey == "" {
		respondError(w, http.StatusBadRequest, "This request could not be verified. Please refresh the page and try again.")
		return
	}

	res, err := h.Repo.CommitBatch(r.Context(), batchID)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			respondError(w, http.StatusUnprocessableEntity, "This barcode batch could not be found. Please refresh the page.")
		case errors.Is(err, repository.ErrConflict):
			respondError(w, http.StatusConflict, "This batch has already been added to inventory or has no items left to add.")
		default:
			serverError(w, "Could not add the batch to inventory. Please try again.", err)
		}
		return
	}
	respondJSON(w, http.StatusCreated, models.APIResponse{Status: "success", Data: res})
}

func (h *Handler) RevertBatch(w http.ResponseWriter, r *http.Request) {
	batchID := chi.URLParam(r, "batchId")
	if batchID == "" {
		respondError(w, http.StatusBadRequest, "Batch ID is missing.")
		return
	}

	err := h.Repo.RevertBatch(r.Context(), batchID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			respondError(w, http.StatusBadRequest, "This batch can't be cancelled because it has already been added to inventory.")
			return
		}
		serverError(w, "Could not cancel the batch. Please try again.", err)
		return
	}

	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Message: "Barcode batch cancelled."})
}

func (h *Handler) GetDraftBatches(w http.ResponseWriter, r *http.Request) {
	drafts, err := h.Repo.GetDraftBatches(r.Context())
	if err != nil {
		serverError(w, "Could not load draft batches. Please try again.", err)
		return
	}
	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Data: drafts})
}

// GetDashboardStats returns aggregated inventory statistics computed in the DB.
func (h *Handler) GetDashboardStats(w http.ResponseWriter, r *http.Request) {
	stats, err := h.Repo.GetDashboardStats(r.Context())
	if err != nil {
		respondError(w, http.StatusInternalServerError, "Could not load dashboard stats. Please try again.")
		return
	}
	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Data: stats})
}

func (h *Handler) GetProducts(w http.ResponseWriter, r *http.Request) {
	page, _ := strconv.Atoi(r.URL.Query().Get("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	if limit < 1 || limit > 100 {
		limit = 50
	}

	// Optional combined search query parameter (searches across type, brand, and model)
	search := strings.TrimSpace(r.URL.Query().Get("search"))
	if len(search) > 100 {
		search = search[:100]
	}

	res, err := h.Repo.GetProductsSummary(r.Context(), page, limit, search)
	if err != nil {
		serverError(w, "Could not load products. Please try again.", err)
		return
	}
	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Data: res})
}

func (h *Handler) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	productID := chi.URLParam(r, "id")
	if productID == "" {
		respondError(w, http.StatusBadRequest, "Product ID is missing.")
		return
	}

	barcodesRemoved, err := h.Repo.DeleteProduct(r.Context(), productID)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			respondError(w, http.StatusNotFound, "We couldn't find that product. It may have already been deleted.")
		case errors.Is(err, repository.ErrProductHasActiveItems):
			respondError(w, http.StatusConflict, "This product has sold or in-cart items, so it can't be deleted.")
		default:
			serverError(w, "Could not delete the product. Please try again.", err)
		}
		return
	}

	respondJSON(w, http.StatusOK, models.APIResponse{
		Status:  "success",
		Message: fmt.Sprintf("Product and %d barcode(s) deleted.", barcodesRemoved),
		Data: map[string]interface{}{
			"productId":       productID,
			"barcodesRemoved": barcodesRemoved,
		},
	})
}

func (h *Handler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	productID := chi.URLParam(r, "id")
	if productID == "" {
		respondError(w, http.StatusBadRequest, "Product ID is missing.")
		return
	}

	var req struct {
		ProductType   string  `json:"productType"`
		Brand         string  `json:"brand"`
		Model         string  `json:"model"`
		PurchasePrice float64 `json:"purchasePrice"`
		SellingPrice  float64 `json:"sellingPrice"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusUnprocessableEntity, "The request could not be read. Please refresh the page and try again.")
		return
	}

	if req.ProductType == "" || req.Brand == "" || req.Model == "" {
		respondError(w, http.StatusBadRequest, "Product type, brand and model are required.")
		return
	}
	if len(req.ProductType) > 100 {
		respondError(w, http.StatusBadRequest, "Product type must be 100 characters or fewer.")
		return
	}
	if msg := brandModelLengthError(req.ProductType, req.Brand, req.Model); msg != "" {
		respondError(w, http.StatusBadRequest, msg)
		return
	}
	if req.PurchasePrice < 0 || req.SellingPrice < 0 {
		respondError(w, http.StatusBadRequest, "Prices cannot be negative.")
		return
	}

	if hasZPLControlChars(req.Brand, req.Model) {
		respondError(w, http.StatusBadRequest, "Brand and model cannot contain ^ or ~.")
		return
	}

	err := h.Repo.UpdateProduct(r.Context(), productID, req.ProductType, req.Brand, req.Model, req.PurchasePrice, req.SellingPrice)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			respondError(w, http.StatusNotFound, "We couldn't find that product. It may have already been deleted.")
		case errors.Is(err, repository.ErrDuplicateProduct):
			respondError(w, http.StatusConflict, "A product with the same type, brand, model and prices already exists.")
		default:
			serverError(w, "Could not update the product. Please try again.", err)
		}
		return
	}

	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Message: "Product updated successfully"})
}

func (h *Handler) SearchBarcode(w http.ResponseWriter, r *http.Request) {
	barcodeValue := chi.URLParam(r, "barcodeValue")
	if barcodeValue == "" {
		respondError(w, http.StatusBadRequest, "Barcode is missing.")
		return
	}
	res, err := h.Repo.SearchBarcode(r.Context(), barcodeValue)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			respondError(w, http.StatusNotFound, "No matching item was found in inventory.")
			return
		}
		serverError(w, "Could not search for this barcode. Please try again.", err)
		return
	}
	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Data: res})
}

func (h *Handler) StageCartItem(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	idemKey := r.Header.Get("Idempotency-Key")
	if idemKey == "" {
		respondError(w, http.StatusBadRequest, "This request could not be verified. Please refresh the page and try again.")
		return
	}

	var req struct {
		Barcode string `json:"barcode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Barcode == "" {
		respondError(w, http.StatusUnprocessableEntity, "The scanned barcode could not be read. Please scan again.")
		return
	}

	res, err := h.Repo.StageItem(r.Context(), sessionID, req.Barcode)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			respondError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, repository.ErrConflict):
			respondError(w, http.StatusConflict, err.Error())
		default:
			serverError(w, "Could not add the item to the cart. Please try again.", err)
		}
		return
	}
	respondJSON(w, http.StatusCreated, models.APIResponse{Status: "success", Data: res})
}

func (h *Handler) UnstageCartItem(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	barcode := chi.URLParam(r, "serial")

	err := h.Repo.UnstageItem(r.Context(), sessionID, barcode)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			respondError(w, http.StatusNotFound, "This item is not in the cart.")
			return
		}
		serverError(w, "Could not remove the item from the cart. Please try again.", err)
		return
	}
	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Message: "Item removed from cart"})
}

func (h *Handler) GetCartItems(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")

	items, err := h.Repo.GetStagedItems(r.Context(), sessionID)
	if err != nil {
		serverError(w, "Could not load the cart. Please try again.", err)
		return
	}

	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Data: items})
}

func (h *Handler) CompleteCheckout(w http.ResponseWriter, r *http.Request) {
	sessionID := chi.URLParam(r, "sessionId")
	idemKey := r.Header.Get("Idempotency-Key")
	if idemKey == "" {
		respondError(w, http.StatusBadRequest, "This request could not be verified. Please refresh the page and try again.")
		return
	}

	var reqBody struct {
		DiscountAmount float64 `json:"discountAmount"`
	}
	// Decode may fail if body is empty (default 0), but reject malformed JSON
	if err := json.NewDecoder(r.Body).Decode(&reqBody); err != nil && r.ContentLength > 0 {
		respondError(w, http.StatusBadRequest, "The checkout request could not be read. Please refresh the page and try again.")
		return
	}
	if reqBody.DiscountAmount < 0 {
		respondError(w, http.StatusBadRequest, "Discount cannot be negative.")
		return
	}

	res, err := h.Repo.CompleteCheckout(r.Context(), sessionID, reqBody.DiscountAmount)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrEmptyCart):
			respondError(w, http.StatusConflict, "The cart is empty. Add items before checking out.")
		case errors.Is(err, repository.ErrInvalidDiscount):
			respondError(w, http.StatusUnprocessableEntity, "Discount must be between 0 and the cart total.")
		case errors.Is(err, repository.ErrConflict):
			respondError(w, http.StatusConflict, err.Error())
		default:
			serverError(w, "Checkout could not be completed. Please try again.", err)
		}
		return
	}
	respondJSON(w, http.StatusCreated, models.APIResponse{Status: "success", Data: res})
}

// GetSales handles paginated retrieval of sold records
func (h *Handler) GetSales(w http.ResponseWriter, r *http.Request) {
	limitStr := r.URL.Query().Get("limit")
	offsetStr := r.URL.Query().Get("offset")

	limit, err := strconv.Atoi(limitStr)
	if err != nil || limit <= 0 {
		limit = 50
	}
	limit = min(limit, repository.MaxPageSize)
	offset, err := strconv.Atoi(offsetStr)
	if err != nil || offset < 0 {
		offset = 0
	}

	records, err := h.Repo.ListSoldRecords(r.Context(), limit, offset)
	if err != nil {
		serverError(w, "Could not load sales. Please try again.", err)
		return
	}

	nextOffset := offset + limit
	var hasNextPage bool
	if len(records) == limit {
		hasNextPage = true
	} else {
		hasNextPage = false
	}

	respondJSON(w, http.StatusOK, map[string]interface{}{
		"data":        records,
		"nextOffset":  nextOffset,
		"hasNextPage": hasNextPage,
	})
}

// csvSafe prefixes text that spreadsheet apps would run as a formula, so staff-entered
// brand or model values cannot execute when the export is opened.
func csvSafe(s string) string {
	if s != "" && strings.ContainsRune("=+-@\t\r", rune(s[0])) {
		return "'" + s
	}
	return s
}

// ExportSales builds the sales CSV without deleting anything. The client calls PurgeSales with
// the returned serials only after the file has been saved.
func (h *Handler) ExportSales(w http.ResponseWriter, r *http.Request) {
	records, err := h.Repo.ListAllSoldRecords(r.Context())
	if err != nil {
		serverError(w, "Could not export sales. Please try again.", err)
		return
	}

	var buf bytes.Buffer
	writer := csv.NewWriter(&buf)
	if err := writer.Write([]string{"Serial", "Batch ID", "Status", "Session ID", "Sold At", "Product Type", "Brand", "Model", "Purchase Price", "Selling Price"}); err != nil {
		serverError(w, "Could not export sales. Please try again.", err)
		return
	}

	serials := make([]string, 0, len(records))
	for _, rec := range records {
		serials = append(serials, rec.Serial)
		if err := writer.Write([]string{
			rec.Serial,
			rec.BatchID,
			rec.Status,
			rec.SessionID,
			rec.SoldAt,
			csvSafe(rec.ProductType),
			csvSafe(rec.Brand),
			csvSafe(rec.Model),
			fmt.Sprintf("%v", rec.PurchasePrice),
			fmt.Sprintf("%v", rec.SellingPrice),
		}); err != nil {
			serverError(w, "Could not export sales. Please try again.", err)
			return
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		serverError(w, "Could not export sales. Please try again.", err)
		return
	}

	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Data: map[string]interface{}{
		"csv":     buf.String(),
		"serials": serials,
	}})
}

// PurgeSales permanently deletes exported sales by serial. It runs only after the client has
// saved the CSV, and it skips any serial that is no longer SOLD.
func (h *Handler) PurgeSales(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
	var req struct {
		Serials []string `json:"serials"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusUnprocessableEntity, "The request could not be read. Please refresh the page and try again.")
		return
	}
	if len(req.Serials) == 0 {
		respondError(w, http.StatusBadRequest, "Select at least one sale to remove.")
		return
	}

	deleted, err := h.Repo.PurgeSoldSerials(r.Context(), req.Serials)
	if err != nil {
		serverError(w, "Could not remove the exported sales. Please try again.", err)
		return
	}
	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Message: "Exported sales removed.", Data: map[string]interface{}{"deleted": deleted}})
}

// GetProductItems returns all barcode items for a product, ordered FIFO (created_at ASC).
func (h *Handler) GetProductItems(w http.ResponseWriter, r *http.Request) {
	productID := chi.URLParam(r, "id")
	if productID == "" {
		respondError(w, http.StatusBadRequest, "Product ID is missing.")
		return
	}

	items, err := h.Repo.GetProductItems(r.Context(), productID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			respondError(w, http.StatusNotFound, "We couldn't find that product. It may have already been deleted.")
			return
		}
		serverError(w, "Could not load product items. Please try again.", err)
		return
	}

	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Data: items})
}

// ReleaseFromCart removes a STAGED item from whichever cart holds it and returns it to stock.
func (h *Handler) ReleaseFromCart(w http.ResponseWriter, r *http.Request) {
	serial := chi.URLParam(r, "serial")
	if serial == "" {
		respondError(w, http.StatusBadRequest, "Barcode is missing.")
		return
	}

	if err := h.Repo.ReleaseStagedItem(r.Context(), serial); err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			respondError(w, http.StatusNotFound, err.Error())
			return
		}
		serverError(w, "Could not return the item to stock. Please try again.", err)
		return
	}
	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Message: "Item returned to stock."})
}

// DeleteBarcode deletes a single barcode item (only IN_STOCK or DRAFT).
func (h *Handler) DeleteBarcode(w http.ResponseWriter, r *http.Request) {
	serial := chi.URLParam(r, "serial")
	if serial == "" {
		respondError(w, http.StatusBadRequest, "Barcode is missing.")
		return
	}

	_, err := h.Repo.DeleteBarcode(r.Context(), serial)
	if err != nil {
		switch {
		case errors.Is(err, repository.ErrNotFound):
			respondError(w, http.StatusNotFound, "This barcode was not found in inventory.")
		case errors.Is(err, repository.ErrConflict):
			respondError(w, http.StatusConflict, err.Error())
		default:
			serverError(w, "Could not delete the barcode. Please try again.", err)
		}
		return
	}

	respondJSON(w, http.StatusOK, models.APIResponse{Status: "success", Message: "Barcode deleted successfully"})
}
