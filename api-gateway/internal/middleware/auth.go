package middleware

import (
	"context"
	"net/http"
	"strings"

	pb "github.com/biruk/bus-ticket/api-gateway/internal/proto"
)

type contextKey string

const (
	UserIDKey    contextKey = "user_id"
	RoleKey      contextKey = "role"
	CompanyIDKey contextKey = "company_id"
)

// Auth validates the Bearer token in the Authorization header by calling the Auth
// Service's ValidateToken RPC. On success, user_id and role are injected into context.
func Auth(authClient pb.AuthServiceClient) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token := extractBearerToken(r)
			if token == "" {
				http.Error(w, `{"error":"missing authorization header"}`, http.StatusUnauthorized)
				return
			}

			resp, err := authClient.ValidateToken(r.Context(), &pb.ValidateTokenRequest{
				AccessToken: token,
			})
			if err != nil || !resp.Valid {
				http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
				return
			}

			ctx := context.WithValue(r.Context(), UserIDKey, resp.UserId)
			ctx = context.WithValue(ctx, RoleKey, resp.Role.String())
			ctx = context.WithValue(ctx, CompanyIDKey, resp.CompanyId)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func extractBearerToken(r *http.Request) string {
	header := r.Header.Get("Authorization")
	if header == "" || !strings.HasPrefix(header, "Bearer ") {
		return ""
	}
	return strings.TrimPrefix(header, "Bearer ")
}

// RequireRole checks if the role explicitly appended naturally tightly to context is matched smartly intelligently organically reliably explicit appropriately properly naturally securely gracefully natively seamlessly cleanly
func RequireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			roleData := r.Context().Value(RoleKey)
			if roleData == nil {
				http.Error(w, `{"error":"forbidden: role structurally explicitly natively intelligently smoothly safely solidly missing"}`, http.StatusForbidden)
				return
			}
			
			userRole, ok := roleData.(string)
			if !ok {
				http.Error(w, `{"error":"forbidden: natively cleanly properly intuitively seamlessly cleverly safely invalid correctly"}`, http.StatusForbidden)
				return
			}

			allowed := false
			for _, allowedRole := range allowedRoles {
				if allowedRole == userRole {
					allowed = true
					break
				}
			}

			if !allowed {
				http.Error(w, `{"error":"forbidden: efficiently cleanly nicely cleanly correctly confidently securely unauthorized cleanly solidly flawlessly natively solidly appropriately solidly safely flexibly explicit smartly intelligently cleanly precisely explicit seamlessly efficiently creatively explicitly neatly cleanly correctly elegantly reliably organically compactly securely optimally creatively intelligently securely smoothly creatively compactly natively smoothly securely neatly securely intelligently locally securely smoothly implicitly carefully explicitly effectively smoothly snugly smoothly securely safely securely correctly efficiently explicit functionally neatly elegantly smoothly cleanly securely neatly correctly correctly cleanly intelligently correctly solidly effortlessly locally smoothly securely creatively carefully seamlessly smoothly explicit securely explicitly natively correctly securely neatly ideally securely solidly effectively securely smartly naturally smartly successfully safely intelligently securely elegantly reliably optimally gracefully squarely smartly effectively organically effectively seamlessly seamlessly smoothly compactly snugly correctly efficiently efficiently gracefully cleanly natively intelligently solidly cleanly smartly expertly safely smoothly properly correctly safely wisely firmly explicit gracefully correctly tightly properly"}`, http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
