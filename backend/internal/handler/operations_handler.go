package handler

import (
	"net/http"
	"strings"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/pdf"
	"github.com/atlas-inventory/backend/internal/service"
)

type OperationsHandler struct {
	trSvc     *service.TransferService
	adjCntSvc *service.AdjustmentCountService
	orgSvc    *service.OrgService
}

func NewOperationsHandler(trSvc *service.TransferService, adjCntSvc *service.AdjustmentCountService, orgSvc *service.OrgService) *OperationsHandler {
	return &OperationsHandler{trSvc: trSvc, adjCntSvc: adjCntSvc, orgSvc: orgSvc}
}

// Transfers

func (h *OperationsHandler) ListTransfers(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.trSvc.ListTransfers(r.Context(), auth, branchID, strings.TrimSpace(r.URL.Query().Get("status")), ParsePagination(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *OperationsHandler) GetTransfer(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	t, err := h.trSvc.GetTransfer(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, t)
}

func (h *OperationsHandler) CreateTransfer(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.CreateTransferRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	t, err := h.trSvc.CreateTransfer(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, t)
}

func (h *OperationsHandler) SubmitTransfer(w http.ResponseWriter, r *http.Request) {
	h.transitionTransfer(w, r, "SUBMIT", false)
}

func (h *OperationsHandler) ApproveTransfer(w http.ResponseWriter, r *http.Request) {
	h.transitionTransfer(w, r, "APPROVE", false)
}

func (h *OperationsHandler) RejectTransfer(w http.ResponseWriter, r *http.Request) {
	h.transitionTransfer(w, r, "REJECT", true)
}

func (h *OperationsHandler) CancelTransfer(w http.ResponseWriter, r *http.Request) {
	h.transitionTransfer(w, r, "CANCEL", true)
}

func (h *OperationsHandler) transitionTransfer(w http.ResponseWriter, r *http.Request, action string, needReason bool) {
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
	if needReason && strings.TrimSpace(body.Reason) == "" {
		WriteError(w, domain.NewValidationError("reason is required"))
		return
	}
	t, err := h.trSvc.TransitionTransfer(r.Context(), auth, id, action, body.Reason)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, t)
}

func (h *OperationsHandler) DispatchTransfer(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.DispatchTransferRequest
	if r.ContentLength > 0 {
		if err := DecodeAndValidate(r, &req); err != nil {
			WriteError(w, err)
			return
		}
	}
	t, err := h.trSvc.DispatchTransfer(r.Context(), auth, id, req, IdempotencyKeyFromRequest(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, t)
}

func (h *OperationsHandler) ReceiveTransfer(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.ReceiveTransferRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	t, err := h.trSvc.ReceiveTransfer(r.Context(), auth, id, req, IdempotencyKeyFromRequest(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, t)
}

func (h *OperationsHandler) CloseTransfer(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var body struct {
		Notes string `json:"notes"`
	}
	if r.ContentLength > 0 {
		_ = DecodeAndValidate(r, &body)
	}
	t, err := h.trSvc.CloseTransfer(r.Context(), auth, id, body.Notes)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, t)
}

func (h *OperationsHandler) ExportTransferPDF(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	tr, err := h.trSvc.GetTransfer(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	org, err := h.orgSvc.GetOrganization(r.Context(), auth.OrganizationID)
	if err != nil {
		WriteError(w, err)
		return
	}
	bytes, err := pdf.RenderTransferPDF(org.Name, tr)
	if err != nil {
		WriteError(w, domain.NewInternalError("failed to generate Transfer PDF", err))
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="`+tr.TransferNumber+`.pdf"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(bytes)
}

// Stock Adjustments

func (h *OperationsHandler) ListAdjustments(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.adjCntSvc.ListAdjustments(r.Context(), auth, branchID, strings.TrimSpace(r.URL.Query().Get("status")), ParsePagination(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *OperationsHandler) CreateAdjustment(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.CreateAdjustmentRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	a, err := h.adjCntSvc.CreateAdjustment(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, a)
}

func (h *OperationsHandler) ApproveAdjustment(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	a, err := h.adjCntSvc.ApproveOrRejectAdjustment(r.Context(), auth, id, true, "")
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, a)
}

func (h *OperationsHandler) RejectAdjustment(w http.ResponseWriter, r *http.Request) {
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
	a, err := h.adjCntSvc.ApproveOrRejectAdjustment(r.Context(), auth, id, false, body.Reason)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, a)
}

func (h *OperationsHandler) PostAdjustment(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	a, err := h.adjCntSvc.PostAdjustment(r.Context(), auth, id, IdempotencyKeyFromRequest(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, a)
}

// Physical Stock Counts

func (h *OperationsHandler) ListCountSessions(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.adjCntSvc.ListCountSessions(r.Context(), auth, branchID, ParsePagination(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *OperationsHandler) GetCountSession(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	cs, err := h.adjCntSvc.GetCountSession(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, cs)
}

func (h *OperationsHandler) CreateCountSession(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.CreateCountSessionRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	cs, err := h.adjCntSvc.CreateCountSession(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, cs)
}

func (h *OperationsHandler) RecordCountItems(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.RecordCountItemsRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	cs, err := h.adjCntSvc.RecordCounts(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, cs)
}

func (h *OperationsHandler) SubmitCountSession(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	cs, err := h.adjCntSvc.SubmitCountSession(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, cs)
}

func (h *OperationsHandler) PostCountSession(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	cs, err := h.adjCntSvc.PostCountSession(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, cs)
}
