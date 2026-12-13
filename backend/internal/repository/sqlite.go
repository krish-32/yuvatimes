package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"net/url"
	"strings"
	"time"

	"backend/internal/models"

	"github.com/google/uuid"
	// Registers the sqlite3 driver that libsql uses for file: URLs (local dev).
	_ "github.com/mattn/go-sqlite3"
	_ "github.com/tursodatabase/libsql-client-go/libsql"
)

type Repository struct {
	DB *sql.DB
}

// Sentinel errors. Handlers match them with errors.Is to choose HTTP status codes.
// Wrapped messages carry detail for logs only and are never returned to clients.
var (
	ErrNotFound              = errors.New("not found")
	ErrConflict              = errors.New("conflict")
	ErrEmptyCart             = errors.New("cart is empty")
	ErrInvalidDiscount       = errors.New("discount must be between 0 and the cart total")
	ErrDuplicateProduct      = errors.New("a product with these details already exists")
	ErrProductHasActiveItems = errors.New("product has sold or in-cart items")
)

// clientError is an expected outcome whose message is safe to return to clients.
// errors.Is matches the sentinel it stands for. Handlers return only these messages verbatim.
type clientError struct {
	msg  string
	kind error
}

func (e clientError) Error() string        { return e.msg }
func (e clientError) Is(target error) bool { return target == e.kind }

// MaxPageSize caps the rows returned by paginated queries.
const MaxPageSize = 100

// maxSQLVars keeps IN (...) lists under SQLite's bound-parameter limit.
const maxSQLVars = 500

// NewRepository creates a new repository. If tursoURL is provided, it connects to
// Turso Cloud DB. Otherwise it falls back to a local SQLite file (for local dev).
func NewRepository(dbPath, tursoURL, tursoAuthToken string) (*Repository, error) {
	var db *sql.DB
	var err error

	if tursoURL != "" {
		// Production: Connect to Turso Cloud DB via libsql HTTP driver
		// libsql-client-go accepts the token as a query param on the URL
		parsedURL, parseErr := url.Parse(tursoURL)
		if parseErr != nil {
			return nil, fmt.Errorf("invalid Turso URL: %w", parseErr)
		}
		if tursoAuthToken != "" {
			q := parsedURL.Query()
			q.Set("authToken", tursoAuthToken)
			parsedURL.RawQuery = q.Encode()
		}
		db, err = sql.Open("libsql", parsedURL.String())
		if err != nil {
			return nil, err
		}
		// For remote Turso, allow a small connection pool
		db.SetMaxOpenConns(5)
		db.SetMaxIdleConns(3)
		db.SetConnMaxLifetime(5 * time.Minute)
	} else {
		// Local dev: Use a local SQLite file via the libsql driver (file: scheme)
		db, err = sql.Open("libsql", "file:"+dbPath)
		if err != nil {
			return nil, err
		}
		// Single connection is safest for local SQLite file access
		db.SetMaxOpenConns(1)
	}

	// Applies only to the connection it runs on. Nothing relies on FK enforcement:
	// product deletes remove dependent rows explicitly (see DeleteProduct).
	if _, err := db.Exec("PRAGMA foreign_keys = ON"); err != nil {
		return nil, fmt.Errorf("failed to enable foreign keys: %w", err)
	}

	repo := &Repository{DB: db}
	if err := repo.initSchema(); err != nil {
		return nil, err
	}
	return repo, nil
}

