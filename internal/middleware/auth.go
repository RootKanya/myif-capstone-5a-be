package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
)

type JWTClaims struct {
	Sub  int64  `json:"sub"`
	Role string `json:"role"`
	Name string `json:"name"`
	Exp  int64  `json:"exp"`
	Iat  int64  `json:"iat"`
}

func JWTSecret() []byte {
	sec := strings.TrimSpace(os.Getenv("JWT_SECRET"))
	if sec == "" {
		sec = "capstone-5a-dev-secret-change-in-prod"
	}
	return []byte(sec)
}

func SignHS256(claims JWTClaims, secret []byte) (string, error) {
	headerJSON := `{"alg":"HS256","typ":"JWT"}`
	payloadBytes, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	unsigned := enc.EncodeToString([]byte(headerJSON)) + "." + enc.EncodeToString(payloadBytes)
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(unsigned))
	sig := enc.EncodeToString(mac.Sum(nil))
	return unsigned + "." + sig, nil
}

func VerifyHS256(tokenStr string, secret []byte) (*JWTClaims, error) {
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		return nil, errors.New("malformed token")
	}
	unsigned := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, secret)
	mac.Write([]byte(unsigned))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if !hmac.Equal([]byte(parts[2]), []byte(expectedSig)) {
		return nil, errors.New("invalid signature")
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, err
	}
	var claims JWTClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, err
	}
	if claims.Exp <= time.Now().Unix() {
		return nil, errors.New("token expired")
	}
	if claims.Sub <= 0 || strings.TrimSpace(claims.Role) == "" {
		return nil, errors.New("invalid claims")
	}
	return &claims, nil
}

// Authenticate populates CtxUserIDKey and CtxUserRoleKey from Authorization: Bearer <token>.
// Public paths bypass header checks; invalid Bearer tokens immediately return 401.
func Authenticate(secret []byte) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodOptions ||
				r.URL.Path == "/healthz" ||
				r.URL.Path == "/docs" ||
				r.URL.Path == "/openapi.json" ||
				r.URL.Path == "/api/v1/auth/login" {
				next.ServeHTTP(w, r)
				return
			}

			authHeader := strings.TrimSpace(r.Header.Get("Authorization"))
			if authHeader == "" {
				next.ServeHTTP(w, r)
				return
			}

			parts := strings.SplitN(authHeader, " ", 2)
			if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
				writeJSONError(w, http.StatusUnauthorized, &domain.AppError{
					Code:    "TIDAK_TERAUTENTIKASI",
					Message: "Format header Authorization harus Bearer <token>",
				})
				return
			}

			claims, err := VerifyHS256(strings.TrimSpace(parts[1]), secret)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, &domain.AppError{
					Code:    "TIDAK_TERAUTENTIKASI",
					Message: "Token autentikasi tidak valid atau sudah kedaluwarsa",
				})
				return
			}

			ctx := context.WithValue(r.Context(), handler.CtxUserIDKey, claims.Sub)
			ctx = context.WithValue(ctx, handler.CtxUserRoleKey, strings.ToLower(strings.TrimSpace(claims.Role)))
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}
