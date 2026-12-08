package handler

import (
	"net/http"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type AssessmentHandler struct {
	AssessmentService *service.AssessmentService
}

func NewAssessmentHandler(assessmentService *service.AssessmentService) *AssessmentHandler {
	return &AssessmentHandler{AssessmentService: assessmentService}
}

func (h *AssessmentHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/components/{kode}/groups/{kode_kelompok}/assessments", h.HandleGetGroupAssessments)
}

func (h *AssessmentHandler) HandleGetGroupAssessments(w http.ResponseWriter, r *http.Request) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	if role == "" {
		writeJSON(w, http.StatusUnauthorized, domain.AppError{
			Code:    "TIDAK_TERAUTENTIKASI",
			Message: "Token autentikasi tidak valid atau tidak ditemukan",
		})
		return
	}

	actorID := extractActorID(r)
	kodeKomponen := r.PathValue("kode")
	kodeKelompok := r.PathValue("kode_kelompok")

	res, err := h.AssessmentService.GetGroupAssessments(r.Context(), actorID, role, kodeKomponen, kodeKelompok)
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