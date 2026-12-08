package handler

import (
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type RecapHandler struct {
	RecapService *service.RecapService
}

func NewRecapHandler(recapService *service.RecapService) *RecapHandler {
	return &RecapHandler{RecapService: recapService}
}

func (h *RecapHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/groups/{kode_kelompok}/results", h.HandleGetGroupResults)
	mux.HandleFunc("GET /api/v1/recap/export", h.HandleExportRecapCSV)
}

func (h *RecapHandler) HandleGetGroupResults(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}

	actorID := extractActorID(r)
	kodeKelompok := r.PathValue("kode_kelompok")
	if kodeKelompok == "" {
		appErr := domain.NewNotFoundError("Hasil kelompok tidak ditemukan")
		writeJSON(w, appErr.HTTPStatus, appErr)
		return
	}

	res, err := h.RecapService.GetGroupResults(r.Context(), actorID, role, kodeKelompok)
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

	writeJSON(w, http.StatusOK, res)
}

func (h *RecapHandler) HandleExportRecapCSV(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}

	actorID := extractActorID(r)
	csvBytes, err := h.RecapService.ExportRecapCSV(r.Context(), actorID, role)
	if err != nil {
		if appErr, ok := domain.AsAppError(err); ok {
			writeJSON(w, appErr.HTTPStatus, appErr)
			return
		}
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal mengekspor rekap CSV",
		})
		return
	}

	filename := fmt.Sprintf("rekap_nilai_capstone_%s.csv", time.Now().Format("20060102_150405"))
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(csvBytes)
}

func extractActorID(r *http.Request) int64 {
	raw := r.Context().Value(CtxUserIDKey)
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