package models

type Product struct {
	ID            string  `json:"id"`
	ProductType   string  `json:"productType"`
	Brand         string  `json:"brand"`
	Model         string  `json:"model"`
	PurchasePrice float64 `json:"purchasePrice"`
	SellingPrice  float64 `json:"sellingPrice"`
}

type Barcode struct {
	Serial    string `json:"serial"`
	BatchID   string `json:"batchId"`
	ProductID string `json:"productId"`
	Status    string `json:"status"`
}

// SaleRecord is one SOLD barcode joined with its product.
type SaleRecord struct {
	Serial        string  `json:"serial"`
	BatchID       string  `json:"batchId"`
	Status        string  `json:"status"`
	SessionID     string  `json:"sessionId"`
	SoldAt        string  `json:"soldAt"`
	SoldPrice     float64 `json:"soldPrice"`
	ProductType   string  `json:"productType"`
	Brand         string  `json:"brand"`
	Model         string  `json:"model"`
	PurchasePrice float64 `json:"purchasePrice"`
	SellingPrice  float64 `json:"sellingPrice"`
}

// CartProduct is the product snapshot attached to a cart item.
type CartProduct struct {
	ProductType   string  `json:"productType"`
	Brand         string  `json:"brand"`
	Model         string  `json:"model"`
	PurchasePrice float64 `json:"purchasePrice"`
	SellingPrice  float64 `json:"sellingPrice"`
}

// CartItem is a STAGED barcode in a checkout session.
type CartItem struct {
	SessionID       string      `json:"sessionId"`
	CartItemID      string      `json:"cartItemId"`
	InventoryItemID string      `json:"inventoryItemId"`
	Barcode         string      `json:"barcode"`
	Status          string      `json:"status"`
	Product         CartProduct `json:"product"`
}

type APIResponse struct {
	Status  string      `json:"status"`
	Message string      `json:"message,omitempty"`
	Data    interface{} `json:"data,omitempty"`
}