func (r *Repository) initSchema() error {
	tables := []string{
		`CREATE TABLE IF NOT EXISTS products (
			id TEXT PRIMARY KEY,
			product_type TEXT NOT NULL,
			brand TEXT NOT NULL,
			model TEXT NOT NULL,
			purchase_price REAL DEFAULT 0.0,
			selling_price REAL DEFAULT 0.0,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			UNIQUE(product_type, brand, model, purchase_price, selling_price)
		);`,
		`CREATE TABLE IF NOT EXISTS barcodes (
			serial TEXT PRIMARY KEY,
			batch_id TEXT NOT NULL,
			product_id TEXT NOT NULL,
			barcode_format TEXT NOT NULL DEFAULT 'CODE128',
			status TEXT NOT NULL DEFAULT 'DRAFT',
			checkout_session_id TEXT,
			created_at DATETIME DEFAULT CURRENT_TIMESTAMP,
			sold_at DATETIME,
			sold_price REAL,
			FOREIGN KEY(product_id) REFERENCES products(id) ON DELETE CASCADE
		);`,
	}
	for _, q := range tables {
		if _, err := r.DB.Exec(q); err != nil {
			return err
		}
	}

	// Columns that older databases lack. Fresh databases already have them from
	// CREATE TABLE, so "duplicate column" is expected. Any other error is fatal.
	for _, stmt := range []string{
		`ALTER TABLE barcodes ADD COLUMN sold_at DATETIME`,
		`ALTER TABLE barcodes ADD COLUMN sold_price REAL`,
	} {
		if _, err := r.DB.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
			return fmt.Errorf("migration %q failed: %w", stmt, err)
		}
	}

	// Indexes run after migrations because idx_barcodes_status_sold_at references sold_at.
	indexes := []string{
		`CREATE INDEX IF NOT EXISTS idx_barcodes_batch ON barcodes(batch_id);`,
		`CREATE INDEX IF NOT EXISTS idx_barcodes_product ON barcodes(product_id);`,
		`CREATE INDEX IF NOT EXISTS idx_barcodes_status ON barcodes(status);`,
		// Composite index for sales queries: WHERE status='SOLD' ORDER BY sold_at DESC
		`CREATE INDEX IF NOT EXISTS idx_barcodes_status_sold_at ON barcodes(status, sold_at);`,
		// Index for cart/staging queries filtering by checkout_session_id
		`CREATE INDEX IF NOT EXISTS idx_barcodes_session ON barcodes(checkout_session_id);`,
		// Indexes for multi-criteria search on products
		`CREATE INDEX IF NOT EXISTS idx_products_type ON products(product_type);`,
		`CREATE INDEX IF NOT EXISTS idx_products_brand ON products(brand);`,
		`CREATE INDEX IF NOT EXISTS idx_products_model ON products(model);`,
	}
	for _, q := range indexes {
		if _, err := r.DB.Exec(q); err != nil {
			return err
		}
	}

	return nil
}

