package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/atlas-inventory/backend/internal/config"
	"github.com/atlas-inventory/backend/internal/db"
	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/atlas-inventory/backend/internal/middleware"
	"github.com/atlas-inventory/backend/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type AuthService struct {
	pool *pgxpool.Pool
	cfg  *config.Config
}

func NewAuthService(pool *pgxpool.Pool, cfg *config.Config) *AuthService {
	return &AuthService{pool: pool, cfg: cfg}
}

type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=1"`
}

type AuthTokensResponse struct {
	AccessToken  string       `json:"access_token"`
	RefreshToken string       `json:"refresh_token"`
	ExpiresIn    int64        `json:"expires_in"`
	User         domain.User  `json:"user"`
}

type RefreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

type ChangePasswordRequest struct {
	CurrentPassword string `json:"current_password" validate:"required"`
	NewPassword     string `json:"new_password" validate:"required,min=8,max=128"`
}

func (s *AuthService) Login(ctx context.Context, req LoginRequest, userAgent, ip string) (*AuthTokensResponse, error) {
	email := strings.ToLower(strings.TrimSpace(req.Email))
	var userID, orgID uuid.UUID
	var passwordHash, fullName string
	var isActive bool

	err := s.pool.QueryRow(ctx, `
		SELECT id, organization_id, password_hash, full_name, is_active
		FROM users
		WHERE LOWER(email) = $1
		LIMIT 1
	`, email).Scan(&userID, &orgID, &passwordHash, &fullName, &isActive)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, domain.NewUnauthorizedError("invalid email or password")
		}
		return nil, domain.NewInternalError("failed to verify user", err)
	}
	if !isActive {
		return nil, domain.NewForbiddenError("user account is deactivated; contact your administrator")
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		return nil, domain.NewUnauthorizedError("invalid email or password")
	}

	return s.issueSessionTokens(ctx, userID, orgID, email, userAgent, ip, true)
}

func (s *AuthService) Refresh(ctx context.Context, refreshToken, userAgent, ip string) (*AuthTokensResponse, error) {
	tokenHash := hashToken(refreshToken)
	var sessionID, userID uuid.UUID
	var expiresAt time.Time
	var revokedAt *time.Time

	err := s.pool.QueryRow(ctx, `
		SELECT id, user_id, expires_at, revoked_at
		FROM user_sessions
		WHERE refresh_token_hash = $1
	`, tokenHash).Scan(&sessionID, &userID, &expiresAt, &revokedAt)
	if err != nil {
		return nil, domain.NewUnauthorizedError("invalid refresh token")
	}
	if revokedAt != nil || time.Now().UTC().After(expiresAt) {
		return nil, domain.NewUnauthorizedError("refresh session expired or revoked")
	}

	var orgID uuid.UUID
	var email string
	var isActive bool
	err = s.pool.QueryRow(ctx, `
		SELECT organization_id, email, is_active FROM users WHERE id = $1
	`, userID).Scan(&orgID, &email, &isActive)
	if err != nil || !isActive {
		return nil, domain.NewUnauthorizedError("user account inactive")
	}

	// Rotate refresh token cleanly
	_, _ = s.pool.Exec(ctx, `UPDATE user_sessions SET revoked_at = NOW() WHERE id = $1`, sessionID)
	return s.issueSessionTokens(ctx, userID, orgID, email, userAgent, ip, false)
}

