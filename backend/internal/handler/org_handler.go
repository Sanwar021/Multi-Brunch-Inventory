package handler

import (
	"net/http"

	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/service"
)

type OrgHandler struct {
	svc *service.OrgService
}

func NewOrgHandler(svc *service.OrgService) *OrgHandler {
	return &OrgHandler{svc: svc}
}

func (h *OrgHandler) GetOrganization(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	org, err := h.svc.GetOrganization(r.Context(), auth.OrganizationID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, org)
}

func (h *OrgHandler) UpdateOrganization(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.UpdateOrganizationRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	org, err := h.svc.UpdateOrganization(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, org)
}

func (h *OrgHandler) ListBranches(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	includeInactive := r.URL.Query().Get("include_inactive") == "true"
	list, err := h.svc.ListBranches(r.Context(), auth, includeInactive)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *OrgHandler) GetBranchOverview(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	ov, err := h.svc.GetBranchOverview(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, ov)
}

func (h *OrgHandler) CreateBranch(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.BranchRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	b, err := h.svc.CreateBranch(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, b)
}

func (h *OrgHandler) UpdateBranch(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.BranchRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	b, err := h.svc.UpdateBranch(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, b)
}

func (h *OrgHandler) ListWarehouses(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	list, err := h.svc.ListWarehouses(r.Context(), auth, branchID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *OrgHandler) CreateWarehouse(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.WarehouseRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	wh, err := h.svc.CreateWarehouse(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, wh)
}

func (h *OrgHandler) UpdateWarehouse(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.WarehouseRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	wh, err := h.svc.UpdateWarehouse(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, wh)
}

func (h *OrgHandler) ListStorageLocations(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	whID, err := ParseOptionalUUIDQuery(r, "warehouse_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	list, err := h.svc.ListStorageLocations(r.Context(), auth, whID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *OrgHandler) CreateStorageLocation(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.StorageLocationRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	loc, err := h.svc.CreateStorageLocation(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, loc)
}
