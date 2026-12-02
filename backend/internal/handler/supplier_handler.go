package handler

import (
	"net/http"
	"strings"

	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/service"
)

type SupplierHandler struct {
	svc *service.SupplierService
}

func NewSupplierHandler(svc *service.SupplierService) *SupplierHandler {
	return &SupplierHandler{svc: svc}
}

func (h *SupplierHandler) ListSuppliers(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	res, err := h.svc.ListSuppliers(r.Context(), auth.OrganizationID, strings.TrimSpace(r.URL.Query().Get("status")), ParsePagination(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *SupplierHandler) GetSupplier(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	det, err := h.svc.GetSupplierDetails(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, det)
}

func (h *SupplierHandler) CreateSupplier(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.SupplierRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	sup, err := h.svc.CreateSupplier(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, sup)
}

func (h *SupplierHandler) UpdateSupplier(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.SupplierRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	sup, err := h.svc.UpdateSupplier(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, sup)
}

func (h *SupplierHandler) UpsertSupplierProduct(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.SupplierProductRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	sp, err := h.svc.UpsertSupplierProduct(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, sp)
}