func (r *Repository) CreateBarcodeBatch(ctx context.Context, batchID string, pType, brand, model string, pPrice, sPrice float64, barcodes []string) (*models.Product, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var productID string
	err = tx.QueryRowContext(ctx, "SELECT id FROM products WHERE product_type = ? COLLATE NOCASE AND brand = ? COLLATE NOCASE AND model = ? COLLATE NOCASE AND purchase_price = ? AND selling_price = ?", pType, brand, model, pPrice, sPrice).Scan(&productID)
	if err != nil {
		if err == sql.ErrNoRows {
			productID = uuid.New().String()
			_, err = tx.ExecContext(ctx, "INSERT INTO products (id, product_type, brand, model, purchase_price, selling_price) VALUES (?, ?, ?, ?, ?, ?)",
				productID, pType, brand, model, pPrice, sPrice)
			if err != nil {
				return nil, err
			}
		} else {
			return nil, err
		}
	}

	prod := &models.Product{ID: productID, ProductType: pType, Brand: brand, Model: model, PurchasePrice: pPrice, SellingPrice: sPrice}

	for _, b := range barcodes {
		_, err = tx.ExecContext(ctx, "INSERT INTO barcodes (serial, batch_id, product_id, status) VALUES (?, ?, ?, 'DRAFT')",
			b, batchID, productID)
		if err != nil {
			if strings.Contains(err.Error(), "UNIQUE constraint failed") {
				return nil, clientError{"Barcode generation clashed with an existing barcode. Please generate again.", ErrConflict}
			}
			return nil, err
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return prod, nil
}

func (r *Repository) CommitBatch(ctx context.Context, batchID string) (map[string]interface{}, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	// Verify batch existence with minimal column scan
	var dummy int
	err = tx.QueryRowContext(ctx, "SELECT 1 FROM barcodes WHERE batch_id = ? LIMIT 1", batchID).Scan(&dummy)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: batch %s", ErrNotFound, batchID)
		}
		return nil, err
	}

	res, err := tx.ExecContext(ctx, "UPDATE barcodes SET status = 'IN_STOCK' WHERE batch_id = ? AND status = 'DRAFT'", batchID)
	if err != nil {
		return nil, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return nil, err
	}
	if affected == 0 {
		return nil, fmt.Errorf("%w: batch %s already committed or has no drafts", ErrConflict, batchID)
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return map[string]interface{}{"status": "committed", "affected_units": affected}, nil
}

func (r *Repository) GetDraftBatches(ctx context.Context) ([]map[string]interface{}, error) {
	query := `
		SELECT b.batch_id, b.serial, p.product_type, p.brand, p.model, p.purchase_price, p.selling_price
		FROM barcodes b
		JOIN products p ON b.product_id = p.id
		WHERE b.status = 'DRAFT'
		ORDER BY p.created_at DESC, b.batch_id, b.created_at, b.serial
	`
	rows, err := r.DB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	type draftBatch struct {
		productType, brand, model string
		pPrice, sPrice            float64
		serials                   []string
	}
	batches := make(map[string]*draftBatch)
	var order []string
	for rows.Next() {
		var batchID, serial, productType, brand, model string
		var pPrice, sPrice float64
		if err := rows.Scan(&batchID, &serial, &productType, &brand, &model, &pPrice, &sPrice); err != nil {
			return nil, err
		}
		b, ok := batches[batchID]
		if !ok {
			b = &draftBatch{productType: productType, brand: brand, model: model, pPrice: pPrice, sPrice: sPrice}
			batches[batchID] = b
			order = append(order, batchID)
		}
		b.serials = append(b.serials, serial)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	drafts := make([]map[string]interface{}, 0, len(order))
	for _, batchID := range order {
		b := batches[batchID]
		drafts = append(drafts, map[string]interface{}{
			"batchId":       batchID,
			"productType":   b.productType,
			"brand":         b.brand,
			"model":         b.model,
			"purchasePrice": b.pPrice,
			"sellingPrice":  b.sPrice,
			"serials":       b.serials,
			"status":        "DRAFT",
		})
	}
	return drafts, nil
}

func (r *Repository) RevertBatch(ctx context.Context, batchID string) error {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Capture the product_id before deleting, so we can target orphan cleanup
	var productID string
	err = tx.QueryRowContext(ctx, "SELECT product_id FROM barcodes WHERE batch_id = ? AND status = 'DRAFT' LIMIT 1", batchID).Scan(&productID)
	if err != nil {
		if err == sql.ErrNoRows {
			return fmt.Errorf("%w: no draft records for batch %s", ErrNotFound, batchID)
		}
		return err
	}

	_, err = tx.ExecContext(ctx, "DELETE FROM barcodes WHERE batch_id = ? AND status = 'DRAFT'", batchID)
	if err != nil {
		return err
	}

	// Targeted orphan cleanup: only check the specific product that was affected
	var remaining int
	err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM barcodes WHERE product_id = ?", productID).Scan(&remaining)
	if err != nil {
		return err
	}
	if remaining == 0 {
		_, err = tx.ExecContext(ctx, "DELETE FROM products WHERE id = ?", productID)
		if err != nil {
			return err
		}
	}

	return tx.Commit()
}

// FilterExistingSerials returns the subset of serials that already exist in the database.
// Queries run in chunks of maxSQLVars so the parameter count stays bounded.
func (r *Repository) FilterExistingSerials(ctx context.Context, serials []string) (map[string]bool, error) {
	existing := make(map[string]bool)
	for start := 0; start < len(serials); start += maxSQLVars {
		end := min(start+maxSQLVars, len(serials))
		query := "SELECT serial FROM barcodes WHERE serial IN (" + sqlPlaceholders(end-start) + ")"
		rows, err := r.DB.QueryContext(ctx, query, toArgs(serials[start:end])...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				rows.Close()
				return nil, err
			}
			existing[s] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return nil, err
		}
		rows.Close()
	}
	return existing, nil
}

// sqlPlaceholders returns "?,?,..." with n placeholders.
func sqlPlaceholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// toArgs converts strings to the []interface{} form that database/sql expects.
func toArgs(values []string) []interface{} {
	args := make([]interface{}, len(values))
	for i, v := range values {
		args[i] = v
	}
	return args
}

// GetDashboardStats returns aggregate inventory statistics computed entirely in the DB,
// avoiding the need to fetch and iterate all products on the client.
func (r *Repository) GetDashboardStats(ctx context.Context) (map[string]interface{}, error) {
	query := `
		SELECT
			COUNT(DISTINCT p.id)                                          AS total_products,
			COALESCE(COUNT(b.serial), 0)                                  AS total_units,
			COALESCE(SUM(CASE WHEN b.status = 'IN_STOCK' THEN 1 ELSE 0 END), 0) AS available_units,
			COALESCE(SUM(CASE WHEN b.status = 'IN_STOCK' THEN p.selling_price ELSE 0 END), 0) AS total_value
		FROM products p
		LEFT JOIN barcodes b ON p.id = b.product_id
	`
	var totalProducts, totalUnits, availableUnits int64
	var totalValue float64
	err := r.DB.QueryRowContext(ctx, query).Scan(&totalProducts, &totalUnits, &availableUnits, &totalValue)
	if err != nil {
		return nil, err
	}
	return map[string]interface{}{
		"totalProducts":  totalProducts,
		"totalUnits":     totalUnits,
		"availableUnits": availableUnits,
		"totalValue":     totalValue,
	}, nil
}

func (r *Repository) GetProductsSummary(ctx context.Context, page, limit int, search string) ([]map[string]interface{}, error) {
	baseQuery := `
		SELECT p.id, p.product_type, p.brand, p.model, p.purchase_price, p.selling_price,
			COUNT(b.serial) as total_units,
			SUM(CASE WHEN b.status = 'IN_STOCK' THEN 1 ELSE 0 END) as available_units
		FROM products p
		LEFT JOIN barcodes b ON p.id = b.product_id
	`

	var args []interface{}

	if search != "" {
		// Escape LIKE metacharacters and the ESCAPE character itself so input matches literally
		escaped := strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_").Replace(search)
		baseQuery += ` WHERE (
			p.product_type LIKE ? ESCAPE '\' COLLATE NOCASE
			OR p.brand LIKE ? ESCAPE '\' COLLATE NOCASE
			OR p.model LIKE ? ESCAPE '\' COLLATE NOCASE
		)`
		wildcard := "%" + escaped + "%"
		args = append(args, wildcard, wildcard, wildcard)
	}

	baseQuery += " GROUP BY p.id ORDER BY p.created_at DESC, p.id LIMIT ? OFFSET ?"
	args = append(args, limit, (page-1)*limit)

	rows, err := r.DB.QueryContext(ctx, baseQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	results := make([]map[string]interface{}, 0, 16)
	for rows.Next() {
		var id, pType, brand, model string
		var pPrice, sPrice float64
		var total, avail sql.NullInt64
		if err := rows.Scan(&id, &pType, &brand, &model, &pPrice, &sPrice, &total, &avail); err != nil {
			return nil, err
		}
		results = append(results, map[string]interface{}{
			"id": id, "productType": pType, "brand": brand, "model": model,
			"purchasePrice": pPrice, "sellingPrice": sPrice,
			"totalUnits": int(total.Int64), "availableUnits": int(avail.Int64),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return results, nil
}

func (r *Repository) UpdateProduct(ctx context.Context, id, pType, brand, model string, purchasePrice, sellingPrice float64) error {
	// UNIQUE is case-sensitive, but CreateBarcodeBatch matches products case-insensitively.
	// Reject case-only variants here so both paths agree on what counts as the same product.
	var dupID string
	err := r.DB.QueryRowContext(ctx, `SELECT id FROM products WHERE id <> ? AND product_type = ? COLLATE NOCASE AND brand = ? COLLATE NOCASE AND model = ? COLLATE NOCASE AND purchase_price = ? AND selling_price = ? LIMIT 1`, id, pType, brand, model, purchasePrice, sellingPrice).Scan(&dupID)
	if err == nil {
		return fmt.Errorf("%w: product %s", ErrDuplicateProduct, id)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	query := `
		UPDATE products 
		SET product_type = ?, brand = ?, model = ?, purchase_price = ?, selling_price = ?
		WHERE id = ?
	`
	res, err := r.DB.ExecContext(ctx, query, pType, brand, model, purchasePrice, sellingPrice, id)
	if err != nil {
		if strings.Contains(err.Error(), "UNIQUE constraint failed") {
			return fmt.Errorf("%w: %v", ErrDuplicateProduct, err)
		}
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("%w: product %s", ErrNotFound, id)
	}
	return nil
}

// DeleteProduct removes a product and its DRAFT and IN_STOCK barcodes in one transaction.
// It refuses when any barcode is SOLD (sales history) or STAGED (in an active cart).
// Dependent rows are deleted explicitly rather than relying on ON DELETE CASCADE, which
// only applies on connections where PRAGMA foreign_keys was set.
func (r *Repository) DeleteProduct(ctx context.Context, id string) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var exists int64
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM products WHERE id = ?", id).Scan(&exists); err != nil {
		return 0, err
	}
	if exists == 0 {
		return 0, fmt.Errorf("%w: product %s", ErrNotFound, id)
	}

	var blocking int64
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM barcodes WHERE product_id = ? AND status IN ('SOLD', 'STAGED')", id).Scan(&blocking); err != nil {
		return 0, err
	}
	if blocking > 0 {
		return 0, fmt.Errorf("%w: %d sold or in-cart item(s) reference product %s", ErrProductHasActiveItems, blocking, id)
	}

	res, err := tx.ExecContext(ctx, "DELETE FROM barcodes WHERE product_id = ?", id)
	if err != nil {
		return 0, err
	}
	removed, err := res.RowsAffected()
	if err != nil {
		return 0, err
	}

	if _, err := tx.ExecContext(ctx, "DELETE FROM products WHERE id = ?", id); err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return removed, nil
}

func (r *Repository) SearchBarcode(ctx context.Context, barcode string) (map[string]interface{}, error) {
	query := `
		SELECT p.product_type, p.brand, p.model, p.purchase_price, p.selling_price, b.serial, b.status
		FROM barcodes b
		JOIN products p ON b.product_id = p.id
		WHERE b.serial = ?
	`
	var pType, brand, model, serial, status string
	var pPrice, sPrice float64
	err := r.DB.QueryRowContext(ctx, query, barcode).Scan(&pType, &brand, &model, &pPrice, &sPrice, &serial, &status)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: barcode %s", ErrNotFound, barcode)
		}
		return nil, err
	}
	return map[string]interface{}{
		"inventoryItemId": serial, "productType": pType, "brand": brand,
		"model": model, "purchasePrice": pPrice, "sellingPrice": sPrice,
		"barcodeValue": serial, "status": status,
	}, nil
}

func (r *Repository) StageItem(ctx context.Context, sessionID, barcode string) (models.CartItem, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return models.CartItem{}, err
	}
	defer tx.Rollback()

	var pType, pBrand, pModel, status, existingSession sql.NullString
	var pPrice, sPrice sql.NullFloat64
	query := `
		SELECT b.status, b.checkout_session_id, p.product_type, p.brand, p.model, p.purchase_price, p.selling_price
		FROM barcodes b
		JOIN products p ON b.product_id = p.id
		WHERE b.serial = ?
	`
	err = tx.QueryRowContext(ctx, query, barcode).Scan(&status, &existingSession, &pType, &pBrand, &pModel, &pPrice, &sPrice)
	if err != nil {
		if err == sql.ErrNoRows {
			return models.CartItem{}, clientError{"This barcode was not found in inventory.", ErrNotFound}
		}
		return models.CartItem{}, err
	}
	product := models.CartProduct{
		ProductType:   pType.String,
		Brand:         pBrand.String,
		Model:         pModel.String,
		PurchasePrice: pPrice.Float64,
		SellingPrice:  sPrice.Float64,
	}

	if status.String == "STAGED" {
		if existingSession.String == sessionID {
			return newCartItem(sessionID, barcode, product), nil
		}
		return models.CartItem{}, clientError{"This item is already in another cart.", ErrConflict}
	}
	if status.String != "IN_STOCK" {
		return models.CartItem{}, clientError{"This item is not available for sale.", ErrConflict}
	}

	res, err := tx.ExecContext(ctx, "UPDATE barcodes SET status = 'STAGED', checkout_session_id = ? WHERE serial = ? AND status = 'IN_STOCK'", sessionID, barcode)
	if err != nil {
		return models.CartItem{}, err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return models.CartItem{}, err
	}
	if affected == 0 {
		return models.CartItem{}, clientError{"This item was just updated by another sale. Please scan it again.", ErrConflict}
	}

	if err := tx.Commit(); err != nil {
		return models.CartItem{}, err
	}
	return newCartItem(sessionID, barcode, product), nil
}

