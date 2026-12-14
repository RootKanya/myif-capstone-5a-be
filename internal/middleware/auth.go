package middleware

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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
	Jti  string `json:"jti,omitempty"`
	Exp  int64  `json:"exp"`
	Iat  int64  `json:"iat"`
}

type TokenRevocationChecker func(context.Context, string) (bool, error)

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

// Authenticate reads an access token from a Bearer header or the access_token cookie.
func Authenticate(secret []byte, checkRevoked TokenRevocationChecker) func(http.Handler) http.Handler {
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

			token, err := requestToken(r)
			if err != nil {
				writeJSONError(w, http.StatusUnauthorized, &domain.AppError{
					Code:    "TIDAK_TERAUTENTIKASI",
					Message: "Format header Authorization harus Bearer <token>",
				})
				return
			}
			if token == "" {
				next.ServeHTTP(w, r)
				return
			}
			claims, err := VerifyHS256(token, secret)
			if err != nil {
				if r.URL.Path == "/api/v1/auth/logout" {
					next.ServeHTTP(w, r)
					return
				}
				writeJSONError(w, http.StatusUnauthorized, &domain.AppError{
					Code:    "TIDAK_TERAUTENTIKASI",
					Message: "Token autentikasi tidak valid atau sudah kedaluwarsa",
				})
				return
			}
			tokenHash := tokenFingerprint(token)
			if checkRevoked != nil {
				revoked, checkErr := checkRevoked(r.Context(), tokenHash)
				if checkErr != nil {
					writeJSONError(w, http.StatusInternalServerError, &domain.AppError{
						Code:    "KESALAHAN_INTERNAL",
						Message: "Gagal memeriksa sesi autentikasi",
					})
					return
				}
				if revoked {
					if r.URL.Path == "/api/v1/auth/logout" {
						next.ServeHTTP(w, r)
						return
					}
					writeJSONError(w, http.StatusUnauthorized, &domain.AppError{
						Code:    "TIDAK_TERAUTENTIKASI",
						Message: "Sesi sudah diakhiri",
					})
					return
				}
			}

			ctx := context.WithValue(r.Context(), handler.CtxUserIDKey, claims.Sub)
			ctx = context.WithValue(ctx, handler.CtxUserRoleKey, strings.ToLower(strings.TrimSpace(claims.Role)))
			ctx = context.WithValue(ctx, handler.CtxTokenHashKey, tokenHash)
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}
}

func requestToken(r *http.Request) (string, error) {
	if header := strings.TrimSpace(r.Header.Get("Authorization")); header != "" {
		parts := strings.SplitN(header, " ", 2)
		if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") || strings.TrimSpace(parts[1]) == "" {
			return "", errors.New("invalid authorization header")
		}
		return strings.TrimSpace(parts[1]), nil
	}
	cookie, err := r.Cookie("access_token")
	if errors.Is(err, http.ErrNoCookie) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(cookie.Value), nil
}

func tokenFingerprint(token string) string {
	hash := sha256.Sum256([]byte(token))
	return hex.EncodeToString(hash[:])
}
