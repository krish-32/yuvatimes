# Code Review: `backend/internal/repository/sqlite.go`

**Scope:** Full review of the repository layer, with the calling handlers checked where they affect behavior.
**Reviewed at:** HEAD `25a64c3` (working tree clean).
**Verification:** Items marked _verified_ were reproduced with the `sqlite3` CLI. Items marked _unverified_ need a test against Turso or a live environment.

---

## 🔴 Critical Issues

### C1. Sales are purged before the CSV is delivered (data loss)

**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L687-L745) (`ExportAndPurgeSales`), [handlers.go](backend/internal/handlers/handlers.go) (`ExportSales`)

The transaction reads all SOLD rows, runs `DELETE FROM barcodes WHERE status = 'SOLD'`, and commits. The handler writes the CSV only after the commit. If the download fails (network drop, browser closed, timeout), the records are already gone and cannot be recovered.

There is also a scoping problem. The DELETE is not limited to the rows that were read. Any SOLD row inserted between the SELECT and the DELETE is purged without being exported. Under Turso this depends on isolation behavior that I have not verified.

**Suggestion:** Separate export from purge. Export should not delete. Purge should run only after the client confirms receipt, and it should delete only the serials that were exported:

```go
// Export: read only, no DELETE.
// Purge: called after the client confirms the download.
func (r *Repository) PurgeSoldSerials(ctx context.Context, serials []string) (int64, error) {
	// Build "?,?,?" placeholders for serials, then:
	// DELETE FROM barcodes WHERE status = 'SOLD' AND serial IN (...)
	// Return the rows-affected count.
}
```

**Why:** A purge tied to a single HTTP response that streams a file cannot be made safe. The confirmation step has to be a separate request.

---

### C2. Deleting a product destroys sales history and in-progress carts

**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L412-L440) (`DeleteProduct`)

`DELETE FROM products` cascades to every linked barcode, whatever its status. That includes SOLD items (sales history, and the export total) and STAGED items (items in a customer's active cart). The handler does not guard against this.

**Suggestion:** Refuse the delete when any linked barcode is SOLD or STAGED, and return 409 Conflict:

```go
var blocking int64
err = tx.QueryRowContext(ctx,
	"SELECT COUNT(*) FROM barcodes WHERE product_id = ? AND status IN ('SOLD', 'STAGED')", id,
).Scan(&blocking)
if err != nil {
	return 0, err
}
if blocking > 0 {
	return 0, ErrProductHasActiveItems // map to 409 in the handler
}
```

Combine this with C4 so that remaining DRAFT and IN_STOCK rows are deleted explicitly.

---

### C3. `CompleteCheckout` does not check `rows.Err()`

**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L595-L603)

The read loop has no `rows.Err()` check. If iteration stops early (connection error, cancelled context), the function continues with a partial cart. `cartTotal` is then too low, so each item's discount share is wrong, and the checkout completes with the partial set. The `rows.Err()` fixes in commit `25a64c3` did not cover this loop. I missed it in that commit.

**Fix:**

```go
for rows.Next() {
	var item cartItem
	if err := rows.Scan(&item.serial, &item.sellingPrice); err != nil {
		rows.Close()
		return nil, err
	}
	items = append(items, item)
	cartTotal += item.sellingPrice
}
if err := rows.Err(); err != nil {
	rows.Close()
	return nil, err
}
rows.Close()
```

---

### C4. `PRAGMA foreign_keys = ON` may apply to only one pooled connection

