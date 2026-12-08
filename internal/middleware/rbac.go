package middleware

import (
	"encoding/json"
	"net"
	"net/http"
	"strconv"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

// RequireRoles enforces the RBAC matrix at the HTTP middleware boundary.
// Unauthenticated requests receive 401; unauthorized roles receive 403 before business logic runs,
// and every denial is recorded via SecurityAuditService.
func RequireRoles(audit *service.SecurityAuditService, allowedRoles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedRoles))
	for _, r := range allowedRoles {
		allowed[strings.ToLower(strings.TrimSpace(r))] = struct{}{}
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			role, _ := r.Context().Value(handler.CtxUserRoleKey).(string)
			role = strings.ToLower(strings.TrimSpace(role))
			actorID := extractActorID(r)

			if role == "" {
				if audit != nil {
					audit.RecordAccessDenied(r.Context(), service.SecurityAuditEvent{
						EventType:  "unauthenticated_access",
						ActorID:    actorID,
						Method:     r.Method,
						Resource:   r.URL.Path,
						StatusCode: http.StatusUnauthorized,
						Reason:     "missing_authentication",
						ClientIP:   extractClientIP(r),
					})
				}
				writeJSONError(w, http.StatusUnauthorized, &domain.AppError{
					Code:    "TIDAK_TERAUTENTIKASI",
					Message: "Token autentikasi tidak valid atau tidak ditemukan",
				})
				return
			}

			if _, ok := allowed[role]; !ok {
				if audit != nil {
					audit.RecordAccessDenied(r.Context(), service.SecurityAuditEvent{
						EventType:  "rbac_violation",
						ActorID:    actorID,
						ActorRole:  role,
						Method:     r.Method,
						Resource:   r.URL.Path,
						StatusCode: http.StatusForbidden,
						Reason:     "role_not_permitted",
						ClientIP:   extractClientIP(r),
					})
				}
				writeJSONError(w, http.StatusForbidden, domain.NewForbiddenError("Peran Anda tidak memiliki izin untuk mengakses endpoint ini"))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// WriteUniformNotFound writes a byte-for-byte identical 404 JSON payload for both
// non-existent resources and IDOR/anti-enumeration denials, recording an audit event.
func WriteUniformNotFound(w http.ResponseWriter, r *http.Request, audit *service.SecurityAuditService, reason string) {
	role, _ := r.Context().Value(handler.CtxUserRoleKey).(string)
	if audit != nil {
		audit.RecordAccessDenied(r.Context(), service.SecurityAuditEvent{
			EventType:  "anti_enumeration_not_found",
			ActorID:    extractActorID(r),
			ActorRole:  role,
			Method:     r.Method,
			Resource:   r.URL.Path,
			StatusCode: http.StatusNotFound,
			Reason:     reason,
			ClientIP:   extractClientIP(r),
		})
	}
	appErr := domain.NewNotFoundError("Data tidak ditemukan")
	writeJSONError(w, appErr.HTTPStatus, appErr)
}

func writeJSONError(w http.ResponseWriter, status int, appErr *domain.AppError) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(appErr)
}

func extractActorID(r *http.Request) int64 {
	raw := r.Context().Value(handler.CtxUserIDKey)
	switch v := raw.(type) {
	case int64:
		return v
	case int:
		return int64(v)
	case string:
		id, _ := strconv.ParseInt(v, 10, 64)
		return id
	default:
		return 0
	}
}

func extractClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		return strings.TrimSpace(parts[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
