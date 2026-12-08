package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type stubRubricRepo struct {
	existing map[string]bool
	nextID   int64
}

func newStubRubricRepo() *stubRubricRepo {
	return &stubRubricRepo{
		existing: make(map[string]bool),
		nextID:   1,
	}
}

func (s *stubRubricRepo) RubricCodeVersionExists(_ context.Context, kode string, versi int) (bool, error) {
	return s.existing[fmt.Sprintf("%s:%d", kode, versi)], nil
}

func (s *stubRubricRepo) CreateRubricWithCriteria(_ context.Context, req domain.CreateRubricRequest) (*domain.Rubric, error) {
	s.existing[fmt.Sprintf("%s:%d", req.Kode, req.Versi)] = true
	r := &domain.Rubric{
		ID:       s.nextID,
		Kode:     req.Kode,
		Nama:     req.Nama,
		Versi:    req.Versi,
		IsLocked: false,
		Criteria: make([]domain.RubricCriterion, 0, len(req.Criteria)),
	}
	s.nextID++
	for i, c := range req.Criteria {
		r.Criteria = append(r.Criteria, domain.RubricCriterion{
			ID:             int64(i + 1),
			RubricID:       r.ID,
			Nama:           c.Nama,
			BobotPersen:    c.BobotPersen,
			DeskripsiSkala: c.DeskripsiSkala,
		})
	}
	return r, nil
}

func (s *stubRubricRepo) LockRubric(_ context.Context, _ int64) error              { return nil }
func (s *stubRubricRepo) LockRubricByComponentID(_ context.Context, _ int64) error { return nil }

func TestHandleCreateRubric_ServeMux(t *testing.T) {
	rubricRepo := newStubRubricRepo()
	compRepo := &stubRepo{total: 0}
	svc := service.NewRubricService(rubricRepo, compRepo)
	h := handler.NewRubricHandler(svc)

	mux := http.NewServeMux()
	h.Register(mux)

	t.Run("201 Created saat koordinator mengirim rubrik dengan total bobot 100", func(t *testing.T) {
		body := `{
			"kode": "RUB-SIDANG",
			"nama": "Rubrik Sidang Capstone",
			"versi": 1,
			"criteria": [
				{"nama": "Kualitas Ide & Solusi", "bobot_persen": 40, "deskripsi_skala": "Skala 0-100"},
				{"nama": "Implementasi Sistem", "bobot_persen": 60}
			]
		}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rubrics", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, "koordinator"))

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("422 VALIDASI_GAGAL saat total bobot 99 atau 101 (AC-1)", func(t *testing.T) {
		for _, payload := range []string{
			`{"kode":"RUB-99","nama":"Rubrik 99","versi":1,"criteria":[{"nama":"A","bobot_persen":50},{"nama":"B","bobot_persen":49}]}`,
			`{"kode":"RUB-101","nama":"Rubrik 101","versi":1,"criteria":[{"nama":"A","bobot_persen":50},{"nama":"B","bobot_persen":51}]}`,
		} {
			req := httptest.NewRequest(http.MethodPost, "/api/v1/rubrics", bytes.NewBufferString(payload))
			req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, "koordinator"))

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusUnprocessableEntity {
				t.Fatalf("expected 422, got %d: %s", rec.Code, rec.Body.String())
			}
			var errResp domain.AppError
			_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
			if errResp.Code != "VALIDASI_GAGAL" {
				t.Errorf("expected VALIDASI_GAGAL, got %s", errResp.Code)
			}
		}
	})

	t.Run("409 KODE_RUBRIK_DUPLIKAT saat (kode, versi) sama dikirim ulang", func(t *testing.T) {
		body := `{"kode":"RUB-SIDANG","nama":"Duplikat","versi":1,"criteria":[{"nama":"A","bobot_persen":100}]}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/rubrics", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, "koordinator"))

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
		}
		var errResp domain.AppError
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Code != "KODE_RUBRIK_DUPLIKAT" {
			t.Errorf("expected KODE_RUBRIK_DUPLIKAT, got %s", errResp.Code)
		}
	})

	t.Run("403 Forbidden untuk role non-koordinator", func(t *testing.T) {
		for _, role := range []string{"mahasiswa", "dosen", "mitra"} {
			body := `{"kode":"RUB-X","nama":"Rubrik X","versi":1,"criteria":[{"nama":"A","bobot_persen":100}]}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/rubrics", bytes.NewBufferString(body))
			req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, role))

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Errorf("role %s: expected 403, got %d", role, rec.Code)
			}
		}
	})
}
