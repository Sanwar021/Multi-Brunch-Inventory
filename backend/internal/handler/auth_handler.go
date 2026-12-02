package handler

import (
	"net/http"

	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/service"
)

type AuthHandler struct {
	authSvc *service.AuthService
	userSvc *service.UserService
}

func NewAuthHandler(authSvc *service.AuthService, userSvc *service.UserService) *AuthHandler {
	return &AuthHandler{authSvc: authSvc, userSvc: userSvc}
}

func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req service.LoginRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.authSvc.Login(r.Context(), req, r.UserAgent(), middleware.ExtractClientIP(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *AuthHandler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req service.RefreshRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	res, err := h.authSvc.Refresh(r.Context(), req.RefreshToken, r.UserAgent(), middleware.ExtractClientIP(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *AuthHandler) Logout(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var body struct {
		RefreshToken string `json:"refresh_token"`
	}
	_ = DecodeAndValidate(r, &body)
	if err := h.authSvc.Logout(r.Context(), auth, body.RefreshToken); err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"logged_out": true})
}

func (h *AuthHandler) Me(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	u, err := h.authSvc.GetMe(r.Context(), auth)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, u)
}

func (h *AuthHandler) ChangePassword(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.ChangePasswordRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	if err := h.authSvc.ChangePassword(r.Context(), auth, req); err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, map[string]any{"password_updated": true})
}

// Users & Roles

func (h *AuthHandler) ListUsers(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	res, err := h.userSvc.ListUsers(r.Context(), auth.OrganizationID, ParsePagination(r))
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, res)
}

func (h *AuthHandler) GetUser(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	u, err := h.userSvc.GetUserByID(r.Context(), auth.OrganizationID, id)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, u)
}

func (h *AuthHandler) CreateUser(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.CreateUserRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	u, err := h.userSvc.CreateUser(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, u)
}

func (h *AuthHandler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.UpdateUserRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	u, err := h.userSvc.UpdateUser(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, u)
}

func (h *AuthHandler) ActivateUser(w http.ResponseWriter, r *http.Request) {
	h.toggleUserActive(w, r, true)
}

func (h *AuthHandler) DeactivateUser(w http.ResponseWriter, r *http.Request) {
	h.toggleUserActive(w, r, false)
}

func (h *AuthHandler) toggleUserActive(w http.ResponseWriter, r *http.Request, active bool) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	u, err := h.userSvc.SetUserActive(r.Context(), auth, id, active)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, u)
}

func (h *AuthHandler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	perms, err := h.userSvc.ListPermissions(r.Context())
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, perms)
}

func (h *AuthHandler) ListRoles(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	roles, err := h.userSvc.ListRoles(r.Context(), auth.OrganizationID)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, roles)
}

func (h *AuthHandler) CreateRole(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	var req service.RoleRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	role, err := h.userSvc.CreateRole(r.Context(), auth, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusCreated, role)
}

func (h *AuthHandler) UpdateRole(w http.ResponseWriter, r *http.Request) {
	auth := middleware.GetAuthContext(r.Context())
	id, err := ParseUUIDParam(r, "id")
	if err != nil {
		WriteError(w, err)
		return
	}
	var req service.RoleRequest
	if err := DecodeAndValidate(r, &req); err != nil {
		WriteError(w, err)
		return
	}
	role, err := h.userSvc.UpdateRole(r.Context(), auth, id, req)
	if err != nil {
		WriteError(w, err)
		return
	}
	WriteJSON(w, http.StatusOK, role)
}
