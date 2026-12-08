package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type LifecycleHandler struct {
	LifecycleService *service.ComponentLifecycleService
}

type adjustComponentRequest struct {
	NilaiPenyesuaian  json.Number `json:"nilai_penyesuaian"`
	AlasanPenyesuaian string      `json:"alasan_penyesuaian"`
}

type reopenComponentRequest struct {
	Reason string `json:"reason"`
}

func NewLifecycleHandler(lifecycleService *service.ComponentLifecycleService) *LifecycleHandler {
	return &LifecycleHandler{LifecycleService: lifecycleService}
}

func (h *LifecycleHandler) Register(mux *http.ServeMux) {
	base := "/api/v1/components/{kode}/group-partnerships/{kelompok_mitra_id}"
	mux.HandleFunc("POST "+base+"/finalize", h.HandleFinalize)
	mux.HandleFunc("PUT "+base+"/adjust", h.HandleAdjust)
	mux.HandleFunc("POST "+base+"/reopen", h.HandleReopen)
	mux.HandleFunc("POST "+base+"/release", h.HandleRelease)
}

func (h *LifecycleHandler) HandleFinalize(w http.ResponseWriter, r *http.Request) {
	role, kode, kelompokMitraID, ok := readLifecycleRequest(w, r)
	if !ok {
		return
	}
	result, err := h.LifecycleService.Finalize(r.Context(), role, kode, kelompokMitraID)
	writeLifecycleResponse(w, result, err)
}

func (h *LifecycleHandler) HandleAdjust(w http.ResponseWriter, r *http.Request) {
	role, kode, kelompokMitraID, ok := readLifecycleRequest(w, r)
	if !ok {
		return
	}
	var body adjustComponentRequest
	if err := decodeLifecycleBody(r, &body); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Body JSON tidak valid"))
		return
	}
	result, err := h.LifecycleService.Adjust(
		r.Context(), role, kode, kelompokMitraID,
		body.NilaiPenyesuaian.String(), body.AlasanPenyesuaian,
	)
	writeLifecycleResponse(w, result, err)
}

func (h *LifecycleHandler) HandleReopen(w http.ResponseWriter, r *http.Request) {
	role, kode, kelompokMitraID, ok := readLifecycleRequest(w, r)
	if !ok {
		return
	}
	var body reopenComponentRequest
	if err := decodeLifecycleBody(r, &body); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Body JSON tidak valid"))
		return
	}
	result, err := h.LifecycleService.Reopen(
		r.Context(), role, extractActorID(r), kode, kelompokMitraID, body.Reason,
	)
	writeLifecycleResponse(w, result, err)
}

func (h *LifecycleHandler) HandleRelease(w http.ResponseWriter, r *http.Request) {
	role, kode, kelompokMitraID, ok := readLifecycleRequest(w, r)
	if !ok {
		return
	}
	result, err := h.LifecycleService.Release(r.Context(), role, kode, kelompokMitraID)
	writeLifecycleResponse(w, result, err)
}

func readLifecycleRequest(w http.ResponseWriter, r *http.Request) (string, string, int64, bool) {
	role, _ := r.Context().Value(CtxUserRoleKey).(string)
	kode := strings.TrimSpace(r.PathValue("kode"))
	kelompokMitraID, err := strconv.ParseInt(r.PathValue("kelompok_mitra_id"), 10, 64)
	if kode == "" || err != nil || kelompokMitraID < 1 {
		writeJSON(w, http.StatusUnprocessableEntity, domain.NewValidationError("Kode komponen atau ID kelompok-mitra tidak valid"))
		return "", "", 0, false
	}
	return role, kode, kelompokMitraID, true
}

func decodeLifecycleBody(r *http.Request, target any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return errors.New("body JSON hanya boleh memuat satu objek")
	}
	return nil
}

func writeLifecycleResponse(w http.ResponseWriter, result *domain.ComponentResult, err error) {
	if err != nil {
		if appErr, ok := domain.AsAppError(err); ok {
			writeJSON(w, appErr.HTTPStatus, appErr)
			return
		}
		writeJSON(w, http.StatusInternalServerError, domain.AppError{
			Code:    "KESALAHAN_INTERNAL",
			Message: "Terjadi kesalahan saat memproses lifecycle komponen",
		})
		return
	}
	writeJSON(w, http.StatusOK, result)
}