**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L38) (`SetMaxOpenConns(5)` for Turso), [sqlite.go](backend/internal/repository/sqlite.go#L52) (PRAGMA)

`PRAGMA foreign_keys` is per connection. It runs once through `db.Exec`, which uses whichever pooled connection is free. The other connections in a pool of 5 keep foreign keys off. Then `ON DELETE CASCADE` may not run, and the FK constraints may not be enforced, depending on which connection handles the query. The comment on `DeleteProduct` assumes cascades work.

_Unverified:_ whether libsql's Turso driver keeps session state across requests. Test this before deciding on a fix.

**Suggestion:** Do not rely on cascades. Delete dependent rows explicitly in the same transaction:

```go
if _, err := tx.ExecContext(ctx, "DELETE FROM barcodes WHERE product_id = ?", id); err != nil {
	return 0, err
}
if _, err := tx.ExecContext(ctx, "DELETE FROM products WHERE id = ?", id); err != nil {
	return 0, err
}
```

This is correct whether or not cascades are active.

---

### C5. Migration order breaks existing databases

**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L91) (index creation), [sqlite.go](backend/internal/repository/sqlite.go#L106-L107) (`ALTER TABLE`)

`idx_barcodes_status_sold_at` is created before the `ALTER TABLE` statements that add `sold_at`. The ALTER errors are discarded with `_, _ =`. On a legacy database without `sold_at`, startup fails.

_Verified:_ running `CREATE INDEX ... ON barcodes(status, sold_at)` against a table without `sold_at` fails with `no such column: sold_at`. Because the index runs first, `initSchema` returns an error before the migration can run.

**Fix:** Run the ALTERs first and handle the duplicate-column case explicitly:

```go
for _, stmt := range []string{
	`ALTER TABLE barcodes ADD COLUMN sold_at DATETIME`,
	`ALTER TABLE barcodes ADD COLUMN sold_price REAL`,
} {
	if _, err := r.DB.Exec(stmt); err != nil && !strings.Contains(err.Error(), "duplicate column name") {
		return err
	}
}
// ...then create indexes
```

---

### C6. Discount can exceed the cart total, producing negative sale prices

**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L609-L613) (discount allocation), [handlers.go](backend/internal/handlers/handlers.go) (`CompleteCheckout` handler, negative check only)

Each item's sold price is `s - (s / cartTotal) * discount`. If `discount > cartTotal`, every sold price goes negative. The handler rejects only negative discounts. The discounted prices are also stored unrounded as `float64`, so the sum can drift from `cartTotal - discount` by fractions of a cent.

**Fix:** Reject the request in the repository, where `cartTotal` is known, and round the allocations:

```go
if totalDiscount > cartTotal {
	return nil, fmt.Errorf("discount exceeds cart total")
}
// After computing soldPrice:
soldPrice = math.Round(soldPrice*100) / 100
```

Map the "exceeds" error to 422 in the handler. Assign any rounding remainder to the last item so the totals reconcile. Long-term, store money as integer minor units (cents).

---

## 🟡 Suggestions

### High

**S1. `UpdateProduct` returns a raw SQL error on a duplicate product**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L389-L405), handler `UpdateProduct`

Changing a product's details to match an existing combination hits the UNIQUE constraint. The handler returns the raw SQLite message as a 500.

_Verified:_ the UPDATE fails with `UNIQUE constraint failed: products.product_type, products.brand, products.model, products.purchase_price, products.selling_price`.

**Suggestion:** Map the constraint error to a conflict:

```go
if err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed") {
	return ErrProductExists
}
```

Return 409 from the handler.

---

**S2. Error responses leak internals, and error mapping relies on string matching**
**Where:** handlers.go lines 109, 131-134, 160 and the `DeleteProduct`, `UpdateProduct`, and `CompleteCheckout` handlers

Several handlers return `err.Error()` to the client, which exposes SQL text and schema details. Status codes are chosen with `strings.Contains(err.Error(), "not found")` and similar checks. A reworded error silently changes the HTTP status.

**Suggestion:** Define sentinel errors in the repository (`ErrNotFound`, `ErrConflict`, `ErrEmptyCart`, `ErrInvalidDiscount`) and use `errors.Is` in the handlers. Log the real error server-side and return a fixed message to the client.

---

### Medium

