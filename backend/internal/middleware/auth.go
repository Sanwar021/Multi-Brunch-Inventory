package middleware

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type AccessTokenClaims struct {
	UserID         string `json:"uid"`
	OrganizationID string `json:"oid"`
	Email          string `json:"email"`
	jwt.RegisteredClaims
}

type AuthMiddleware struct {
	pool          *pgxpool.Pool
	accessSecret  []byte
}

func NewAuthMiddleware(pool *pgxpool.Pool, accessSecret string) *AuthMiddleware {
	return &AuthMiddleware{
		pool:         pool,
		accessSecret: []byte(accessSecret),
	}
}

func (m *AuthMiddleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
		if !strings.HasPrefix(strings.ToLower(authHeader), "bearer ") {
			writeAuthError(w, http.StatusUnauthorized, domain.CodeUnauthorized, "missing or invalid authorization header")
			return
		}
		tokenStr := strings.TrimSpace(authHeader[7:])
		if tokenStr == "" {
			writeAuthError(w, http.StatusUnauthorized, domain.CodeUnauthorized, "empty access token")
			return
		}

		claims := &AccessTokenClaims{}
		token, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
			if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
				return nil, domain.NewUnauthorizedError("unexpected signing method")
			}
			return m.accessSecret, nil
		})
		if err != nil || !token.Valid {
			writeAuthError(w, http.StatusUnauthorized, domain.CodeUnauthorized, "invalid or expired access token")
			return
		}

		userID, err := uuid.Parse(claims.UserID)
		if err != nil {
			writeAuthError(w, http.StatusUnauthorized, domain.CodeUnauthorized, "invalid token user id")
			return
		}

		authCtx, err := LoadUserAuthContext(r.Context(), m.pool, userID)
		if err != nil {
			writeAuthError(w, http.StatusUnauthorized, domain.CodeUnauthorized, "user session is inactive or unauthorized")
			return
		}
		authCtx.CorrelationID = GetCorrelationID(r.Context())
		authCtx.IPAddress = ExtractClientIP(r)

		next.ServeHTTP(w, r.WithContext(WithAuthContext(r.Context(), authCtx)))
	})
}

// LoadUserAuthContext resolves live user active status, role permissions, and branch isolation rules from PostgreSQL.
func LoadUserAuthContext(ctx context.Context, pool *pgxpool.Pool, userID uuid.UUID) (*domain.AuthContext, error) {
	var auth domain.AuthContext
	var isActive bool
	err := pool.QueryRow(ctx, `
		SELECT id, organization_id, email, full_name, all_branches_access, is_active
		FROM users
		WHERE id = $1
	`, userID).Scan(&auth.UserID, &auth.OrganizationID, &auth.Email, &auth.FullName, &auth.AllBranchesAccess, &isActive)
	if err != nil || !isActive {
		return nil, domain.NewUnauthorizedError("account not found or inactive")
	}

	auth.Permissions = make(map[string]bool)
	auth.AllowedBranchMap = make(map[uuid.UUID]bool)

	roleRows, err := pool.Query(ctx, `
		SELECT DISTINCT r.slug, p.code
		FROM user_roles ur
		JOIN roles r ON r.id = ur.role_id
		LEFT JOIN role_permissions rp ON rp.role_id = r.id
		LEFT JOIN permissions p ON p.id = rp.permission_id
		WHERE ur.user_id = $1
	`, userID)
	if err != nil {
		return nil, err
	}
	defer roleRows.Close()

	roleSet := make(map[string]bool)
	for roleRows.Next() {
		var roleSlug string
		var permCode *string
		if err := roleRows.Scan(&roleSlug, &permCode); err != nil {
			return nil, err
		}
		if !roleSet[roleSlug] {
			roleSet[roleSlug] = true
			auth.Roles = append(auth.Roles, roleSlug)
		}
		if permCode != nil && *permCode != "" {
			auth.Permissions[*permCode] = true
		}
	}
	if err := roleRows.Err(); err != nil {
		return nil, err
	}

	if auth.AllBranchesAccess {
		bRows, err := pool.Query(ctx, `SELECT id FROM branches WHERE organization_id = $1`, auth.OrganizationID)
		if err != nil {
			return nil, err
		}
		defer bRows.Close()
		for bRows.Next() {
			var bid uuid.UUID
			if err := bRows.Scan(&bid); err != nil {
				return nil, err
			}
			auth.AllowedBranchIDs = append(auth.AllowedBranchIDs, bid)
			auth.AllowedBranchMap[bid] = true
		}
	} else {
		bRows, err := pool.Query(ctx, `
			SELECT uba.branch_id
			FROM user_branch_access uba
			JOIN branches b ON b.id = uba.branch_id
			WHERE uba.user_id = $1 AND b.organization_id = $2
		`, userID, auth.OrganizationID)
		if err != nil {
			return nil, err
		}
		defer bRows.Close()
		for bRows.Next() {
			var bid uuid.UUID
			if err := bRows.Scan(&bid); err != nil {
				return nil, err
			}
			auth.AllowedBranchIDs = append(auth.AllowedBranchIDs, bid)
			auth.AllowedBranchMap[bid] = true
		}
	}

	return &auth, nil
}

func RequirePermission(code string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := GetAuthContext(r.Context())
			if auth == nil || !auth.HasPermission(code) {
				writeAuthError(w, http.StatusForbidden, domain.CodeForbidden, "you do not have permission ("+code+") to perform this action")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func RequireAnyPermission(codes ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			auth := GetAuthContext(r.Context())
			if auth != nil {
				for _, c := range codes {
					if auth.HasPermission(c) {
						next.ServeHTTP(w, r)
						return
					}
				}
			}
			writeAuthError(w, http.StatusForbidden, domain.CodeForbidden, "insufficient permissions to access this resource")
		})
	}
}

func writeAuthError(w http.ResponseWriter, status int, code domain.ErrorCode, msg string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"error": map[string]any{
			"code":    code,
			"message": msg,
		},
	})
}
