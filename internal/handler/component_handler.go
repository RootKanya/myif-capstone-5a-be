package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type ContextKey string

const (
	CtxUserIDKey    ContextKey = "user_id"
	CtxUserRoleKey  ContextKey = "role"
	CtxTokenHashKey ContextKey = "token_hash"
)

type ComponentHandler struct {
	RubricService *service.RubricService
}

func NewComponentHandler(rubricService *service.RubricService) *ComponentHandler {
	return &ComponentHandler{RubricService: rubricService}
}

func (h *ComponentHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/components", h.HandleCreateComponent)
}

func (h *ComponentHandler) HandleCreateComponent(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}

	var req domain.CreateComponentRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Format JSON tidak valid atau tipe data tidak sesuai (bobot_komponen wajib integer)"))
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Body JSON hanya boleh memuat satu objek"))
		return
	}

	created, err := h.RubricService.CreateComponent(r.Context(), role, req)
	if err != nil {
		if appErr, ok := domain.AsAppError(err); ok {
			writeJSON(w, appErr.HTTPStatus, appErr)
			return
		}
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Terjadi kesalahan pada server",
		})
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}
