package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/atlas-inventory/backend/internal/config"
	"github.com/atlas-inventory/backend/internal/db"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/repository"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type UserService struct {
	pool *pgxpool.Pool
	cfg  *config.Config
}

func NewUserService(pool *pgxpool.Pool, cfg *config.Config) *UserService {
	return &UserService{pool: pool, cfg: cfg}
}

type CreateUserRequest struct {
	Email             string      `json:"email" validate:"required,email"`
	Password          string      `json:"password" validate:"required,min=8,max=128"`
	FullName          string      `json:"full_name" validate:"required,min=2,max=200"`
	Phone             string      `json:"phone"`
	JobTitle          string      `json:"job_title"`
	AllBranchesAccess bool        `json:"all_branches_access"`
	IsActive          *bool       `json:"is_active"`
	RoleIDs           []uuid.UUID `json:"role_ids" validate:"required,min=1"`
	BranchIDs         []uuid.UUID `json:"branch_ids"`
}

type UpdateUserRequest struct {
	FullName          string      `json:"full_name" validate:"required,min=2,max=200"`
	Phone             string      `json:"phone"`
	JobTitle          string      `json:"job_title"`
	AllBranchesAccess bool        `json:"all_branches_access"`
	IsActive          bool        `json:"is_active"`
	RoleIDs           []uuid.UUID `json:"role_ids" validate:"required,min=1"`
	BranchIDs         []uuid.UUID `json:"branch_ids"`
	ResetPassword     string      `json:"reset_password,omitempty" validate:"omitempty,min=8,max=128"`
}

func (s *UserService) ListUsers(ctx context.Context, orgID uuid.UUID, p domain.PaginationParams) (domain.PageResult[domain.User], error) {
	p.Normalize()
	where := "u.organization_id = $1"
	args := []any{orgID}
	idx := 2
	if p.Search != "" {
		where += fmt.Sprintf(" AND (u.full_name ILIKE $%d OR u.email ILIKE $%d OR u.job_title ILIKE $%d)", idx, idx, idx)
		args = append(args, "%"+p.Search+"%")
		idx++
	}

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT COUNT(*) FROM users u WHERE "+where, args...).Scan(&total); err != nil {
		return domain.PageResult[domain.User]{}, err
	}

	q := fmt.Sprintf(`
		SELECT u.id, u.organization_id, u.email, u.full_name, u.phone, u.job_title,
			u.all_branches_access, u.is_active, u.last_login_at, u.created_at, u.updated_at
		FROM users u
		WHERE %s
		ORDER BY u.created_at DESC
		LIMIT $%d OFFSET $%d
	`, where, idx, idx+1)
	args = append(args, p.PageSize, p.Offset())

	rows, err := s.pool.Query(ctx, q, args...)
	if err != nil {
		return domain.PageResult[domain.User]{}, err
	}
	defer rows.Close()

	var users []domain.User
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.ID, &u.OrganizationID, &u.Email, &u.FullName, &u.Phone, &u.JobTitle,
			&u.AllBranchesAccess, &u.IsActive, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt); err != nil {
			return domain.PageResult[domain.User]{}, err
		}
		users = append(users, u)
	}
	if err := rows.Err(); err != nil {
		return domain.PageResult[domain.User]{}, err
	}

	for i := range users {
		if err := s.hydrateUserRelations(ctx, &users[i]); err != nil {
			return domain.PageResult[domain.User]{}, err
		}
	}
	return domain.NewPageResult(users, total, p.Page, p.PageSize), nil
}

