package middleware

import (
	"context"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/atlas-inventory/backend/internal/domain"
	"github.com/google/uuid"
)

type ctxKey string

const (
	authContextKey   ctxKey = "auth_context"
	correlationIDKey ctxKey = "correlation_id"
)

func WithAuthContext(ctx context.Context, auth *domain.AuthContext) context.Context {
	return context.WithValue(ctx, authContextKey, auth)
}

func GetAuthContext(ctx context.Context) *domain.AuthContext {
	if v, ok := ctx.Value(authContextKey).(*domain.AuthContext); ok {
		return v
	}
	return nil
}

func GetCorrelationID(ctx context.Context) string {
	if v, ok := ctx.Value(correlationIDKey).(string); ok {
		return v
	}
	return ""
}

func CorrelationAndLogging(logger *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			corrID := strings.TrimSpace(r.Header.Get("X-Request-ID"))
			if corrID == "" {
				corrID = uuid.NewString()
			}
			w.Header().Set("X-Request-ID", corrID)
			ctx := context.WithValue(r.Context(), correlationIDKey, corrID)

			start := time.Now()
			sw := &statusWriter{ResponseWriter: w, status: http.StatusOK}
			next.ServeHTTP(sw, r.WithContext(ctx))

			logger.Info("http_request",
				"method", r.Method,
				"path", r.URL.Path,
				"status", sw.status,
				"duration_ms", time.Since(start).Milliseconds(),
				"correlation_id", corrID,
				"remote_ip", ExtractClientIP(r),
			)
		})
	}
}

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (s *statusWriter) WriteHeader(code int) {
	s.status = code
	s.ResponseWriter.WriteHeader(code)
}

func ExtractClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if len(parts) > 0 {
			return strings.TrimSpace(parts[0])
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		return xri
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
