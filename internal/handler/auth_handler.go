package handler

import (
	"database/sql"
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

type TokenSigner func(userID int64, role, nama string, exp time.Time) (string, error)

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
	Token     string            `json:"token"`
	ExpiresIn int               `json:"expires_in"`
	User      loginUserResponse `json:"user"`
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
	token, err := h.SignToken(u.ID, u.Role, u.Nama, time.Now().Add(ttl))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal membuat token sesi",
		})
		return
	}

	writeJSON(w, http.StatusOK, loginResponse{
		Token:     token,
		ExpiresIn: int(ttl.Seconds()),
		User:      u,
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
