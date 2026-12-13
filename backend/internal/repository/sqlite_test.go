package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	// The libsql driver opens local file: databases only when a sqlite driver is registered.
	_ "github.com/mattn/go-sqlite3"
)

func newTestRepo(t *testing.T) *Repository {
	t.Helper()
	repo, err := NewRepository(filepath.Join(t.TempDir(), "test.db"), "", "")
	if err != nil {
		t.Fatalf("NewRepository: %v", err)
	}
	t.Cleanup(func() { repo.DB.Close() })
	return repo
}

// stockItems creates a product with the given serials and commits them to IN_STOCK.
func stockItems(t *testing.T, repo *Repository, batchID, model string, price float64, serials ...string) string {
	t.Helper()
	ctx := context.Background()
	prod, err := repo.CreateBarcodeBatch(ctx, batchID, "Watch", "Seiko", model, 1, price, serials)
	if err != nil {
		t.Fatalf("CreateBarcodeBatch: %v", err)
	}
	if _, err := repo.CommitBatch(ctx, batchID); err != nil {
		t.Fatalf("CommitBatch: %v", err)
	}
	return prod.ID
}

func sell(t *testing.T, repo *Repository, sessionID string, discount float64, serials ...string) {
	t.Helper()
	ctx := context.Background()
	for _, s := range serials {
		if _, err := repo.StageItem(ctx, sessionID, s); err != nil {
			t.Fatalf("StageItem %s: %v", s, err)
		}
	}
	if _, err := repo.CompleteCheckout(ctx, sessionID, discount); err != nil {
		t.Fatalf("CompleteCheckout: %v", err)
	}
}

func TestLegacyDatabaseMigrates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.db")
	db, err := sql.Open("libsql", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	// Schema from before sold_at and sold_price existed
	for _, stmt := range []string{
		`CREATE TABLE products (id TEXT PRIMARY KEY, product_type TEXT NOT NULL, brand TEXT NOT NULL, model TEXT NOT NULL,
			purchase_price REAL DEFAULT 0.0, selling_price REAL DEFAULT 0.0, created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(product_type, brand, model, purchase_price, selling_price))`,
		`CREATE TABLE barcodes (serial TEXT PRIMARY KEY, batch_id TEXT NOT NULL, product_id TEXT NOT NULL,
			barcode_format TEXT NOT NULL DEFAULT 'CODE128', status TEXT NOT NULL DEFAULT 'DRAFT', checkout_session_id TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP)`,
	} {
		if _, err := db.Exec(stmt); err != nil {
			t.Fatalf("legacy setup: %v", err)
		}
	}
	db.Close()

	repo, err := NewRepository(path, "", "")
	if err != nil {
		t.Fatalf("startup on legacy database failed: %v", err)
	}
	t.Cleanup(func() { repo.DB.Close() })
	if _, err := repo.DB.Exec("SELECT sold_at, sold_price FROM barcodes LIMIT 1"); err != nil {
		t.Fatalf("sold_at/sold_price not added: %v", err)
	}
}

func TestCheckoutAllocatesDiscountInCents(t *testing.T) {
	repo := newTestRepo(t)
	stockItems(t, repo, "b1", "Model A", 10.01, "A1", "A2", "A3")
	sell(t, repo, "s1", 10.00, "A1", "A2", "A3")

	records, err := repo.ListAllSoldRecords(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 3 {
		t.Fatalf("expected 3 sold records, got %d", len(records))
	}
	var total int64
	for _, rec := range records {
		if rec.SoldPrice < 0 {
			t.Errorf("negative sold price for %s: %v", rec.Serial, rec.SoldPrice)
		}
		total += toCents(rec.SoldPrice)
	}
	// cart 30.03 minus discount 10.00 is 20.03, which rounds down to 20.00
	if total != 2000 {
		t.Errorf("sold total = %d cents, want 2000", total)
	}
}

func TestCheckoutRoundsAmountPaidToNearestRupee(t *testing.T) {
	tests := []struct {
		name     string
		price    float64
		discount float64
		wantPaid int64
	}{
		{"below half rupee rounds down", 125.40, 0, 12500},
		{"exactly half rupee rounds up", 125.50, 0, 12600},
		{"above half rupee rounds up", 125.60, 0, 12600},
		{"below half rupee at 999 rounds down", 999.25, 0, 99900},
		{"above half rupee at 999 rounds up", 999.75, 0, 100000},
		{"round-up restores amount after discount", 100.00, 0.50, 10000},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newTestRepo(t)
			stockItems(t, repo, "b1", "Model A", tt.price, "A1")
			sell(t, repo, "s1", tt.discount, "A1")

			records, err := repo.ListAllSoldRecords(context.Background())
			if err != nil {
				t.Fatal(err)
			}
			var total int64
			for _, rec := range records {
				total += toCents(rec.SoldPrice)
			}
			if total != tt.wantPaid {
				t.Errorf("amount paid = %d cents, want %d", total, tt.wantPaid)
			}
		})
	}
}