**S3. Sales pagination has no unique tiebreaker**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L633-L660) (`GetSalesRecords`), [sqlite.go](backend/internal/repository/sqlite.go#L687) (`ExportAndPurgeSales` ORDER BY)

`ORDER BY b.sold_at DESC, b.created_at DESC` is not a total order. `CURRENT_TIMESTAMP` has one-second resolution, and rows created in the same batch share `created_at`. Rows with equal keys can come back in different order between pages, so some rows are duplicated and others are skipped.

**Fix:** Add `, b.serial` as the final sort key in both queries.

---

**S4. Money is stored and calculated as `float64`**
**Where:** throughout, especially [sqlite.go](backend/internal/repository/sqlite.go#L609-L613) and the price columns

Float arithmetic accumulates error in totals and discounts. See C6. The longer-term fix is integer cents in both the schema and the Go types.

---

**S5. Connection string embeds the auth token without escaping**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L31)

`fmt.Sprintf("%s?authToken=%s", ...)` breaks if the token contains `&`, `#`, or `%`. Build the query with `url.Values` and `Encode()`. Also make sure connection errors that might include the DSN are logged, not returned to clients.

---

**S6. Repository returns untyped maps with duplicated payload shapes**
**Where:** `StageItem` (L468-L513), `GetStagedItems` (L516), `CompleteCheckout` (L630), `SearchBarcode` (L445), and others

The same cart-item shape is built by hand in several places, and nothing checks that the keys match. Use typed structs (for example, in `models`) and one mapper per shape. This also removes the `interface{}` type assertions that the handlers depend on.

---

**S7. Search cannot find terms that end in a backslash**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L350) (`GetProductsSummary`)

The escape replacer handles `%` and `_` but not `\`. With `ESCAPE '\'`, a trailing backslash in the pattern has nothing to escape.

