package domain

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"github.com/shopspring/decimal"
)

// AuthContext holds the authenticated user's identity, permissions, and branch isolation scope.
type AuthContext struct {
	UserID            uuid.UUID
	OrganizationID    uuid.UUID
	Email             string
	FullName          string
	AllBranchesAccess bool
	AllowedBranchIDs  []uuid.UUID
	AllowedBranchMap  map[uuid.UUID]bool
	Permissions       map[string]bool
	Roles             []string
	CorrelationID     string
	IPAddress         string
}

func (a *AuthContext) HasPermission(code string) bool {
	if a == nil {
		return false
	}
	return a.Permissions[code]
}

func (a *AuthContext) CanAccessBranch(branchID uuid.UUID) bool {
	if a == nil {
		return false
	}
	if a.AllBranchesAccess {
		return true
	}
	return a.AllowedBranchMap[branchID]
}

type PaginationParams struct {
	Page     int
	PageSize int
	Search   string
	SortBy   string
	SortDir  string
}

func (p *PaginationParams) Normalize() {
	if p.Page < 1 {
		p.Page = 1
	}
	if p.PageSize < 1 {
		p.PageSize = 20
	}
	if p.PageSize > 200 {
		p.PageSize = 200
	}
	if p.SortDir != "asc" && p.SortDir != "desc" {
		p.SortDir = "desc"
	}
}

func (p PaginationParams) Offset() int {
	return (p.Page - 1) * p.PageSize
}

type PageResult[T any] struct {
	Items      []T   `json:"items"`
	Total      int64 `json:"total"`
	Page       int   `json:"page"`
	PageSize   int   `json:"page_size"`
	TotalPages int64 `json:"total_pages"`
}

func NewPageResult[T any](items []T, total int64, page, pageSize int) PageResult[T] {
	if items == nil {
		items = []T{}
	}
	totalPages := (total + int64(pageSize) - 1) / int64(pageSize)
	if totalPages < 1 && total > 0 {
		totalPages = 1
	}
	return PageResult[T]{
		Items:      items,
		Total:      total,
		Page:       page,
		PageSize:   pageSize,
		TotalPages: totalPages,
	}
}

// Organization & Locations