func (s *AuthService) Logout(ctx context.Context, auth *domain.AuthContext, refreshToken string) error {
	if strings.TrimSpace(refreshToken) != "" {
		tokenHash := hashToken(refreshToken)
		_, _ = s.pool.Exec(ctx, `UPDATE user_sessions SET revoked_at = NOW() WHERE refresh_token_hash = $1 AND user_id = $2`, tokenHash, auth.UserID)
	} else {
		_, _ = s.pool.Exec(ctx, `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, auth.UserID)
	}
	_ = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "LOGOUT", "USER", &auth.UserID, auth.Email, nil, nil)
	})
	return nil
}

func (s *AuthService) ChangePassword(ctx context.Context, auth *domain.AuthContext, req ChangePasswordRequest) error {
	var currentHash string
	if err := s.pool.QueryRow(ctx, `SELECT password_hash FROM users WHERE id = $1`, auth.UserID).Scan(&currentHash); err != nil {
		return domain.NewNotFoundError("user")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(currentHash), []byte(req.CurrentPassword)); err != nil {
		return domain.NewValidationError("current password is incorrect")
	}

	cost := s.cfg.BcryptCost
	if cost < 10 {
		cost = 12
	}
	newHash, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), cost)
	if err != nil {
		return domain.NewInternalError("failed to hash password", err)
	}

	return db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `UPDATE users SET password_hash = $1 WHERE id = $2`, string(newHash), auth.UserID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE user_sessions SET revoked_at = NOW() WHERE user_id = $1 AND revoked_at IS NULL`, auth.UserID); err != nil {
			return err
		}
		return repository.WriteAuditFromAuth(ctx, tx, auth, nil, "CHANGE_PASSWORD", "USER", &auth.UserID, auth.Email, nil, map[string]any{"password_changed": true})
	})
}

func (s *AuthService) GetMe(ctx context.Context, auth *domain.AuthContext) (*domain.User, error) {
	uSvc := NewUserService(s.pool, s.cfg)
	u, err := uSvc.GetUserByID(ctx, auth.OrganizationID, auth.UserID)
	if err != nil {
		return nil, err
	}
	perms := make([]string, 0, len(auth.Permissions))
	for k := range auth.Permissions {
		perms = append(perms, k)
	}
	u.Permissions = perms
	return u, nil
}

func (s *AuthService) issueSessionTokens(ctx context.Context, userID, orgID uuid.UUID, email, userAgent, ip string, updateLogin bool) (*AuthTokensResponse, error) {
	now := time.Now().UTC()
	accessClaims := middleware.AccessTokenClaims{
		UserID:         userID.String(),
		OrganizationID: orgID.String(),
		Email:          email,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(s.cfg.AccessTokenTTL)),
		},
	}
	accessTok, err := jwt.NewWithClaims(jwt.SigningMethodHS256, accessClaims).SignedString([]byte(s.cfg.JWTAccessSecret))
	if err != nil {
		return nil, domain.NewInternalError("failed to sign access token", err)
	}

	rawRefresh := generateOpaqueToken()
	refreshHash := hashToken(rawRefresh)
	refreshExp := now.Add(s.cfg.RefreshTokenTTL)

	err = db.WithTx(ctx, s.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO user_sessions (user_id, refresh_token_hash, user_agent, ip_address, expires_at)
			VALUES ($1, $2, $3, $4, $5)
		`, userID, refreshHash, userAgent, ip, refreshExp); err != nil {
			return err
		}
		if updateLogin {
			if _, err := tx.Exec(ctx, `UPDATE users SET last_login_at = NOW() WHERE id = $1`, userID); err != nil {
				return err
			}
			_ = repository.WriteAuditTx(ctx, tx, repository.AuditInput{
				OrganizationID: orgID,
				UserID:         &userID,
				Action:         "LOGIN",
				EntityType:     "USER",
				EntityID:       &userID,
				DocumentNumber: email,
				IPAddress:      ip,
			})
		}
		return nil
	})
	if err != nil {
		return nil, domain.NewInternalError("failed to persist session", err)
	}

	authCtx, err := middleware.LoadUserAuthContext(ctx, s.pool, userID)
	if err != nil {
		return nil, err
	}
	uSvc := NewUserService(s.pool, s.cfg)
	user, err := uSvc.GetUserByID(ctx, orgID, userID)
	if err != nil {
		return nil, err
	}
	perms := make([]string, 0, len(authCtx.Permissions))
	for k := range authCtx.Permissions {
		perms = append(perms, k)
	}
	user.Permissions = perms

	return &AuthTokensResponse{
		AccessToken:  accessTok,
		RefreshToken: rawRefresh,
		ExpiresIn:    int64(s.cfg.AccessTokenTTL.Seconds()),
		User:         *user,
	}, nil
}

func generateOpaqueToken() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func hashToken(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}
