package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
)

type AssignmentHandler struct {
	Repo *repository.AssignmentRepository
}

func NewAssignmentHandler(repo *repository.AssignmentRepository) *AssignmentHandler {
	return &AssignmentHandler{Repo: repo}
}

func (h *AssignmentHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/v1/assignments", h.HandleCreateAssignment)
	mux.HandleFunc("GET /api/v1/assignments/me", h.HandleListMyAssignments)
	mux.HandleFunc("PUT /api/v1/assessments/{id}", h.HandleSaveDraft)
}

func (h *AssignmentHandler) HandleCreateAssignment(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}
	if role != "koordinator" {
		writeJSON(w, http.StatusForbidden, domain.AppError{
			Code:    "AKSES_DITOLAK",
			Message: "Hanya koordinator yang dapat menugaskan penilai",
		})
		return
	}

	var req repository.CreateAssignmentInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Format JSON penugasan tidak valid"))
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Body JSON hanya boleh memuat satu objek"))
		return
	}

	req.ComponentKode = strings.TrimSpace(req.ComponentKode)
	req.KodeKelompok = strings.TrimSpace(req.KodeKelompok)
	req.PeranPenilai = strings.ToLower(strings.TrimSpace(req.PeranPenilai))

	if req.ComponentKode == "" || req.KodeKelompok == "" || req.PenilaiID <= 0 {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("component_kode, kode_kelompok, dan penilai_id wajib diisi"))
		return
	}
	if req.PeranPenilai != "" && req.PeranPenilai != "dosen" && req.PeranPenilai != "mitra" {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("peran_penilai harus dosen atau mitra"))
		return
	}

	created, err := h.Repo.CreateAssignment(r.Context(), req)
	if err != nil {
		if appErr, ok := domain.AsAppError(err); ok {
			writeJSON(w, appErr.HTTPStatus, appErr)
			return
		}
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal menyimpan penugasan penilai",
		})
		return
	}

	writeJSON(w, http.StatusCreated, created)
}

func (h *AssignmentHandler) HandleListMyAssignments(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	userID, _ := r.Context().Value(CtxUserIDKey).(int64)
	if role == "" || userID <= 0 {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}
	if role != "dosen" && role != "mitra" {
		writeJSON(w, http.StatusForbidden, domain.AppError{
			Code:    "AKSES_DITOLAK",
			Message: "Hanya dosen atau mitra penilai yang dapat mengakses daftar tugas penilaian",
		})
		return
	}

	items, err := h.Repo.ListMyAssignments(r.Context(), userID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal memuat daftar tugas penilaian",
		})
		return
	}

	writeJSON(w, http.StatusOK, items)
}

func (h *AssignmentHandler) HandleSaveDraft(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	userID, _ := r.Context().Value(CtxUserIDKey).(int64)
	if role == "" || userID <= 0 {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}
	if role != "dosen" && role != "mitra" {
		writeJSON(w, http.StatusForbidden, domain.AppError{
			Code:    "AKSES_DITOLAK",
			Message: "Hanya dosen atau mitra penilai yang dapat menyimpan draf penilaian",
		})
		return
	}

	assessmentID, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || assessmentID <= 0 {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("ID penilaian tidak valid"))
		return
	}

	var req repository.SaveDraftInput
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&req); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Format JSON skor tidak valid (skor wajib bilangan bulat 0-100)"))
		return
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Body JSON hanya boleh memuat satu objek"))
		return
	}

	updated, err := h.Repo.SaveDraftAssessment(r.Context(), assessmentID, userID, req)
	if err != nil {
		if appErr, ok := domain.AsAppError(err); ok {
			writeJSON(w, appErr.HTTPStatus, appErr)
			return
		}
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal menyimpan draf penilaian",
		})
		return
	}

	writeJSON(w, http.StatusOK, updated)
}