func (s *UserService) GetUserByID(ctx context.Context, orgID, userID uuid.UUID) (*domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT id, organization_id, email, full_name, phone, job_title,
			all_branches_access, is_active, last_login_at, created_at, updated_at
		FROM users
		WHERE id = $1 AND organization_id = $2
	`, userID, orgID).Scan(&u.ID, &u.OrganizationID, &u.Email, &u.FullName, &u.Phone, &u.JobTitle,
		&u.AllBranchesAccess, &u.IsActive, &u.LastLoginAt, &u.CreatedAt, &u.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("user")
		}
		return nil, err
	}
	if err := s.hydrateUserRelations(ctx, &u); err != nil {
		return nil, err
	}
	return &u, nil
}

func (s *UserService) hydrateUserRelations(ctx context.Context, u *domain.User) error {
	rRows, err := s.pool.Query(ctx, `
		SELECT r.id, r.slug, r.name
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		WHERE ur.user_id = $1
		ORDER BY r.name
	`, u.ID)
	if err != nil {
		return err
	}
	defer rRows.Close()
	u.Roles = []domain.RoleBrief{}
	for rRows.Next() {
		var rb domain.RoleBrief
		if err := rRows.Scan(&rb.ID, &rb.Slug, &rb.Name); err != nil {
			return err
		}
		u.Roles = append(u.Roles, rb)
	}

	bRows, err := s.pool.Query(ctx, `SELECT branch_id FROM user_branch_access WHERE user_id = $1`, u.ID)
	if err != nil {
		return err
	}
	defer bRows.Close()
	u.BranchIDs = []uuid.UUID{}
	for bRows.Next() {
		var bid uuid.UUID
		if err := bRows.Scan(&bid); err != nil {
			return err
		}
		u.BranchIDs = append(u.BranchIDs, bid)
	}
	return nil
}

func (s *UserService) CreateUser(ctx context.Context, auth *domain.AuthContext, req CreateUserRequest) (*domain.User, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	isActive := true
	if req.IsActive != nil {
		isActive = *req.IsActive
	}
	if !req.AllBranchesAccess && len(req.BranchIDs) == 0 {
		return nil, domain.NewValidationError("at least one branch assignment is required when all_branches_access is false")
	}

	cost := s.cfg.BcryptCost
	if cost < 10 {
		cost = 12
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), cost)
	if err != nil {
		return nil, domain.NewInternalError("failed to hash password", err)
	}

	var newID uuid.UUID
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO users (organization_id, email, password_hash, full_name, phone, job_title, all_branches_access, is_active)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
			RETURNING id
		`, auth.OrganizationID, email, string(hash), strings.TrimSpace(req.FullName), req.Phone, req.JobTitle, req.AllBranchesAccess, isActive).Scan(&newID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "a user with this email already exists")
			}
			return err
		}

		for _, rid := range req.RoleIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, newID, rid); err != nil {
				return err
			}
		}
		for _, bid := range req.BranchIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO user_branch_access (user_id, branch_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, newID, bid); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "CREATE", "USER", &newID, email, nil, map[string]any{
			"email": email, "full_name": req.FullName, "all_branches_access": req.AllBranchesAccess, "branch_ids": req.BranchIDs,
		})
	})
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, auth.OrganizationID, newID)
}

func (s *UserService) UpdateUser(ctx context.Context, auth *domain.AuthContext, userID uuid.UUID, req UpdateUserRequest) (*domain.User, error) {
	existing, err := s.GetUserByID(ctx, auth.OrganizationID, userID)
	if err != nil {
		return nil, err
	}
	if !req.AllBranchesAccess && len(req.BranchIDs) == 0 {
		return nil, domain.NewValidationError("at least one branch assignment is required when all_branches_access is false")
	}

	var resetHash string
	if strings.TrimSpace(req.ResetPassword) != "" {
		cost := s.cfg.BcryptCost
		if cost < 10 {
			cost = 12
		}
		h, err := bcrypt.GenerateFromPassword([]byte(req.ResetPassword), cost)
		if err != nil {
			return nil, domain.NewInternalError("failed to hash password", err)
		}
		resetHash = string(h)
	}

	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if resetHash != "" {
			if _, err := tx.Exec(ctx, `
				UPDATE users SET full_name=$1, phone=$2, job_title=$3, all_branches_access=$4, is_active=$5, password_hash=$6
				WHERE id=$7 AND organization_id=$8
			`, req.FullName, req.Phone, req.JobTitle, req.AllBranchesAccess, req.IsActive, resetHash, userID, auth.OrganizationID); err != nil {
				return err
			}
		} else {
			if _, err := tx.Exec(ctx, `
				UPDATE users SET full_name=$1, phone=$2, job_title=$3, all_branches_access=$4, is_active=$5
				WHERE id=$6 AND organization_id=$7
			`, req.FullName, req.Phone, req.JobTitle, req.AllBranchesAccess, req.IsActive, userID, auth.OrganizationID); err != nil {
				return err
			}
		}

		if !req.IsActive || resetHash != "" {
			_, _ = tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
		}

		if _, err := tx.Exec(ctx, `DELETE FROM user_roles WHERE user_id = $1`, userID); err != nil {
			return err
		}
		for _, rid := range req.RoleIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO user_roles (user_id, role_id) VALUES ($1, $2)`, userID, rid); err != nil {
				return err
			}
		}
		if _, err := tx.Exec(ctx, `DELETE FROM user_branch_access WHERE user_id = $1`, userID); err != nil {
			return err
		}
		for _, bid := range req.BranchIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO user_branch_access (user_id, branch_id) VALUES ($1, $2)`, userID, bid); err != nil {
				return err
			}
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "UPDATE", "USER", &userID, existing.Email, existing, req)
	})
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, auth.OrganizationID, userID)
}

