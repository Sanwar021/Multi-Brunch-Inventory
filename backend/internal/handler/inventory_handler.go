package handler

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/service"
	"github.com/shopspring/decimal"
)

type InventoryHandler struct {
	engine   *service.InventoryEngine
	batchSvc *service.BatchService
}

func NewInventoryHandler(engine *service.InventoryEngine, batchSvc *service.BatchService) *InventoryHandler {
	return &InventoryHandler{engine: engine, batchSvc: batchSvc}
}

func (h *InventoryHandler) ListBalances(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	whID, err := ParseOptionalUUIDQuery(r, "warehouse_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	prodID, err := ParseOptionalUUIDQuery(r, "product_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.engine.ListBalances(r.Context(), auth, service.BalanceFilter{
		OrganizationID: auth.OrganizationID,
		BranchID:       branchID,
		WarehouseID:    whID,
		ProductID:      prodID,
		LowStockOnly:   r.URL.Query().Get("low_stock") == "true",
		NonZeroOnly:    r.URL.Query().Get("non_zero") == "true",
		Pagination:     ParsePagination(r),
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *InventoryHandler) ListLedger(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	whID, err := ParseOptionalUUIDQuery(r, "warehouse_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	prodID, err := ParseOptionalUUIDQuery(r, "product_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	batchID, err := ParseOptionalUUIDQuery(r, "batch_id")
	if err != nil {
		WriteError(w, err)
		return
	}

	var dateFrom, dateTo *time.Time
	if raw := strings.TrimSpace(r.URL.Query().Get("date_from")); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			dateFrom = &t
		}
	}
	if raw := strings.TrimSpace(r.URL.Query().Get("date_to")); raw != "" {
		if t, err := time.Parse("2006-01-02", raw); err == nil {
			tEnd := t.Add(24*time.Hour - time.Second)
			dateTo = &tEnd
		}
	}

	res, err := h.engine.ListLedger(r.Context(), auth, service.LedgerFilter{
		OrganizationID:  auth.OrganizationID,
		BranchID:        branchID,
		WarehouseID:     whID,
		ProductID:       prodID,
		BatchID:         batchID,
		TransactionType: strings.TrimSpace(r.URL.Query().Get("transaction_type")),
		BalanceBucket:   strings.TrimSpace(r.URL.Query().Get("balance_bucket")),
		DateFrom:        dateFrom,
		DateTo:          dateTo,
		Pagination:      ParsePagination(r),
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *InventoryHandler) ReverseLedger(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var body struct {
		Reason string `json:"reason" validate:"required"`
	}
	if err := DecodeAndValidate(r, &body); err != nil {
		WriteError(w, err)
		return
	}
	entry, err := h.engine.ReverseLedgerEntry(r.Context(), auth, id, body.Reason)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, entry)
}

func (h *InventoryHandler) IssueStock(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.IssueStockRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	entries, err := h.engine.IssueStock(r.Context(), auth, req, IdempotencyKeyFromRequest(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, entries)
}

func (h *InventoryHandler) Reconcile(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	rep, err := h.engine.Reconcile(r.Context(), auth, branchID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, rep)
}

// Reservations

func (h *InventoryHandler) ListReservations(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.engine.ListReservations(r.Context(), auth, branchID, strings.TrimSpace(r.URL.Query().Get("status")), ParsePagination(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *InventoryHandler) CreateReservation(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.CreateReservationRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.engine.CreateReservation(r.Context(), auth, req, IdempotencyKeyFromRequest(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, res)
}

func (h *InventoryHandler) ReleaseReservation(w http.ResponseWriter, r *http.Request) {
	h.handleReleaseOrFulfill(w, r, false)
}

func (h *InventoryHandler) FulfillReservation(w http.ResponseWriter, r *http.Request) {
	h.handleReleaseOrFulfill(w, r, true)
}

func (h *InventoryHandler) handleReleaseOrFulfill(w http.ResponseWriter, r *http.Request, fulfill bool) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var body struct {
		Quantity *decimal.Decimal `json:"quantity"`
	}
	if r.ContentLength > 0 {
		if err := DecodeAndValidate(r, &body); err != nil {
			WriteError(w, err)
			return
		}
	}
	res, err := h.engine.ReleaseReservation(r.Context(), auth, id, body.Quantity, fulfill)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

// Batches & Expiry

func (h *InventoryHandler) ListBatches(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	whID, err := ParseOptionalUUIDQuery(r, "warehouse_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	prodID, err := ParseOptionalUUIDQuery(r, "product_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var expWithin *int
	if raw := strings.TrimSpace(r.URL.Query().Get("expiring_within_days")); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil {
			expWithin = &n
		}
	}
	res, err := h.batchSvc.ListBatches(r.Context(), auth, service.BatchFilter{
		OrganizationID: auth.OrganizationID,
		BranchID:       branchID,
		WarehouseID:    whID,
		ProductID:      prodID,
		Status:         strings.TrimSpace(r.URL.Query().Get("status")),
		ExpiringWithin: expWithin,
		ExpiredOnly:    r.URL.Query().Get("expired_only") == "true",
		Pagination:     ParsePagination(r),
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *InventoryHandler) GetBatch(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	b, err := h.batchSvc.GetBatch(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

func (h *InventoryHandler) QuarantineBatch(w http.ResponseWriter, r *http.Request) {
	h.quarantineOrRecall(w, r, false)
}

func (h *InventoryHandler) RecallBatch(w http.ResponseWriter, r *http.Request) {
	h.quarantineOrRecall(w, r, true)
}

func (h *InventoryHandler) quarantineOrRecall(w http.ResponseWriter, r *http.Request, recall bool) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var body struct {
		Reason string `json:"reason" validate:"required"`
	}
	if err := DecodeAndValidate(r, &body); err != nil {
		WriteError(w, err)
		return
	}
	b, err := h.batchSvc.QuarantineOrRecall(r.Context(), auth, id, recall, body.Reason)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

func (h *InventoryHandler) ReleaseBatchQuarantine(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var body struct {
		Reason string `json:"reason"`
	}
	if r.ContentLength > 0 {
		_ = DecodeAndValidate(r, &body)
	}
	b, err := h.batchSvc.ReleaseQuarantine(r.Context(), auth, id, body.Reason)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

func (h *InventoryHandler) SweepExpiredBatches(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	count, err := h.batchSvc.SweepExpired(r.Context(), auth)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"marked_expired": count})
}

func (h *InventoryHandler) GetExpiryOverview(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	ov, err := h.batchSvc.GetExpiryOverview(r.Context(), auth, branchID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func (h *InventoryHandler) SuggestFEFO(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil || branchID == nil {
		WriteError(w, domain.NewValidationError("branch_id is required"))
		return
	}
	whID, err := ParseOptionalUUIDQuery(r, "warehouse_id")
	if err != nil || whID == nil {
		WriteError(w, domain.NewValidationError("warehouse_id is required"))
		return
	}
	prodID, err := ParseOptionalUUIDQuery(r, "product_id")
	if err != nil || prodID == nil {
		WriteError(w, domain.NewValidationError("product_id is required"))
		return
	}
	qty := decimal.Zero
	if raw := strings.TrimSpace(r.URL.Query().Get("qty")); raw != "" {
		qty, _ = decimal.NewFromString(raw)
	}
	items, err := h.batchSvc.SuggestFEFO(r.Context(), auth, *branchID, *whID, *prodID, qty)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, items)
}
