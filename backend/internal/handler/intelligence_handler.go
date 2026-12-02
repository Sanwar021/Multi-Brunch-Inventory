package handler

import (
	"net/http"
	"strings"
	"time"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/pdf"
	"github.com/atlas-inventory/backend/internal/repository"
	"github.com/atlas-inventory/backend/internal/service"
)

type IntelligenceHandler struct {
	reorderSvc   *service.ReorderService
	analyticsSvc *service.AnalyticsReportsService
	orgSvc       *service.OrgService
	auditRepo    *repository.AuditRepository
}

func NewIntelligenceHandler(reorderSvc *service.ReorderService, analyticsSvc *service.AnalyticsReportsService, orgSvc *service.OrgService, auditRepo *repository.AuditRepository) *IntelligenceHandler {
	return &IntelligenceHandler{reorderSvc: reorderSvc, analyticsSvc: analyticsSvc, orgSvc: orgSvc, auditRepo: auditRepo}
}

// Reorder Policies & Suggestions

func (h *IntelligenceHandler) ListPolicies(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	list, err := h.reorderSvc.ListPolicies(r.Context(), auth, branchID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *IntelligenceHandler) UpsertPolicy(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.UpsertReorderPolicyRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	p, err := h.reorderSvc.UpsertPolicy(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, p)
}

func (h *IntelligenceHandler) ListSuggestions(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.reorderSvc.ListSuggestions(r.Context(), auth, branchID,
		strings.TrimSpace(r.URL.Query().Get("urgency")),
		strings.TrimSpace(r.URL.Query().Get("status")),
		ParsePagination(r),
	)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *IntelligenceHandler) GenerateSuggestions(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	list, err := h.reorderSvc.GenerateSuggestions(r.Context(), auth, branchID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, list)
}

func (h *IntelligenceHandler) ConvertSuggestionsToPO(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.ConvertSuggestionsRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	pos, err := h.reorderSvc.ConvertToDraftPOs(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, pos)
}

// Analytics & Reports

func (h *IntelligenceHandler) GetDashboard(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	m, err := h.analyticsSvc.GetDashboard(r.Context(), auth, branchID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, m)
}

func (h *IntelligenceHandler) GetReport(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	reportType := strings.TrimSpace(r.URL.Query().Get("type"))
	if reportType == "" {
		reportType = "current_stock"
	}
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

	rep, err := h.analyticsSvc.GenerateReport(r.Context(), auth, service.ReportFilter{
		ReportType:  reportType,
		BranchID:    branchID,
		WarehouseID: whID,
		ProductID:   prodID,
		DateFrom:    dateFrom,
		DateTo:      dateTo,
	})
	if err != nil {
		WriteError(w, err)
		return
	}

	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	switch format {
	case "csv":
		if !auth.HasPermission(domain.PermReportsExport) {
			WriteError(w, domain.NewForbiddenError("reports:export permission is required"))
			return
		}
		csvBytes, err := service.RenderReportCSV(rep)
		if err != nil {
			WriteError(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/csv")
		w.Header().Set("Content-Disposition", `attachment; filename="`+reportType+`.csv"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(csvBytes)
	case "pdf":
		if !auth.HasPermission(domain.PermReportsExport) {
			WriteError(w, domain.NewForbiddenError("reports:export permission is required"))
			return
		}
		org, err := h.orgSvc.GetOrganization(r.Context(), auth.OrganizationID)
		if err != nil {
			WriteError(w, err)
			return
		}
		pdfBytes, err := pdf.RenderReportTablePDF(org.Name, rep.Title, rep.Headers, rep.Rows)
		if err != nil {
			WriteError(w, domain.NewInternalError("failed to generate report PDF", err))
			return
		}
		w.Header().Set("Content-Type", "application/pdf")
		w.Header().Set("Content-Disposition", `inline; filename="`+reportType+`.pdf"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(pdfBytes)
	default:
		WriteJSON(w, http.StatusOK, rep)
	}
}

// Audit Logs

func (h *IntelligenceHandler) ListAuditLogs(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	branchID, err := ParseOptionalUUIDQuery(r, "branch_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	userID, err := ParseOptionalUUIDQuery(r, "user_id")
	if err != nil {
		WriteError(w, err)
		return
	}
	if branchID != nil && !auth.CanAccessBranch(*branchID) {
		WriteError(w, domain.NewForbiddenError("you do not have access to this branch"))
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

	p := ParsePagination(r)
	res, err := h.auditRepo.List(r.Context(), repository.AuditFilter{
		OrganizationID:   auth.OrganizationID,
		BranchID:         branchID,
		AllowedBranchIDs: auth.AllowedBranchIDs,
		AllBranches:      auth.AllBranchesAccess,
		UserID:           userID,
		EntityType:       strings.TrimSpace(r.URL.Query().Get("entity_type")),
		Action:           strings.TrimSpace(r.URL.Query().Get("action")),
		DateFrom:         dateFrom,
		DateTo:           dateTo,
		Search:           p.Search,
		Pagination:       p,
	})
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}