// newCartItem builds the cart payload returned by the POS endpoints.
func newCartItem(sessionID, barcode string, product models.CartProduct) models.CartItem {
	return models.CartItem{
		SessionID:       sessionID,
		CartItemID:      barcode,
		InventoryItemID: barcode,
		Barcode:         barcode,
		Status:          "STAGED",
		Product:         product,
	}
}

func (r *Repository) GetStagedItems(ctx context.Context, sessionID string) ([]models.CartItem, error) {
	query := `
		SELECT b.serial, p.product_type, p.brand, p.model, p.purchase_price, p.selling_price
		FROM barcodes b
		JOIN products p ON b.product_id = p.id
		WHERE b.checkout_session_id = ? AND b.status = 'STAGED'
	`
	rows, err := r.DB.QueryContext(ctx, query, sessionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]models.CartItem, 0)
	for rows.Next() {
		var barcode, pType, pBrand, pModel sql.NullString
		var pPrice, sPrice sql.NullFloat64
		if err := rows.Scan(&barcode, &pType, &pBrand, &pModel, &pPrice, &sPrice); err != nil {
			return nil, err
		}
		product := models.CartProduct{
			ProductType:   pType.String,
			Brand:         pBrand.String,
			Model:         pModel.String,
			PurchasePrice: pPrice.Float64,
			SellingPrice:  sPrice.Float64,
		}
		items = append(items, newCartItem(sessionID, barcode.String, product))
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

func (r *Repository) UnstageItem(ctx context.Context, sessionID, barcode string) error {
	res, err := r.DB.ExecContext(ctx, "UPDATE barcodes SET status = 'IN_STOCK', checkout_session_id = NULL WHERE serial = ? AND checkout_session_id = ? AND status = 'STAGED'", barcode, sessionID)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return fmt.Errorf("%w: barcode %s not in session cart", ErrNotFound, barcode)
	}
	return nil
}