func TestCheckoutRejectsBadDiscountAndEmptyCart(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	stockItems(t, repo, "b1", "Model A", 10, "A1")

	if _, err := repo.CompleteCheckout(ctx, "empty", 0); !errors.Is(err, ErrEmptyCart) {
		t.Errorf("empty cart: got %v, want ErrEmptyCart", err)
	}

	if _, err := repo.StageItem(ctx, "s1", "A1"); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CompleteCheckout(ctx, "s1", 11); !errors.Is(err, ErrInvalidDiscount) {
		t.Errorf("discount over total: got %v, want ErrInvalidDiscount", err)
	}
	items, err := repo.GetStagedItems(ctx, "s1")
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Errorf("rejected checkout must leave the item staged, got %d", len(items))
	}
}

func TestDeleteProductRefusesActiveItems(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	productID := stockItems(t, repo, "b1", "Model A", 10, "A1", "A2")
	if _, err := repo.StageItem(ctx, "s1", "A1"); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.DeleteProduct(ctx, productID); !errors.Is(err, ErrProductHasActiveItems) {
		t.Fatalf("delete with staged item: got %v, want ErrProductHasActiveItems", err)
	}
	var count int
	repo.DB.QueryRow("SELECT COUNT(*) FROM barcodes WHERE product_id = ?", productID).Scan(&count)
	if count != 2 {
		t.Errorf("refused delete must keep all barcodes, got %d", count)
	}
}

func TestDeleteProductRemovesStockExplicitly(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	productID := stockItems(t, repo, "b1", "Model A", 10, "A1", "A2")

	removed, err := repo.DeleteProduct(ctx, productID)
	if err != nil {
		t.Fatalf("DeleteProduct: %v", err)
	}
	if removed != 2 {
		t.Errorf("removed = %d, want 2", removed)
	}
	var barcodes, products int
	repo.DB.QueryRow("SELECT COUNT(*) FROM barcodes WHERE product_id = ?", productID).Scan(&barcodes)
	repo.DB.QueryRow("SELECT COUNT(*) FROM products WHERE id = ?", productID).Scan(&products)
	if barcodes != 0 || products != 0 {
		t.Errorf("leftover rows: barcodes=%d products=%d", barcodes, products)
	}
}