_Verified:_ `SELECT 'a\' LIKE 'a\' ESCAPE '\'` returns 0, so a search for a term ending in `\` silently returns no rows.

**Fix:** Add the backslash to the replacer: `strings.NewReplacer("\\", "\\\\", "%", "\\%", "_", "\\_")`. `strings.NewReplacer` makes a single pass, so the order of the pairs does not matter.

---

**S8. `GetSales` has no upper bound on `limit`**
**Where:** handler `GetSales`

`limit <= 0` is clamped to 50, but there is no maximum. `?limit=1000000` loads the entire sales table into one response. `GetProducts` already caps at 100. Apply a similar cap here. This changes API behavior for large requests, so confirm the frontend never requests more than its current page size.

---

**S9. Testing gap**
There are no repository tests. The migration bug (C5), the rows.Err gap (C3), and the discount edge case (C6) would each have been caught by a small test suite using an in-memory SQLite database. I used a throwaway smoke test to check these locally. Turning it into committed tests is the most valuable follow-up.

---

### Low

**S10. Negative `LIMIT` returns every row**
_Verified:_ in SQLite, a negative LIMIT means no limit. `GetSalesRecords` passes its `limit` straight through. The handler currently prevents negative values, but the repository should not depend on that. Clamp it there too.

**S11. `RowsAffected` errors are ignored**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L174), [sqlite.go](backend/internal/repository/sqlite.go#L505), [sqlite.go](backend/internal/repository/sqlite.go#L619)

`affected, _ := res.RowsAffected()` drops the error. Check it the same way `UpdateProduct` does.

**S12. Hardcoded receipt job ID**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L630)

`"receipt-print-job-id"` is a placeholder. It looks like a real job reference to the client. Remove it or document that it is a placeholder.

**S13. `invoiceNumber` equals the session ID**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L630)

`invoiceNumber` and `orderId` are both set to `sessionID`. If invoice numbers are meant to be sequential, this is wrong.

**S14. Case-insensitive lookup without a matching index or constraint**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L120)

The product lookup uses `COLLATE NOCASE`, but the UNIQUE constraint is case-sensitive, and there is no NOCASE index. Two requests that differ only in case can create near-duplicate products. Normalize case in the application or add a NOCASE unique index.

**S15. `GROUP_CONCAT` serial lists**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L187) (`GetDraftBatches`)

Serials are joined with commas and split later. The order is not guaranteed, and a serial containing a comma would break the split. Return rows and group them in Go, or add `ORDER BY` inside `GROUP_CONCAT`.

**S16. Misleading `DeleteProduct` comment**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L409-L411)

The comment says the function "re-enable[s] foreign_keys", but it does not. Update it once C4 is resolved.

**S17. `status` is unconstrained text**
The `status` column accepts any string. A `CHECK (status IN ('DRAFT', 'IN_STOCK', 'STAGED', 'SOLD'))` constraint would catch typos. SQLite requires a table rebuild to add a CHECK, so plan this with the C5 migration.

**S18. `FilterExistingSerials` builds an unbounded `IN` list**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L280)

The caller caps the input at 500, which keeps this under SQLite's variable limit today. Add a guard in the repository or chunk the query, so the limit does not depend on the caller.

**S19. `CheckSerialExists` appears unused**
**Where:** [sqlite.go](backend/internal/repository/sqlite.go#L266)

Search for usages before removing it. If nothing calls it, delete it.

**S20. Formatting**
`gofmt -l` flags `sqlite.go`. The problem predates my commit: `HEAD~2` is flagged too. Fix it in a separate formatting-only commit (`gofmt -w`), so the diff stays reviewable.

---

## ✅ Good Practices

- **Parameterized queries throughout.** The only dynamic SQL is placeholder generation in `FilterExistingSerials`, and the rest of the SQL is fixed text.
- **Transactions with deferred rollback.** Multi-step writes (`CreateBarcodeBatch`, `RevertBatch`, `DeleteProduct`, `ExportAndPurgeSales`, `CompleteCheckout`) use `defer tx.Rollback()`.
- **Conditional updates with `RowsAffected` checks.** `StageItem`, `CompleteCheckout`, and `CommitBatch` only update rows that are still in the expected state, and they report a conflict when nothing changed.
- **Aggregation in the database.** `GetDashboardStats` and `GetProductsSummary` compute counts with SQL instead of loading rows into Go.
- **LIKE wildcard escaping.** `%` and `_` in user search input are escaped (S7 covers the remaining gap).
- **Batched serial lookup.** `FilterExistingSerials` uses one `IN` query instead of one query per serial.
- **Indexes for hot paths.** Indexes on `status`, `product_id`, `batch_id`, `checkout_session_id`, and the composite `(status, sold_at)` match the main queries.
- **`rows.Err()` checks.** Most read paths check `rows.Err()` after iteration, from commit `25a64c3`. C3 is the remaining gap.
- **Normalized empty results.** Nil slices become empty slices before JSON encoding, so clients receive `[]` and not `null`.
- **Cascade rules declared in the schema.** The foreign keys express the intended relationships, even though C4 questions whether they are enforced.

---

## Suggested Order of Work

1. **C3 and C6** (checkout correctness): small, local changes.
2. **C5** (migration): blocks startup on legacy databases. Fix before the next deploy.
3. **C2 and C4** (product deletion): add the guard and explicit deletes together.
4. **C1** (export purge): needs a two-step API change and a frontend update, so plan it as a separate piece of work.
5. **S1, S2, S3, S7, S8** (error handling, pagination, search, limits).
6. **S9** (tests), then the remaining low-priority items.

## Not Verified

- **Turso foreign key behavior (C4):** Whether a pooled libsql connection keeps `PRAGMA foreign_keys` between requests.
- **Export race (C1):** Whether a SOLD row can be inserted between the SELECT and the DELETE under Turso's isolation level.
- **Local startup:** Earlier, starting against a local `file:` database failed with `no sqlite driver present`. That is a separate problem from the migration bug, and I did not investigate it further.