type Organization struct {
	ID           uuid.UUID       `json:"id"`
	Name         string          `json:"name"`
	LegalName    string          `json:"legal_name"`
	TaxID        string          `json:"tax_id"`
	BaseCurrency string          `json:"base_currency"`
	Timezone     string          `json:"timezone"`
	Email        string          `json:"email"`
	Phone        string          `json:"phone"`
	Address      string          `json:"address"`
	Settings     json.RawMessage `json:"settings"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type Branch struct {
	ID                 uuid.UUID       `json:"id"`
	OrganizationID     uuid.UUID       `json:"organization_id"`
	Code               string          `json:"code"`
	Name               string          `json:"name"`
	Address            string          `json:"address"`
	City               string          `json:"city"`
	State              string          `json:"state"`
	Country            string          `json:"country"`
	PostalCode         string          `json:"postal_code"`
	Phone              string          `json:"phone"`
	Email              string          `json:"email"`
	ManagerName        string          `json:"manager_name"`
	DefaultWarehouseID *uuid.UUID      `json:"default_warehouse_id"`
	Settings           json.RawMessage `json:"settings"`
	IsActive           bool            `json:"is_active"`
	CreatedAt          time.Time       `json:"created_at"`
	UpdatedAt          time.Time       `json:"updated_at"`
}

type BranchOverview struct {
	Branch             Branch          `json:"branch"`
	WarehouseCount     int             `json:"warehouse_count"`
	SKUCount           int             `json:"sku_count"`
	TotalOnHandUnits   decimal.Decimal `json:"total_on_hand_units"`
	TotalAvailable     decimal.Decimal `json:"total_available_units"`
	StockValue         decimal.Decimal `json:"stock_value"`
	IncomingUnits      decimal.Decimal `json:"incoming_units"`
	InTransitInUnits   decimal.Decimal `json:"in_transit_in_units"`
	OutgoingTransfers  int             `json:"outgoing_transfers"`
	LowStockProducts   int             `json:"low_stock_products"`
}

type Warehouse struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	BranchID       uuid.UUID `json:"branch_id"`
	BranchName     string    `json:"branch_name,omitempty"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	WarehouseType  string    `json:"warehouse_type"`
	Address        string    `json:"address"`
	IsDefault      bool      `json:"is_default"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type StorageLocation struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	BranchID       uuid.UUID `json:"branch_id"`
	WarehouseID    uuid.UUID `json:"warehouse_id"`
	WarehouseName  string    `json:"warehouse_name,omitempty"`
	BranchName     string    `json:"branch_name,omitempty"`
	Code           string    `json:"code"`
	Name           string    `json:"name"`
	Aisle          string    `json:"aisle"`
	Rack           string    `json:"rack"`
	Bin            string    `json:"bin"`
	LocationType   string    `json:"location_type"`
	IsActive       bool      `json:"is_active"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

// Users & RBAC

type Role struct {
	ID             uuid.UUID `json:"id"`
	OrganizationID uuid.UUID `json:"organization_id"`
	Slug           string    `json:"slug"`
	Name           string    `json:"name"`
	Description    string    `json:"description"`
	IsSystem       bool      `json:"is_system"`
	Permissions    []string  `json:"permissions"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type Permission struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Resource    string    `json:"resource"`
	Action      string    `json:"action"`
	Description string    `json:"description"`
}

type User struct {
	ID                uuid.UUID   `json:"id"`
	OrganizationID    uuid.UUID   `json:"organization_id"`
	Email             string      `json:"email"`
	FullName          string      `json:"full_name"`
	Phone             string      `json:"phone"`
	JobTitle          string      `json:"job_title"`
	AllBranchesAccess bool        `json:"all_branches_access"`
	IsActive          bool        `json:"is_active"`
	LastLoginAt       *time.Time  `json:"last_login_at"`
	Roles             []RoleBrief `json:"roles"`
	BranchIDs         []uuid.UUID `json:"branch_ids"`
	Permissions       []string    `json:"permissions,omitempty"`
	CreatedAt         time.Time   `json:"created_at"`
	UpdatedAt         time.Time   `json:"updated_at"`
}

type RoleBrief struct {
	ID   uuid.UUID `json:"id"`
	Slug string    `json:"slug"`
	Name string    `json:"name"`
}

// Catalog

type ProductCategory struct {
	ID             uuid.UUID  `json:"id"`
	OrganizationID uuid.UUID  `json:"organization_id"`
	ParentID       *uuid.UUID `json:"parent_id"`
	ParentName     string     `json:"parent_name,omitempty"`
	Code           string     `json:"code"`
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	IsActive       bool       `json:"is_active"`
	CreatedAt      time.Time  `json:"created_at"`
	UpdatedAt      time.Time  `json:"updated_at"`
}

type ProductUnit struct {
	ID              uuid.UUID `json:"id"`
	OrganizationID  uuid.UUID `json:"organization_id"`
	Code            string    `json:"code"`
	Name            string    `json:"name"`
	PrecisionDigits int16     `json:"precision_digits"`
	CreatedAt       time.Time `json:"created_at"`
}

type UnitConversion struct {
	ID               uuid.UUID       `json:"id"`
	OrganizationID   uuid.UUID       `json:"organization_id"`
	ProductID        *uuid.UUID      `json:"product_id"`
	FromUnitID       uuid.UUID       `json:"from_unit_id"`
	FromUnitCode     string          `json:"from_unit_code,omitempty"`
	ToUnitID         uuid.UUID       `json:"to_unit_id"`
	ToUnitCode       string          `json:"to_unit_code,omitempty"`
	ConversionFactor decimal.Decimal `json:"conversion_factor"`
	CreatedAt        time.Time       `json:"created_at"`
}

type Product struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	CategoryID     *uuid.UUID      `json:"category_id"`
	CategoryName   string          `json:"category_name,omitempty"`
	SubcategoryID  *uuid.UUID      `json:"subcategory_id"`
	SubcategoryName string         `json:"subcategory_name,omitempty"`
	BaseUnitID     uuid.UUID       `json:"base_unit_id"`
	BaseUnitCode   string          `json:"base_unit_code,omitempty"`
	BaseUnitName   string          `json:"base_unit_name,omitempty"`
	SKU            string          `json:"sku"`
	Barcode        string          `json:"barcode"`
	Name           string          `json:"name"`
	Brand          string          `json:"brand"`
	Description    string          `json:"description"`
	ImageURL       string          `json:"image_url"`
	PurchasePrice  decimal.Decimal `json:"purchase_price"`
	SellingPrice   decimal.Decimal `json:"selling_price"`
	TaxRate        decimal.Decimal `json:"tax_rate"`
	MinStockLevel  decimal.Decimal `json:"min_stock_level"`
	ReorderPoint   decimal.Decimal `json:"reorder_point"`
	MaxStockLevel  decimal.Decimal `json:"max_stock_level"`
	SafetyStock    decimal.Decimal `json:"safety_stock"`
	LeadTimeDays   int             `json:"lead_time_days"`
	TrackBatch     bool            `json:"track_batch"`
	TrackExpiry    bool            `json:"track_expiry"`
	TrackSerial    bool            `json:"track_serial"`
	IsActive       bool            `json:"is_active"`
	TotalOnHand    decimal.Decimal `json:"total_on_hand,omitempty"`
	TotalAvailable decimal.Decimal `json:"total_available,omitempty"`
	StockValue     decimal.Decimal `json:"stock_value,omitempty"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// Suppliers

type Supplier struct {
	ID                   uuid.UUID       `json:"id"`
	OrganizationID       uuid.UUID       `json:"organization_id"`
	SupplierCode         string          `json:"supplier_code"`
	BusinessName         string          `json:"business_name"`
	ContactPerson        string          `json:"contact_person"`
	Email                string          `json:"email"`
	Phone                string          `json:"phone"`
	Address              string          `json:"address"`
	City                 string          `json:"city"`
	Country              string          `json:"country"`
	TaxID                string          `json:"tax_id"`
	PaymentTerms         string          `json:"payment_terms"`
	LeadTimeDays         int             `json:"lead_time_days"`
	Status               string          `json:"status"`
	Notes                string          `json:"notes"`
	TotalProcurementVal  decimal.Decimal `json:"total_procurement_value,omitempty"`
	OutstandingPOCount   int             `json:"outstanding_po_count,omitempty"`
	OutstandingPOValue   decimal.Decimal `json:"outstanding_po_value,omitempty"`
	CreatedAt            time.Time       `json:"created_at"`
	UpdatedAt            time.Time       `json:"updated_at"`
}

type SupplierProduct struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	SupplierID     uuid.UUID       `json:"supplier_id"`
	ProductID      uuid.UUID       `json:"product_id"`
	ProductSKU     string          `json:"product_sku,omitempty"`
	ProductName    string          `json:"product_name,omitempty"`
	SupplierSKU    string          `json:"supplier_sku"`
	UnitCost       decimal.Decimal `json:"unit_cost"`
	MinOrderQty    decimal.Decimal `json:"min_order_qty"`
	LeadTimeDays   int             `json:"lead_time_days"`
	IsPreferred    bool            `json:"is_preferred"`
	Notes          string          `json:"notes"`
	CreatedAt      time.Time       `json:"created_at"`
	UpdatedAt      time.Time       `json:"updated_at"`
}

// Inventory Engine

type InventoryBatch struct {
	ID               uuid.UUID       `json:"id"`
	OrganizationID   uuid.UUID       `json:"organization_id"`
	BranchID         uuid.UUID       `json:"branch_id"`
	BranchName       string          `json:"branch_name,omitempty"`
	WarehouseID      uuid.UUID       `json:"warehouse_id"`
	WarehouseName    string          `json:"warehouse_name,omitempty"`
	ProductID        uuid.UUID       `json:"product_id"`
	ProductSKU       string          `json:"product_sku,omitempty"`
	ProductName      string          `json:"product_name,omitempty"`
	SupplierID       *uuid.UUID      `json:"supplier_id"`
	SupplierName     string          `json:"supplier_name,omitempty"`
	GRNID            *uuid.UUID      `json:"grn_id"`
	GRNNumber        string          `json:"grn_number,omitempty"`
	SourceBatchID    *uuid.UUID      `json:"source_batch_id"`
	BatchNumber      string          `json:"batch_number"`
	ManufacturingDate *string        `json:"manufacturing_date"`
	ExpiryDate       *string         `json:"expiry_date"`
	DaysToExpiry     *int            `json:"days_to_expiry,omitempty"`
	InitialQty       decimal.Decimal `json:"initial_qty"`
	OnHandQty        decimal.Decimal `json:"on_hand_qty"`
	ReservedQty      decimal.Decimal `json:"reserved_qty"`
	AvailableQty     decimal.Decimal `json:"available_qty"`
	QuarantinedQty   decimal.Decimal `json:"quarantined_qty"`
	UnitCost         decimal.Decimal `json:"unit_cost"`
	Status           string          `json:"status"`
	QuarantineReason string          `json:"quarantine_reason"`
	RecallReason     string          `json:"recall_reason"`
	CreatedAt        time.Time       `json:"created_at"`
	UpdatedAt        time.Time       `json:"updated_at"`
}

type InventoryBalance struct {
	ID                uuid.UUID       `json:"id"`
	OrganizationID    uuid.UUID       `json:"organization_id"`
	BranchID          uuid.UUID       `json:"branch_id"`
	BranchName        string          `json:"branch_name,omitempty"`
	WarehouseID       uuid.UUID       `json:"warehouse_id"`
	WarehouseName     string          `json:"warehouse_name,omitempty"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	LocationCode      string          `json:"location_code,omitempty"`
	ProductID         uuid.UUID       `json:"product_id"`
	ProductSKU        string          `json:"product_sku,omitempty"`
	ProductName       string          `json:"product_name,omitempty"`
	BaseUnitCode      string          `json:"base_unit_code,omitempty"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	BatchNumber       string          `json:"batch_number,omitempty"`
	BatchStatus       string          `json:"batch_status,omitempty"`
	ExpiryDate        *string         `json:"expiry_date,omitempty"`
	OnHandQty         decimal.Decimal `json:"on_hand_qty"`
	ReservedQty       decimal.Decimal `json:"reserved_qty"`
	AvailableQty      decimal.Decimal `json:"available_qty"`
	EffectiveAvailQty decimal.Decimal `json:"effective_available_qty"`
	IncomingQty       decimal.Decimal `json:"incoming_qty"`
	InTransitQty      decimal.Decimal `json:"in_transit_qty"`
	QuarantinedQty    decimal.Decimal `json:"quarantined_qty"`
	DamagedQty        decimal.Decimal `json:"damaged_qty"`
	AvgUnitCost       decimal.Decimal `json:"avg_unit_cost"`
	StockValue        decimal.Decimal `json:"stock_value"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type StockLedgerEntry struct {
	ID                uuid.UUID       `json:"id"`
	TransactionNumber string          `json:"transaction_number"`
	OrganizationID    uuid.UUID       `json:"organization_id"`
	BranchID          uuid.UUID       `json:"branch_id"`
	BranchName        string          `json:"branch_name,omitempty"`
	WarehouseID       uuid.UUID       `json:"warehouse_id"`
	WarehouseName     string          `json:"warehouse_name,omitempty"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	ProductID         uuid.UUID       `json:"product_id"`
	ProductName       string          `json:"product_name,omitempty"`
	SKU               string          `json:"sku"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	BatchNumber       string          `json:"batch_number,omitempty"`
	TransactionType   string          `json:"transaction_type"`
	BalanceBucket     string          `json:"balance_bucket"`
	QuantityChange    decimal.Decimal `json:"quantity_change"`
	UnitCost          decimal.Decimal `json:"unit_cost"`
	TotalCost         decimal.Decimal `json:"total_cost"`
	BalanceAfter      decimal.Decimal `json:"balance_after"`
	ReferenceType     string          `json:"reference_type"`
	ReferenceID       *uuid.UUID      `json:"reference_id"`
	ReferenceNumber   string          `json:"reference_number"`
	ReversalOfID      *uuid.UUID      `json:"reversal_of_id"`
	Reason            string          `json:"reason"`
	IdempotencyKey    string          `json:"idempotency_key"`
	TransactionDate   time.Time       `json:"transaction_date"`
	CreatedBy         uuid.UUID       `json:"created_by"`
	CreatedByName     string          `json:"created_by_name,omitempty"`
	CreatedAt         time.Time       `json:"created_at"`
}

type StockReservation struct {
	ID                uuid.UUID       `json:"id"`
	OrganizationID    uuid.UUID       `json:"organization_id"`
	ReservationNumber string          `json:"reservation_number"`
	BranchID          uuid.UUID       `json:"branch_id"`
	BranchName        string          `json:"branch_name,omitempty"`
	WarehouseID       uuid.UUID       `json:"warehouse_id"`
	WarehouseName     string          `json:"warehouse_name,omitempty"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	ProductID         uuid.UUID       `json:"product_id"`
	ProductSKU        string          `json:"product_sku,omitempty"`
	ProductName       string          `json:"product_name,omitempty"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	BatchNumber       string          `json:"batch_number,omitempty"`
	ReferenceType     string          `json:"reference_type"`
	ReferenceID       *uuid.UUID      `json:"reference_id"`
	ReferenceNumber   string          `json:"reference_number"`
	Quantity          decimal.Decimal `json:"quantity"`
	ReleasedQty       decimal.Decimal `json:"released_qty"`
	RemainingQty      decimal.Decimal `json:"remaining_qty"`
	Status            string          `json:"status"`
	ExpiresAt         *time.Time      `json:"expires_at"`
	Notes             string          `json:"notes"`
	CreatedBy         uuid.UUID       `json:"created_by"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

// Procurement

type PurchaseOrder struct {
	ID                   uuid.UUID           `json:"id"`
	OrganizationID       uuid.UUID           `json:"organization_id"`
	PONumber             string              `json:"po_number"`
	SupplierID           uuid.UUID           `json:"supplier_id"`
	SupplierName         string              `json:"supplier_name,omitempty"`
	BranchID             uuid.UUID           `json:"branch_id"`
	BranchName           string              `json:"branch_name,omitempty"`
	WarehouseID          uuid.UUID           `json:"warehouse_id"`
	WarehouseName        string              `json:"warehouse_name,omitempty"`
	OrderDate            string              `json:"order_date"`
	ExpectedDeliveryDate *string             `json:"expected_delivery_date"`
	IsOverdue            bool                `json:"is_overdue"`
	Currency             string              `json:"currency"`
	Subtotal             decimal.Decimal     `json:"subtotal"`
	DiscountTotal        decimal.Decimal     `json:"discount_total"`
	TaxTotal             decimal.Decimal     `json:"tax_total"`
	GrandTotal           decimal.Decimal     `json:"grand_total"`
	Status               string              `json:"status"`
	Notes                string              `json:"notes"`
	RejectionReason      string              `json:"rejection_reason"`
	CancellationReason   string              `json:"cancellation_reason"`
	CreatedBy            uuid.UUID           `json:"created_by"`
	CreatedByName        string              `json:"created_by_name,omitempty"`
	SubmittedBy          *uuid.UUID          `json:"submitted_by"`
	SubmittedAt          *time.Time          `json:"submitted_at"`
	ApprovedBy           *uuid.UUID          `json:"approved_by"`
	ApprovedByName       string              `json:"approved_by_name,omitempty"`
	ApprovedAt           *time.Time          `json:"approved_at"`
	ClosedBy             *uuid.UUID          `json:"closed_by"`
	ClosedAt             *time.Time          `json:"closed_at"`
	Items                []PurchaseOrderItem `json:"items,omitempty"`
	CreatedAt            time.Time           `json:"created_at"`
	UpdatedAt            time.Time           `json:"updated_at"`
}

type PurchaseOrderItem struct {
	ID               uuid.UUID       `json:"id"`
	PurchaseOrderID  uuid.UUID       `json:"purchase_order_id"`
	ProductID        uuid.UUID       `json:"product_id"`
	ProductSKU       string          `json:"product_sku,omitempty"`
	ProductName      string          `json:"product_name,omitempty"`
	TrackBatch       bool            `json:"track_batch,omitempty"`
	TrackExpiry      bool            `json:"track_expiry,omitempty"`
	UnitID           uuid.UUID       `json:"unit_id"`
	UnitCode         string          `json:"unit_code,omitempty"`
	ConversionFactor decimal.Decimal `json:"conversion_factor"`
	OrderedQty       decimal.Decimal `json:"ordered_qty"`
	BaseOrderedQty   decimal.Decimal `json:"base_ordered_qty"`
	ReceivedBaseQty  decimal.Decimal `json:"received_base_qty"`
	RejectedBaseQty  decimal.Decimal `json:"rejected_base_qty"`
	RemainingBaseQty decimal.Decimal `json:"remaining_base_qty"`
	UnitCost         decimal.Decimal `json:"unit_cost"`
	DiscountPct      decimal.Decimal `json:"discount_pct"`
	TaxRate          decimal.Decimal `json:"tax_rate"`
	LineTotal        decimal.Decimal `json:"line_total"`
	Notes            string          `json:"notes"`
}

type GoodsReceivedNote struct {
	ID                  uuid.UUID `json:"id"`
	OrganizationID      uuid.UUID `json:"organization_id"`
	GRNNumber           string    `json:"grn_number"`
	PurchaseOrderID     uuid.UUID `json:"purchase_order_id"`
	PONumber            string    `json:"po_number,omitempty"`
	SupplierID          uuid.UUID `json:"supplier_id"`
	SupplierName        string    `json:"supplier_name,omitempty"`
	BranchID            uuid.UUID `json:"branch_id"`
	BranchName          string    `json:"branch_name,omitempty"`
	WarehouseID         uuid.UUID `json:"warehouse_id"`
	WarehouseName       string    `json:"warehouse_name,omitempty"`
	ReceivedDate        string    `json:"received_date"`
	SupplierDeliveryRef string    `json:"supplier_delivery_ref"`
	InspectionNotes     string    `json:"inspection_notes"`
	Status              string    `json:"status"`
	IdempotencyKey      string    `json:"idempotency_key,omitempty"`
	CreatedBy           uuid.UUID `json:"created_by"`
	CreatedByName       string    `json:"created_by_name,omitempty"`
	PostedBy            *uuid.UUID `json:"posted_by"`
	PostedByName        string    `json:"posted_by_name,omitempty"`
	PostedAt            *time.Time `json:"posted_at"`
	Items               []GRNItem `json:"items,omitempty"`
	CreatedAt           time.Time `json:"created_at"`
	UpdatedAt           time.Time `json:"updated_at"`
}

type GRNItem struct {
	ID                uuid.UUID       `json:"id"`
	GRNID             uuid.UUID       `json:"grn_id"`
	POItemID          uuid.UUID       `json:"po_item_id"`
	ProductID         uuid.UUID       `json:"product_id"`
	ProductSKU        string          `json:"product_sku,omitempty"`
	ProductName       string          `json:"product_name,omitempty"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	BatchNumber       string          `json:"batch_number"`
	ManufacturingDate *string         `json:"manufacturing_date"`
	ExpiryDate        *string         `json:"expiry_date"`
	ReceivedQty       decimal.Decimal `json:"received_qty"`
	AcceptedQty       decimal.Decimal `json:"accepted_qty"`
	RejectedQty       decimal.Decimal `json:"rejected_qty"`
	UnitCost          decimal.Decimal `json:"unit_cost"`
	InspectionNotes   string          `json:"inspection_notes"`
	RejectionReason   string          `json:"rejection_reason"`
}

// Transfers, Adjustments, Counts, Reorders

type StockTransfer struct {
	ID                     uuid.UUID           `json:"id"`
	OrganizationID         uuid.UUID           `json:"organization_id"`
	TransferNumber         string              `json:"transfer_number"`
	SourceBranchID         uuid.UUID           `json:"source_branch_id"`
	SourceBranchName       string              `json:"source_branch_name,omitempty"`
	SourceWarehouseID      uuid.UUID           `json:"source_warehouse_id"`
	SourceWarehouseName    string              `json:"source_warehouse_name,omitempty"`
	DestinationBranchID    uuid.UUID           `json:"destination_branch_id"`
	DestinationBranchName  string              `json:"destination_branch_name,omitempty"`
	DestinationWarehouseID uuid.UUID           `json:"destination_warehouse_id"`
	DestinationWarehouseName string            `json:"destination_warehouse_name,omitempty"`
	Status                 string              `json:"status"`
	Notes                  string              `json:"notes"`
	DispatchReference      string              `json:"dispatch_reference"`
	DiscrepancyNotes       string              `json:"discrepancy_notes"`
	RejectionReason        string              `json:"rejection_reason"`
	CancellationReason     string              `json:"cancellation_reason"`
	CreatedBy              uuid.UUID           `json:"created_by"`
	CreatedByName          string              `json:"created_by_name,omitempty"`
	ApprovedBy             *uuid.UUID          `json:"approved_by"`
	ApprovedAt             *time.Time          `json:"approved_at"`
	DispatchedBy           *uuid.UUID          `json:"dispatched_by"`
	DispatchedAt           *time.Time          `json:"dispatched_at"`
	ReceivedBy             *uuid.UUID          `json:"received_by"`
	ReceivedAt             *time.Time          `json:"received_at"`
	ClosedBy               *uuid.UUID          `json:"closed_by"`
	ClosedAt               *time.Time          `json:"closed_at"`
	Items                  []StockTransferItem `json:"items,omitempty"`
	CreatedAt              time.Time           `json:"created_at"`
	UpdatedAt              time.Time           `json:"updated_at"`
}

type StockTransferItem struct {
	ID                      uuid.UUID       `json:"id"`
	TransferID              uuid.UUID       `json:"transfer_id"`
	ProductID               uuid.UUID       `json:"product_id"`
	ProductSKU              string          `json:"product_sku,omitempty"`
	ProductName             string          `json:"product_name,omitempty"`
	SourceBatchID           *uuid.UUID      `json:"source_batch_id"`
	BatchNumber             string          `json:"batch_number,omitempty"`
	ExpiryDate              *string         `json:"expiry_date,omitempty"`
	SourceStorageLocationID *uuid.UUID      `json:"source_storage_location_id"`
	DestStorageLocationID   *uuid.UUID      `json:"dest_storage_location_id"`
	RequestedQty            decimal.Decimal `json:"requested_qty"`
	DispatchedQty           decimal.Decimal `json:"dispatched_qty"`
	ReceivedQty             decimal.Decimal `json:"received_qty"`
	DamagedQty              decimal.Decimal `json:"damaged_qty"`
	ShortageQty             decimal.Decimal `json:"shortage_qty"`
	RemainingInTransitQty   decimal.Decimal `json:"remaining_in_transit_qty"`
	UnitCost                decimal.Decimal `json:"unit_cost"`
	Notes                   string          `json:"notes"`
}

type StockAdjustment struct {
	ID                uuid.UUID       `json:"id"`
	OrganizationID    uuid.UUID       `json:"organization_id"`
	AdjustmentNumber  string          `json:"adjustment_number"`
	BranchID          uuid.UUID       `json:"branch_id"`
	BranchName        string          `json:"branch_name,omitempty"`
	WarehouseID       uuid.UUID       `json:"warehouse_id"`
	WarehouseName     string          `json:"warehouse_name,omitempty"`
	StorageLocationID *uuid.UUID      `json:"storage_location_id"`
	ProductID         uuid.UUID       `json:"product_id"`
	ProductSKU        string          `json:"product_sku,omitempty"`
	ProductName       string          `json:"product_name,omitempty"`
	BatchID           *uuid.UUID      `json:"batch_id"`
	BatchNumber       string          `json:"batch_number,omitempty"`
	AdjustmentType    string          `json:"adjustment_type"`
	Reason            string          `json:"reason"`
	Quantity          decimal.Decimal `json:"quantity"`
	UnitCost          decimal.Decimal `json:"unit_cost"`
	TotalCost         decimal.Decimal `json:"total_cost"`
	RequiresApproval  bool            `json:"requires_approval"`
	Status            string          `json:"status"`
	RejectionReason   string          `json:"rejection_reason"`
	CreatedBy         uuid.UUID       `json:"created_by"`
	CreatedByName     string          `json:"created_by_name,omitempty"`
	ApprovedBy        *uuid.UUID      `json:"approved_by"`
	ApprovedAt        *time.Time      `json:"approved_at"`
	PostedBy          *uuid.UUID      `json:"posted_by"`
	PostedAt          *time.Time      `json:"posted_at"`
	CreatedAt         time.Time       `json:"created_at"`
	UpdatedAt         time.Time       `json:"updated_at"`
}

type InventoryCountSession struct {
	ID            uuid.UUID            `json:"id"`
	OrganizationID uuid.UUID           `json:"organization_id"`
	CountNumber   string               `json:"count_number"`
	BranchID      uuid.UUID            `json:"branch_id"`
	BranchName    string               `json:"branch_name,omitempty"`
	WarehouseID   uuid.UUID            `json:"warehouse_id"`
	WarehouseName string               `json:"warehouse_name,omitempty"`
	CountType     string               `json:"count_type"`
	Status        string               `json:"status"`
	Notes         string               `json:"notes"`
	InitiatedAt   time.Time            `json:"initiated_at"`
	SubmittedAt   *time.Time           `json:"submitted_at"`
	PostedAt      *time.Time           `json:"posted_at"`
	CreatedBy     uuid.UUID            `json:"created_by"`
	CreatedByName string               `json:"created_by_name,omitempty"`
	Items         []InventoryCountItem `json:"items,omitempty"`
	CreatedAt     time.Time            `json:"created_at"`
	UpdatedAt     time.Time            `json:"updated_at"`
}

type InventoryCountItem struct {
	ID                uuid.UUID        `json:"id"`
	SessionID         uuid.UUID        `json:"session_id"`
	ProductID         uuid.UUID        `json:"product_id"`
	ProductSKU        string           `json:"product_sku,omitempty"`
	ProductName       string           `json:"product_name,omitempty"`
	BatchID           *uuid.UUID       `json:"batch_id"`
	BatchNumber       string           `json:"batch_number,omitempty"`
	StorageLocationID *uuid.UUID       `json:"storage_location_id"`
	SystemQtyAtStart  decimal.Decimal  `json:"system_qty_at_start"`
	CurrentSystemQty  decimal.Decimal  `json:"current_system_qty,omitempty"`
	CountedQty        *decimal.Decimal `json:"counted_qty"`
	SystemQtyAtPost   *decimal.Decimal `json:"system_qty_at_post"`
	VarianceQty       *decimal.Decimal `json:"variance_qty"`
	UnitCost          decimal.Decimal  `json:"unit_cost"`
	Notes             string           `json:"notes"`
	CountedAt         *time.Time       `json:"counted_at"`
}

type ReorderPolicy struct {
	ID                  uuid.UUID       `json:"id"`
	OrganizationID      uuid.UUID       `json:"organization_id"`
	ProductID           uuid.UUID       `json:"product_id"`
	ProductSKU          string          `json:"product_sku,omitempty"`
	ProductName         string          `json:"product_name,omitempty"`
	BranchID            *uuid.UUID      `json:"branch_id"`
	BranchName          string          `json:"branch_name,omitempty"`
	PreferredSupplierID *uuid.UUID      `json:"preferred_supplier_id"`
	SupplierName        string          `json:"supplier_name,omitempty"`
	PolicyType          string          `json:"policy_type"`
	MinStockLevel       decimal.Decimal `json:"min_stock_level"`
	ReorderPoint        decimal.Decimal `json:"reorder_point"`
	MaxStockLevel       decimal.Decimal `json:"max_stock_level"`
	SafetyStock         decimal.Decimal `json:"safety_stock"`
	LeadTimeDays        int             `json:"lead_time_days"`
	DemandWindowDays    int             `json:"demand_window_days"`
	MinOrderQty         decimal.Decimal `json:"min_order_qty"`
	IsActive            bool            `json:"is_active"`
	CreatedAt           time.Time       `json:"created_at"`
	UpdatedAt           time.Time       `json:"updated_at"`
}

type ReorderSuggestion struct {
	ID                    uuid.UUID       `json:"id"`
	OrganizationID        uuid.UUID       `json:"organization_id"`
	BranchID              uuid.UUID       `json:"branch_id"`
	BranchName            string          `json:"branch_name,omitempty"`
	WarehouseID           *uuid.UUID      `json:"warehouse_id"`
	WarehouseName         string          `json:"warehouse_name,omitempty"`
	ProductID             uuid.UUID       `json:"product_id"`
	ProductSKU            string          `json:"product_sku,omitempty"`
	ProductName           string          `json:"product_name,omitempty"`
	PreferredSupplierID   *uuid.UUID      `json:"preferred_supplier_id"`
	SupplierName          string          `json:"supplier_name,omitempty"`
	PolicyID              *uuid.UUID      `json:"policy_id"`
	OnHandQty             decimal.Decimal `json:"on_hand_qty"`
	ReservedQty           decimal.Decimal `json:"reserved_qty"`
	AvailableQty          decimal.Decimal `json:"available_qty"`
	IncomingQty           decimal.Decimal `json:"incoming_qty"`
	InTransitQty          decimal.Decimal `json:"in_transit_qty"`
	EffectiveProjectedQty decimal.Decimal `json:"effective_projected_qty"`
	AvgDailyDemand        decimal.Decimal `json:"avg_daily_demand"`
	LeadTimeDays          int             `json:"lead_time_days"`
	LeadTimeDemand        decimal.Decimal `json:"lead_time_demand"`
	DynamicReorderPoint   decimal.Decimal `json:"dynamic_reorder_point"`
	StockCoverageDays     decimal.Decimal `json:"stock_coverage_days"`
	SuggestedQty          decimal.Decimal `json:"suggested_qty"`
	EstimatedUnitCost     decimal.Decimal `json:"estimated_unit_cost,omitempty"`
	EstimatedReplenishDate string         `json:"estimated_replenishment_date,omitempty"`
	Urgency               string          `json:"urgency"`
	Explanation           string          `json:"explanation"`
	CalculationBreakdown  json.RawMessage `json:"calculation_breakdown"`
	Status                string          `json:"status"`
	ConvertedPOID         *uuid.UUID      `json:"converted_po_id"`
	GeneratedAt           time.Time       `json:"generated_at"`
	UpdatedAt             time.Time       `json:"updated_at"`
}

type AuditLog struct {
	ID             uuid.UUID       `json:"id"`
	OrganizationID uuid.UUID       `json:"organization_id"`
	UserID         *uuid.UUID      `json:"user_id"`
	UserName       string          `json:"user_name,omitempty"`
	UserEmail      string          `json:"user_email,omitempty"`
	BranchID       *uuid.UUID      `json:"branch_id"`
	BranchName     string          `json:"branch_name,omitempty"`
	Action         string          `json:"action"`
	EntityType     string          `json:"entity_type"`
	EntityID       *uuid.UUID      `json:"entity_id"`
	DocumentNumber string          `json:"document_number"`
	OldValues      json.RawMessage `json:"old_values"`
	NewValues      json.RawMessage `json:"new_values"`
	CorrelationID  string          `json:"correlation_id"`
	IPAddress      string          `json:"ip_address"`
	CreatedAt      time.Time       `json:"created_at"`
}

type ReconciliationRow struct {
	BalanceID       uuid.UUID       `json:"balance_id"`
	BranchID        uuid.UUID       `json:"branch_id"`
	BranchName      string          `json:"branch_name"`
	WarehouseID     uuid.UUID       `json:"warehouse_id"`
	WarehouseName   string          `json:"warehouse_name"`
	ProductID       uuid.UUID       `json:"product_id"`
	ProductSKU      string          `json:"product_sku"`
	ProductName     string          `json:"product_name"`
	BatchID         *uuid.UUID      `json:"batch_id"`
	BatchNumber     string          `json:"batch_number,omitempty"`
	Bucket          string          `json:"bucket"`
	BalanceQty      decimal.Decimal `json:"balance_qty"`
	LedgerSumQty    decimal.Decimal `json:"ledger_sum_qty"`
	DiscrepancyQty  decimal.Decimal `json:"discrepancy_qty"`
	IsConsistent    bool            `json:"is_consistent"`
}

type ReconciliationReport struct {
	CheckedRows       int                 `json:"checked_rows"`
	DiscrepancyCount  int                 `json:"discrepancy_count"`
	Consistent        bool                `json:"consistent"`
	Discrepancies     []ReconciliationRow `json:"discrepancies"`
	CheckedAt         time.Time           `json:"checked_at"`
}