func (s *UserService) SetUserActive(ctx context.Context, auth *domain.AuthContext, userID uuid.UUID, active bool) (*domain.User, error) {
	if userID == auth.UserID && !active {
		return nil, domain.NewValidationError("you cannot deactivate your own account")
	}
	existing, err := s.GetUserByID(ctx, auth.OrganizationID, userID)
	if err != nil {
		return nil, err
	}
	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET is_active = $1 WHERE id = $2 AND organization_id = $3`, active, userID, auth.OrganizationID); err != nil {
			return err
		}
		if !active {
			_, _ = tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, userID)
		}
		action := "ACTIVATE"
		if !active {
			action = "DEACTIVATE"
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, action, "USER", &userID, existing.Email, map[string]bool{"is_active": existing.IsActive}, map[string]bool{"is_active": active})
	})
	if err != nil {
		return nil, err
	}
	return s.GetUserByID(ctx, auth.OrganizationID, userID)
}

// Roles & Permissions

type RoleRequest struct {
	Slug        string   `json:"slug" validate:"required,min=2,max=60"`
	Name        string   `json:"name" validate:"required,min=2,max=120"`
	Description string   `json:"description"`
	Permissions []string `json:"permissions" validate:"required"`
}

func (s *UserService) ListPermissions(ctx context.Context) ([]domain.Permission, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, code, resource, action, description FROM permissions ORDER BY resource, action`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var perms []domain.Permission
	for rows.Next() {
		var p domain.Permission
		if err := rows.Scan(&p.ID, &p.Code, &p.Resource, &p.Action, &p.Description); err != nil {
			return nil, err
		}
		perms = append(perms, p)
	}
	return perms, rows.Err()
}

func (s *UserService) ListRoles(ctx context.Context, orgID uuid.UUID) ([]domain.Role, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, organization_id, slug, name, description, is_system, created_at, updated_at
		FROM roles
		WHERE organization_id = $1
		ORDER BY is_system DESC, name ASC
	`, orgID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var roles []domain.Role
	for rows.Next() {
		var r domain.Role
		if err := rows.Scan(&r.ID, &r.OrganizationID, &r.Slug, &r.Name, &r.Description, &r.IsSystem, &r.CreatedAt, &r.UpdatedAt); err != nil {
			return nil, err
		}
		roles = append(roles, r)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range roles {
		pRows, err := s.pool.Query(ctx, `
			SELECT p.code FROM role_permissions rp
			JOIN permissions p ON p.id = rp.permission_id
			WHERE rp.role_id = $1 ORDER BY p.code
		`, roles[i].ID)
		if err != nil {
			return nil, err
		}
		roles[i].Permissions = []string{}
		for pRows.Next() {
			var code string
			if err := pRows.Scan(&code); err != nil {
				pRows.Close()
				return nil, err
			}
			roles[i].Permissions = append(roles[i].Permissions, code)
		}
		pRows.Close()
	}
	return roles, nil
}

func (s *UserService) CreateRole(ctx context.Context, auth *domain.AuthContext, req RoleRequest) (*domain.Role, error) {
	slug := strings.ToLower(strings.TrimSpace(req.Slug))
	var roleID uuid.UUID
	err := db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO roles (organization_id, slug, name, description, is_system)
			VALUES ($1, $2, $3, $4, FALSE)
			RETURNING id
		`, auth.OrganizationID, slug, req.Name, req.Description).Scan(&roleID); err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" {
				return domain.NewConflictError(domain.CodeConflict, "role slug already exists")
			}
			return err
		}
		if err := s.syncRolePermissionsTx(ctx, tx, roleID, req.Permissions); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "CREATE", "ROLE", &roleID, slug, nil, req)
	})
	if err != nil {
		return nil, err
	}
	roles, err := s.ListRoles(ctx, auth.OrganizationID)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		if r.ID == roleID {
			return &r, nil
		}
	}
	return nil, domain.NewNotFoundError("role")
}

func (s *UserService) UpdateRole(ctx context.Context, auth *domain.AuthContext, roleID uuid.UUID, req RoleRequest) (*domain.Role, error) {
	var oldName string
	var isSystem bool
	err := s.pool.QueryRow(ctx, `SELECT name, is_system FROM roles WHERE id = $1 AND organization_id = $2`, roleID, auth.OrganizationID).Scan(&oldName, &isSystem)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewNotFoundError("role")
		}
		return nil, err
	}

	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE roles SET name = $1, description = $2 WHERE id = $3`, req.Name, req.Description, roleID); err != nil {
			return err
		}
		if err := s.syncRolePermissionsTx(ctx, tx, roleID, req.Permissions); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "UPDATE", "ROLE", &roleID, req.Name, map[string]any{"name": oldName}, req)
	})
	if err != nil {
		return nil, err
	}
	roles, err := s.ListRoles(ctx, auth.OrganizationID)
	if err != nil {
		return nil, err
	}
	for _, r := range roles {
		if r.ID == roleID {
			return &r, nil
		}
	}
	return nil, domain.NewNotFoundError("role")
}

func (s *UserService) syncRolePermissionsTx(ctx context.Context, tx pgx.Tx, roleID uuid.UUID, codes []string) error {
	if _, err := tx.Exec(ctx, `DELETE FROM role_permissions WHERE role_id = $1`, roleID); err != nil {
		return err
	}
	if len(codes) == 0 {
		return nil
	}
	_, err := tx.Exec(ctx, `
		INSERT INTO role_permissions (role_id, permission_id)
		SELECT $1, id FROM permissions WHERE code = ANY($2)
	`, roleID, codes)
	return err
}
