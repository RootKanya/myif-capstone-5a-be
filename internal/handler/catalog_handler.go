package handler

import (
	"net/http"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
)

type CatalogHandler struct {
	Repo *repository.CatalogRepository
}

func NewCatalogHandler(repo *repository.CatalogRepository) *CatalogHandler {
	return &CatalogHandler{Repo: repo}
}

func (h *CatalogHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/users", h.HandleListUsers)
	mux.HandleFunc("GET /api/v1/groups", h.HandleListGroups)
	mux.HandleFunc("GET /api/v1/rubrics", h.HandleListRubrics)
	mux.HandleFunc("GET /api/v1/components", h.HandleListComponents)
}

func (h *CatalogHandler) HandleListUsers(w http.ResponseWriter, r *http.Request) {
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
			Message: "Hanya koordinator yang dapat melihat daftar pengguna",
		})
		return
	}

	roleFilter := strings.TrimSpace(r.URL.Query().Get("role"))
	if roleFilter != "" && roleFilter != "koordinator" && roleFilter != "dosen" && roleFilter != "mitra" && roleFilter != "mahasiswa" {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Filter role tidak valid"))
		return
	}

	items, err := h.Repo.ListUsers(r.Context(), roleFilter)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal memuat daftar pengguna",
		})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *CatalogHandler) HandleListGroups(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}
	if role == "mahasiswa" {
		writeJSON(w, http.StatusForbidden, domain.AppError{
			Code:    "AKSES_DITOLAK",
			Message: "Akses ditolak",
		})
		return
	}

	items, err := h.Repo.ListGroups(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal memuat daftar kelompok",
		})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *CatalogHandler) HandleListRubrics(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}
	if role == "mahasiswa" {
		writeJSON(w, http.StatusForbidden, domain.AppError{
			Code:    "AKSES_DITOLAK",
			Message: "Akses ditolak",
		})
		return
	}

	items, err := h.Repo.ListRubrics(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal memuat daftar rubrik",
		})
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (h *CatalogHandler) HandleListComponents(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}
	if role == "mahasiswa" {
		writeJSON(w, http.StatusForbidden, domain.AppError{
			Code:    "AKSES_DITOLAK",
			Message: "Akses ditolak",
		})
		return
	}

	items, err := h.Repo.ListComponents(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Gagal memuat daftar komponen",
		})
		return
	}
	writeJSON(w, http.StatusOK, items)
}
