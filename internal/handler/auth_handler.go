package handler

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

type TokenSigner func(userID int64, role, nama, sessionID string, exp time.Time) (string, error)

type AuthHandler struct {
	DB        *sql.DB
	SignToken TokenSigner

	mu       sync.Mutex
	attempts map[string][]time.Time
}

func NewAuthHandler(db *sql.DB, signer TokenSigner) *AuthHandler {
	return &AuthHandler{
		DB:        db,
		SignToken: signer,
		attempts:  make(map[string][]time.Time),
	}
}

func (h *AuthHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/auth/login", h.HandleLogin)
	mux.HandleFunc("GET /api/v1/auth/me", h.HandleMe)
	mux.HandleFunc("POST /api/v1/auth/logout", h.HandleLogout)
}

type loginRequest struct {
	Identifier string `json:"identifier"`
	Email      string `json:"email"`
	Password   string `json:"password"`
}

type loginUserResponse struct {
	ID         int64   `json:"id"`
	Identifier string  `json:"identifier"`
	Nama       string  `json:"nama"`
	Email      *string `json:"email,omitempty"`
	Role       string  `json:"role"`
}

type loginResponse struct {
	User loginUserResponse `json:"user"`
}

func (h *AuthHandler) HandleLogin(w http.ResponseWriter, r *http.Request) {
	clientKey := clientIPFromReq(r)
	if h.isRateLimited(clientKey) {
		writeJSON(w, http.StatusTooManyRequests, domain.AppError{
			Code:    "TOO_MANY_REQUESTS",
			Message: "Terlalu banyak percobaan login gagal. Coba lagi dalam beberapa menit.",
		})
		return
	}

	var req loginRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Format JSON login tidak valid"))
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Body JSON hanya boleh memuat satu objek"))
		return
	}

	idInput := strings.TrimSpace(req.Identifier)
	if idInput == "" {
		idInput = strings.TrimSpace(req.Email)
	}
	if idInput == "" || req.Password == "" {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("identifier dan password wajib diisi"))
		return
	}

	var u loginUserResponse
	var passwordHash string
	err := h.DB.QueryRowContext(r.Context(), `
		SELECT id, identifier, nama, email, role, password_hash
		FROM users
		WHERE identifier = $1 OR LOWER(email) = LOWER($1)
		LIMIT 1`, idInput).Scan(&u.ID, &u.Identifier, &u.Nama, &u.Email, &u.Role, &passwordHash)
	if errors.Is(err, sql.ErrNoRows) {
		h.recordFailure(clientKey)
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "KREDENSIAL_TIDAK_VALID",
			Message: "Identifier atau password salah",
		})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Terjadi kesalahan saat memverifikasi akun",
		})
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(req.Password)); err != nil {
		h.recordFailure(clientKey)
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "KREDENSIAL_TIDAK_VALID",
			Message: "Identifier atau password salah",
		})
		return
	}

	h.clearFailures(clientKey)
	ttl := 12 * time.Hour
	var sessionBytes [16]byte
	if _, err := rand.Read(sessionBytes[:]); err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal membuat sesi login",
		})
		return
	}
	token, err := h.SignToken(u.ID, u.Role, u.Nama, hex.EncodeToString(sessionBytes[:]), time.Now().Add(ttl))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal membuat token sesi",
		})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    token,
		Path:     "/",
		Expires:  time.Now().Add(ttl),
		MaxAge:   int(ttl.Seconds()),
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})

	writeJSON(w, http.StatusOK, loginResponse{
		User: u,
	})
}

func (h *AuthHandler) HandleMe(w http.ResponseWriter, r *http.Request) {
	userID, ok := r.Context().Value(CtxUserIDKey).(int64)
	if !ok || userID < 1 {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}

	var user loginUserResponse
	err := h.DB.QueryRowContext(r.Context(), `
		SELECT id, identifier, nama, email, role
		FROM users WHERE id = $1`, userID,
	).Scan(&user.ID, &user.Identifier, &user.Nama, &user.Email, &user.Role)
	if errors.Is(err, sql.ErrNoRows) {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Akun untuk token ini tidak ditemukan",
		})
		return
	}
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal mengambil data pengguna",
		})
		return
	}
	writeJSON(w, http.StatusOK, loginResponse{User: user})
}

func (h *AuthHandler) HandleLogout(w http.ResponseWriter, r *http.Request) {
	clearAccessCookie(w, r)

	userID, _ := r.Context().Value(CtxUserIDKey).(int64)
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	tokenHash, _ := r.Context().Value(CtxTokenHashKey).(string)
	if tokenHash != "" {
		_, err := h.DB.ExecContext(r.Context(), `
			INSERT INTO security_audit_logs (actor_id, role, event_type, resource, reason, metadata, created_at)
			VALUES (NULLIF($1, 0), NULLIF($2, ''), 'auth_logout', '/api/v1/auth/logout', 'user_logout', jsonb_build_object('token_hash', $3), NOW())`,
			userID, role, tokenHash,
		)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, domain.AppError{
				Code:    "KESALAHAN_INTERNAL",
				Message: "Gagal mengakhiri sesi",
			})
			return
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

func clearAccessCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     "access_token",
		Value:    "",
		Path:     "/",
		Expires:  time.Unix(1, 0),
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
	})
}

func (h *AuthHandler) isRateLimited(key string) bool {
	h.mu.Lock()
	defer h.mu.Unlock()
	cutoff := time.Now().Add(-5 * time.Minute)
	recent := h.attempts[key][:0]
	for _, ts := range h.attempts[key] {
		if ts.After(cutoff) {
			recent = append(recent, ts)
		}
	}
	h.attempts[key] = recent
	return len(recent) >= 5
}

func (h *AuthHandler) recordFailure(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.attempts[key] = append(h.attempts[key], time.Now())
}

func (h *AuthHandler) clearFailures(key string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.attempts, key)
}

func clientIPFromReq(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		return strings.TrimSpace(strings.Split(xff, ",")[0])
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err == nil {
		return host
	}
	return r.RemoteAddr
}