// ReleaseStagedItem returns a STAGED item to IN_STOCK whichever cart holds it, so any staff
// member can take an item out of a cart that is not open in their own browser.
func (r *Repository) ReleaseStagedItem(ctx context.Context, serial string) error {
	res, err := r.DB.ExecContext(ctx, "UPDATE barcodes SET status = 'IN_STOCK', checkout_session_id = NULL WHERE serial = ? AND status = 'STAGED'", serial)
	if err != nil {
		return err
	}
	rows, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if rows == 0 {
		return clientError{"This item is not in any cart.", ErrNotFound}
	}
	return nil
}

// CompleteCheckout sells every STAGED item in the session. The amount paid is cartTotal -
// totalDiscount rounded to the nearest rupee. The difference is allocated in whole cents,
// proportional to each item's price using cumulative totals. The last item's share is whatever
// remains, so the sold prices sum exactly to the amount paid and no item can go below zero.
func (r *Repository) CompleteCheckout(ctx context.Context, sessionID string, totalDiscount float64) (map[string]interface{}, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	rows, err := tx.QueryContext(ctx, "SELECT b.serial, p.selling_price FROM barcodes b JOIN products p ON b.product_id = p.id WHERE b.checkout_session_id = ? AND b.status = 'STAGED'", sessionID)
	if err != nil {
		return nil, err
	}

	type cartItem struct {
		serial     string
		priceCents int64
	}
	var items []cartItem
	var cartCents int64

	for rows.Next() {
		var serial string
		var price float64
		if err := rows.Scan(&serial, &price); err != nil {
			rows.Close()
			return nil, err
		}
		cents := toCents(price)
		items = append(items, cartItem{serial: serial, priceCents: cents})
		cartCents += cents
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	if len(items) == 0 {
		return nil, ErrEmptyCart
	}

	discountCents := toCents(totalDiscount)
	if discountCents < 0 || discountCents > cartCents {
		return nil, ErrInvalidDiscount
	}
	// The round-off is folded into the same allocation as the discount, so a rounded-up
	// amount raises the sold prices and a rounded-down amount lowers them.
	payableCents := roundToRupee(cartCents - discountCents)
	reductionCents := cartCents - payableCents

	var cumulativeCents, allocatedCents int64
	for _, item := range items {
		cumulativeCents += item.priceCents
		var targetCents int64
		if cartCents > 0 {
			targetCents = reductionCents * cumulativeCents / cartCents
		}
		itemDiscount := targetCents - allocatedCents
		allocatedCents = targetCents
		soldPrice := float64(item.priceCents-itemDiscount) / 100

		res, err := tx.ExecContext(ctx, "UPDATE barcodes SET status = 'SOLD', sold_at = CURRENT_TIMESTAMP, sold_price = ? WHERE serial = ? AND status = 'STAGED'", soldPrice, item.serial)
		if err != nil {
			return nil, err
		}
		affected, err := res.RowsAffected()
		if err != nil {
			return nil, err
		}
		if affected == 0 {
			return nil, clientError{"Some items were removed from the cart during checkout. Please refresh the cart and try again.", ErrConflict}
		}
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	// receiptPrintJobId is a placeholder kept so the response shape does not change. No print job is created.
	return map[string]interface{}{"orderId": sessionID, "invoiceNumber": sessionID, "status": "COMPLETED", "inventoryItemsSold": len(items), "receiptPrintJobId": "receipt-print-job-id"}, nil
}

// toCents converts a currency amount to whole cents, rounding to the nearest cent.
func toCents(amount float64) int64 {
	return int64(math.Round(amount * 100))
}

// roundToRupee rounds a non-negative amount in cents to the nearest whole rupee. Exactly 50 paise
// rounds up.
func roundToRupee(cents int64) int64 {
	return (cents + 50) / 100 * 100
}

// soldRecordsSelect lists SOLD barcodes with their products. Serial is the last sort key,
// so the order is total and pages do not skip or repeat rows.
const soldRecordsSelect = `
	SELECT b.serial, b.batch_id, b.status, b.checkout_session_id,
		COALESCE(b.sold_at, b.created_at), COALESCE(b.sold_price, p.selling_price),
		p.product_type, p.brand, p.model, p.purchase_price, p.selling_price
	FROM barcodes b
	JOIN products p ON b.product_id = p.id
	WHERE b.status = 'SOLD'
	ORDER BY b.sold_at DESC, b.created_at DESC, b.serial
`

// ListSoldRecords returns one page of sales. The limit is clamped to [1, MaxPageSize] here,
// because SQLite treats a negative LIMIT as no limit.
func (r *Repository) ListSoldRecords(ctx context.Context, limit, offset int) ([]models.SaleRecord, error) {
	limit = min(max(limit, 1), MaxPageSize)
	offset = max(offset, 0)
	rows, err := r.DB.QueryContext(ctx, soldRecordsSelect+" LIMIT ? OFFSET ?", limit, offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSaleRecords(rows)
}

// ListAllSoldRecords returns every sale. It is read-only; nothing is deleted.
func (r *Repository) ListAllSoldRecords(ctx context.Context) ([]models.SaleRecord, error) {
	rows, err := r.DB.QueryContext(ctx, soldRecordsSelect)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	return scanSaleRecords(rows)
}

// PurgeSoldSerials permanently deletes the given serials, but only rows that are still SOLD.
// It runs after the client confirms the export, so it removes only what was delivered.
// Products that the purge leaves with no barcodes are removed too; products that still
// hold units are kept. Returns the number of barcode rows deleted.
func (r *Repository) PurgeSoldSerials(ctx context.Context, serials []string) (int64, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	var deleted int64
	touched := make(map[string]bool)
	for start := 0; start < len(serials); start += maxSQLVars {
		end := min(start+maxSQLVars, len(serials))
		where := "status = 'SOLD' AND serial IN (" + sqlPlaceholders(end-start) + ")"
		args := toArgs(serials[start:end])

		// Record the owning products before their sold rows are removed
		rows, err := tx.QueryContext(ctx, "SELECT DISTINCT product_id FROM barcodes WHERE "+where, args...)
		if err != nil {
			return 0, err
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return 0, err
			}
			touched[id] = true
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return 0, err
		}
		rows.Close()

		res, err := tx.ExecContext(ctx, "DELETE FROM barcodes WHERE "+where, args...)
		if err != nil {
			return 0, err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return 0, err
		}
		deleted += n
	}

	for id := range touched {
		if _, err := tx.ExecContext(ctx, "DELETE FROM products WHERE id = ? AND NOT EXISTS (SELECT 1 FROM barcodes WHERE product_id = ?)", id, id); err != nil {
			return 0, err
		}
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return deleted, nil
}

// scanSaleRecords reads rows produced by soldRecordsSelect and closes nothing itself.
func scanSaleRecords(rows *sql.Rows) ([]models.SaleRecord, error) {
	records := make([]models.SaleRecord, 0)
	for rows.Next() {
		var rec models.SaleRecord
		var sessionID sql.NullString
		if err := rows.Scan(&rec.Serial, &rec.BatchID, &rec.Status, &sessionID, &rec.SoldAt, &rec.SoldPrice, &rec.ProductType, &rec.Brand, &rec.Model, &rec.PurchasePrice, &rec.SellingPrice); err != nil {
			return nil, err
		}
		rec.SessionID = sessionID.String
		records = append(records, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return records, nil
}

// GetProductItems returns all barcode items for a given product, ordered by created_at ASC (FIFO).
// Filtering and sorting happen entirely at the database level.
func (r *Repository) GetProductItems(ctx context.Context, productID string) ([]map[string]interface{}, error) {
	// First verify the product exists and get its metadata
	var pType, brand, model string
	var pPrice, sPrice float64
	err := r.DB.QueryRowContext(ctx, "SELECT product_type, brand, model, purchase_price, selling_price FROM products WHERE id = ?", productID).
		Scan(&pType, &brand, &model, &pPrice, &sPrice)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: product %s", ErrNotFound, productID)
		}
		return nil, err
	}

	query := `
		SELECT b.serial, b.batch_id, b.status, b.checkout_session_id, b.created_at
		FROM barcodes b
		WHERE b.product_id = ?
		ORDER BY b.created_at ASC
	`
	rows, err := r.DB.QueryContext(ctx, query, productID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]map[string]interface{}, 0)
	for rows.Next() {
		var serial, batchID, status, createdAt string
		var sessionID sql.NullString
		if err := rows.Scan(&serial, &batchID, &status, &sessionID, &createdAt); err != nil {
			return nil, err
		}
		item := map[string]interface{}{
			"serial":        serial,
			"batchId":       batchID,
			"status":        status,
			"createdAt":     createdAt,
			"productType":   pType,
			"brand":         brand,
			"model":         model,
			"purchasePrice": pPrice,
			"sellingPrice":  sPrice,
		}
		if sessionID.Valid {
			item["checkoutSessionId"] = sessionID.String
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return items, nil
}

// DeleteBarcode removes a single barcode item. Only IN_STOCK or DRAFT items can be deleted.
// Returns the product_id so the caller can clean up orphaned products if needed.
func (r *Repository) DeleteBarcode(ctx context.Context, serial string) (string, error) {
	tx, err := r.DB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	// Get current status and product_id
	var status, productID string
	err = tx.QueryRowContext(ctx, "SELECT status, product_id FROM barcodes WHERE serial = ?", serial).Scan(&status, &productID)
	if err != nil {
		if err == sql.ErrNoRows {
			return "", fmt.Errorf("%w: barcode %s", ErrNotFound, serial)
		}
		return "", err
	}

	// Only allow deletion of IN_STOCK or DRAFT items
	if status != "IN_STOCK" && status != "DRAFT" {
		return "", clientError{"Only items in stock can be deleted. This item is in a cart or has already been sold.", ErrConflict}
	}

	_, err = tx.ExecContext(ctx, "DELETE FROM barcodes WHERE serial = ?", serial)
	if err != nil {
		return "", err
	}

	// Targeted orphan cleanup: delete product if no more barcodes reference it
	var remaining int
	err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM barcodes WHERE product_id = ?", productID).Scan(&remaining)
	if err != nil {
		return "", err
	}
	if remaining == 0 {
		_, err = tx.ExecContext(ctx, "DELETE FROM products WHERE id = ?", productID)
		if err != nil {
			return "", err
		}
	}

	if err := tx.Commit(); err != nil {
		return "", err
	}
	return productID, nil
}