func TestPurgeDeletesOnlyExportedSerials(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	stockItems(t, repo, "b1", "Model A", 5, "A1", "A2", "A3")
	sell(t, repo, "s1", 0, "A1", "A2")

	exported, err := repo.ListAllSoldRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	// A sale that happens after the export must survive the purge
	sell(t, repo, "s2", 0, "A3")

	deleted, err := repo.PurgeSoldSerials(ctx, []string{exported[0].Serial, exported[1].Serial})
	if err != nil {
		t.Fatalf("PurgeSoldSerials: %v", err)
	}
	if deleted != 2 {
		t.Errorf("deleted = %d, want 2", deleted)
	}
	remaining, err := repo.ListAllSoldRecords(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(remaining) != 1 || remaining[0].Serial != "A3" {
		t.Errorf("remaining sales = %+v, want only A3", remaining)
	}
}

func TestPurgeRemovesEmptyProductsOnly(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	soldID := stockItems(t, repo, "b1", "Model A", 5, "A1")
	keptID := stockItems(t, repo, "b2", "Model B", 5, "B1", "B2")
	sell(t, repo, "s1", 0, "A1", "B1")

	if _, err := repo.PurgeSoldSerials(ctx, []string{"A1", "B1"}); err != nil {
		t.Fatalf("PurgeSoldSerials: %v", err)
	}

	var soldProducts, keptProducts int
	repo.DB.QueryRow("SELECT COUNT(*) FROM products WHERE id = ?", soldID).Scan(&soldProducts)
	repo.DB.QueryRow("SELECT COUNT(*) FROM products WHERE id = ?", keptID).Scan(&keptProducts)
	if soldProducts != 0 {
		t.Errorf("product with no remaining units still exists")
	}
	if keptProducts != 1 {
		t.Errorf("product with units in stock was removed")
	}
}

func TestReleaseStagedItemFromAnySession(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	stockItems(t, repo, "b1", "Model A", 10, "A1")
	if _, err := repo.StageItem(ctx, "other-session", "A1"); err != nil {
		t.Fatal(err)
	}

	if err := repo.ReleaseStagedItem(ctx, "A1"); err != nil {
		t.Fatalf("ReleaseStagedItem: %v", err)
	}
	if err := repo.ReleaseStagedItem(ctx, "A1"); !errors.Is(err, ErrNotFound) {
		t.Errorf("release of an item not in a cart: got %v, want ErrNotFound", err)
	}
	if _, err := repo.StageItem(ctx, "s2", "A1"); err != nil {
		t.Errorf("released item should be stageable again: %v", err)
	}
}

func TestUpdateProductDuplicateReturnsConflict(t *testing.T) {
	repo := newTestRepo(t)
	stockItems(t, repo, "b1", "Model X", 10, "X1")
	yID := stockItems(t, repo, "b2", "Model Y", 10, "Y1")

	err := repo.UpdateProduct(context.Background(), yID, "Watch", "Seiko", "Model X", 1, 10)
	if !errors.Is(err, ErrDuplicateProduct) {
		t.Errorf("got %v, want ErrDuplicateProduct", err)
	}
}

func TestSearchMatchesTermEndingInBackslash(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	stockItems(t, repo, "b1", `Rolex\`, 10, "R1")
	stockItems(t, repo, "b2", "Omega", 10, "O1")

	results, err := repo.GetProductsSummary(ctx, 1, 50, `Rolex\`)
	if err != nil {
		t.Fatal(err)
	}
	if len(results) != 1 {
		t.Errorf("search for trailing backslash returned %d rows, want 1", len(results))
	}
}

func TestListSoldRecordsClampsLimit(t *testing.T) {
	repo := newTestRepo(t)
	stockItems(t, repo, "b1", "Model A", 10, "A1", "A2", "A3")
	sell(t, repo, "s1", 0, "A1", "A2", "A3")

	// SQLite treats a negative LIMIT as no limit, so the repository must clamp it
	records, err := repo.ListSoldRecords(context.Background(), -1, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(records) != 1 {
		t.Errorf("limit -1 returned %d rows, want 1", len(records))
	}
}

func TestFilterExistingSerialsChunks(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()

	existing := make([]string, 1200)
	for i := range existing {
		existing[i] = fmt.Sprintf("SER%04d", i)
	}
	stockItems(t, repo, "b1", "Model A", 10, existing...)

	query := append([]string{}, existing...)
	query = append(query, "UNKNOWN1", "UNKNOWN2")
	found, err := repo.FilterExistingSerials(ctx, query)
	if err != nil {
		t.Fatalf("FilterExistingSerials: %v", err)
	}
	if len(found) != len(existing) {
		t.Errorf("found %d serials, want %d", len(found), len(existing))
	}
}

func TestGetDraftBatchesGroupsSerials(t *testing.T) {
	repo := newTestRepo(t)
	ctx := context.Background()
	if _, err := repo.CreateBarcodeBatch(ctx, "b1", "Watch", "Seiko", "Model A", 1, 10, []string{"A1", "A2"}); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.CreateBarcodeBatch(ctx, "b2", "Watch", "Seiko", "Model B", 1, 10, []string{"B1"}); err != nil {
		t.Fatal(err)
	}

	drafts, err := repo.GetDraftBatches(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(drafts) != 2 {
		t.Fatalf("got %d batches, want 2", len(drafts))
	}
	for _, d := range drafts {
		serials := d["serials"].([]string)
		switch d["batchId"] {
		case "b1":
			if len(serials) != 2 {
				t.Errorf("b1 serials = %v, want 2", serials)
			}
		case "b2":
			if len(serials) != 1 {
				t.Errorf("b2 serials = %v, want 1", serials)
			}
		}
	}
}
