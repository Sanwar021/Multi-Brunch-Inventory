package handler

import (
	"net/http"
	"strings"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/pdf"
	"github.com/atlas-inventory/backend/internal/service"
)

type ProcurementHandler struct {
	poSvc  *service.PurchaseOrderService
	grnSvc *service.GRNService
	orgSvc *service.OrgService
}

func NewProcurementHandler(poSvc *service.PurchaseOrderService, grnSvc *service.GRNService, orgSvc *service.OrgService) *ProcurementHandler {
	return &ProcurementHandler{poSvc: poSvc, grnSvc: grnSvc, orgSvc: orgSvc}
}

func (h *ProcurementHandler) ListPOs(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	supID, err := ParseOptionalUUIDQuery(r, "supplier_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.poSvc.ListPurchaseOrders(r.Context(), auth, service.POFilter{
		OrganizationID: auth.OrganizationID,
		BranchID:       branchID,
		SupplierID:     supID,
		Status:         strings.TrimSpace(r.URL.Query().Get("status")),
		OverdueOnly:    r.URL.Query().Get("overdue") == "true",
		Pagination:     ParsePagination(r),
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *ProcurementHandler) GetPO(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	po, err := h.poSvc.GetPurchaseOrder(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, po)
}

func (h *ProcurementHandler) CreatePO(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.PurchaseOrderRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	po, err := h.poSvc.CreatePurchaseOrder(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, po)
}

func (h *ProcurementHandler) UpdatePO(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.PurchaseOrderRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	po, err := h.poSvc.UpdatePurchaseOrder(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, po)
}

func (h *ProcurementHandler) SubmitPO(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	po, err := h.poSvc.SubmitPurchaseOrder(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, po)
}

func (h *ProcurementHandler) ApprovePO(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	po, err := h.poSvc.ApprovePurchaseOrder(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, po)
}

func (h *ProcurementHandler) RejectPO(w http.ResponseWriter, r *http.Request) {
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
	po, err := h.poSvc.RejectPurchaseOrder(r.Context(), auth, id, body.Reason)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, po)
}

func (h *ProcurementHandler) CancelPO(w http.ResponseWriter, r *http.Request) {
	h.cancelOrClosePO(w, r, false)
}

func (h *ProcurementHandler) ClosePO(w http.ResponseWriter, r *http.Request) {
	h.cancelOrClosePO(w, r, true)
}

func (h *ProcurementHandler) cancelOrClosePO(w http.ResponseWriter, r *http.Request, closeMode bool) {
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
	po, err := h.poSvc.CancelOrClosePurchaseOrder(r.Context(), auth, id, closeMode, body.Reason)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, po)
}

func (h *ProcurementHandler) ExportPOPDF(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	po, err := h.poSvc.GetPurchaseOrder(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	org, err := h.orgSvc.GetOrganization(r.Context(), auth.OrganizationID)
	if err != nil {
		WriteError(w, err)
		return
	}
	bytes, err := pdf.RenderPurchaseOrderPDF(org.Name, po)
	if err != nil {
		WriteError(w, domain.NewInternalError("failed to generate PO PDF", err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+po.PONumber+`.pdf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(bytes)
}

// GRNs

func (h *ProcurementHandler) ListGRNs(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	poID, err := ParseOptionalUUIDQuery(r, "purchase_order_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.grnSvc.ListGRNs(r.Context(), auth, branchID, poID, strings.TrimSpace(r.URL.Query().Get("status")), ParsePagination(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *ProcurementHandler) GetGRN(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	g, err := h.grnSvc.GetGRN(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, g)
}

func (h *ProcurementHandler) CreateGRN(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.CreateGRNRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	g, err := h.grnSvc.CreateGRN(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, g)
}

func (h *ProcurementHandler) PostGRN(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	g, err := h.grnSvc.PostGRN(r.Context(), auth, id, IdempotencyKeyFromRequest(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, g)
}

func (h *ProcurementHandler) ExportGRNPDF(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	grn, err := h.grnSvc.GetGRN(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	org, err := h.orgSvc.GetOrganization(r.Context(), auth.OrganizationID)
	if err != nil {
		WriteError(w, err)
		return
	}
	bytes, err := pdf.RenderGRNPDF(org.Name, grn)
	if err != nil {
		WriteError(w, domain.NewInternalError("failed to generate GRN PDF", err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+grn.GRNNumber+`.pdf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(bytes)
}
