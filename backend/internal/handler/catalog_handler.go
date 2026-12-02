package handler

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/service"
)

type CatalogHandler struct {
	svc *service.CatalogService
}

func NewCatalogHandler(svc *service.CatalogService) *CatalogHandler {
	return &CatalogHandler{svc: svc}
}

func (h *CatalogHandler) ListCategories(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	list, err := h.svc.ListCategories(r.Context(), auth.OrganizationID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *CatalogHandler) CreateCategory(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.CategoryRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	cat, err := h.svc.CreateCategory(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, cat)
}

func (h *CatalogHandler) ListUnits(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	list, err := h.svc.ListUnits(r.Context(), auth.OrganizationID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *CatalogHandler) CreateUnit(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.UnitRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	u, err := h.svc.CreateUnit(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, u)
}

func (h *CatalogHandler) ListUnitConversions(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	pid, err := ParseOptionalUUIDQuery(r, "product_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	list, err := h.svc.ListUnitConversions(r.Context(), auth.OrganizationID, pid)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *CatalogHandler) CreateUnitConversion(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.UnitConversionRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	c, err := h.svc.CreateUnitConversion(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, c)
}

func (h *CatalogHandler) ListProducts(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	catID, err := ParseOptionalUUIDQuery(r, "category_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var activeOnly *bool
	if raw := strings.TrimSpace(r.URL.Query().Get("is_active")); raw != "" {
		b, err := strconv.ParseBool(raw)
		if err == nil {
			activeOnly = &b
		}
	}
	res, err := h.svc.ListProducts(r.Context(), auth, service.ProductFilter{
		OrganizationID: auth.OrganizationID,
		CategoryID:     catID,
		Brand:          strings.TrimSpace(r.URL.Query().Get("brand")),
		ActiveOnly:     activeOnly,
		Pagination:     ParsePagination(r),
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *CatalogHandler) GetProduct(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	p, err := h.svc.GetProduct(r.Context(), auth, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

func (h *CatalogHandler) CreateProduct(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.ProductRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	p, err := h.svc.CreateProduct(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, p)
}

func (h *CatalogHandler) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.ProductRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	p, err := h.svc.UpdateProduct(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

func (h *CatalogHandler) ArchiveProduct(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	active := r.URL.Query().Get("active") == "true"
	p, err := h.svc.ArchiveProduct(r.Context(), auth, id, active)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

func (h *CatalogHandler) ImportProductsCSV(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		WriteError(w, domain.NewValidationError("multipart form upload required with 'file' field"))
		return
	}
	file, header, err := r.FormFile("file")
	if err != nil {
		WriteError(w, domain.NewValidationError("missing 'file' upload field"))
		return
	}
	defer file.Close()
	if !strings.HasSuffix(strings.ToLower(header.Filename), ".csv") {
		WriteError(w, domain.NewValidationError("only .csv files are accepted for product import"))
		return
	}
	res, err := h.svc.ImportProductsCSV(r.Context(), auth, file)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *CatalogHandler) ExportProductsCSV(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	data, err := h.svc.ExportProductsCSV(r.Context(), auth)
	if err != nil {
		WriteError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", `attachment; filename="products-export.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
