package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type RubricHandler struct {
	RubricService *service.RubricService
}

func NewRubricHandler(rubricService *service.RubricService) *RubricHandler {
	return &RubricHandler{RubricService: rubricService}
}

func (h *RubricHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/rubrics", h.HandleCreateRubric)
}

func (h *RubricHandler) HandleCreateRubric(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}

	var req domain.CreateRubricRequest
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Format JSON tidak valid atau tipe data tidak sesuai (bobot_persen wajib integer)"))
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Body JSON hanya boleh memuat satu objek"))
		return
	}

	created, err := h.RubricService.CreateRubric(r.Context(), role, req)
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
