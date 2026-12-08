package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type stubRepo struct {
	total int
}

func (s *stubRepo) RubricExists(_ context.Context, rubricID int64) (bool, error) {
	return rubricID == 1, nil
}
func (s *stubRepo) ComponentKodeExists(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (s *stubRepo) GetTotalComponentWeight(_ context.Context) (int, error) {
	return s.total, nil
}
func (s *stubRepo) CreateComponent(_ context.Context, req domain.CreateComponentRequest) (*domain.Component, error) {
	s.total += req.BobotKomponen
	return &domain.Component{
		ID:            1,
		Kode:          req.Kode,
		Nama:          req.Nama,
		RubricID:      req.RubricID,
		BobotKomponen: req.BobotKomponen,
	}, nil
}

func TestHandleCreateComponent_ServeMux(t *testing.T) {
	repo := &stubRepo{total: 40}
	svc := service.NewRubricService(nil, repo)
	h := handler.NewComponentHandler(svc)

	mux := http.NewServeMux()
	h.Register(mux)

	t.Run("201 Created saat koordinator mengirim payload valid (40 + 60 = 100)", func(t *testing.T) {
		body := `{"kode":"sidang-akhir","nama":"Sidang Akhir","rubric_id":1,"bobot_komponen":60}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, "koordinator"))

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusCreated {
			t.Fatalf("expected 201, got %d: %s", rec.Code, rec.Body.String())
		}
	})

	t.Run("409 BOBOT_KOMPONEN_MELEBIHI_100 saat total sudah 100 lalu ditambah 10", func(t *testing.T) {
		body := `{"kode":"sprint-1","nama":"Sprint 1","rubric_id":1,"bobot_komponen":10}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, "koordinator"))

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusConflict {
			t.Fatalf("expected 409, got %d: %s", rec.Code, rec.Body.String())
		}
		var errResp domain.AppError
		_ = json.Unmarshal(rec.Body.Bytes(), &errResp)
		if errResp.Code != "BOBOT_KOMPONEN_MELEBIHI_100" {
			t.Errorf("expected code BOBOT_KOMPONEN_MELEBIHI_100, got %s", errResp.Code)
		}
	})

	t.Run("422 VALIDASI_GAGAL saat bobot desimal dikirim", func(t *testing.T) {
		body := `{"kode":"sprint-2","nama":"Sprint 2","rubric_id":1,"bobot_komponen":25.5}`
		req := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(body))
		req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, "koordinator"))

		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, req)

		if rec.Code != http.StatusUnprocessableEntity {
			t.Fatalf("expected 422, got %d", rec.Code)
		}
	})

	t.Run("403 Forbidden untuk role non-koordinator", func(t *testing.T) {
		for _, role := range []string{"mahasiswa", "dosen", "mitra"} {
			body := `{"kode":"sprint-3","nama":"Sprint 3","rubric_id":1,"bobot_komponen":20}`
			req := httptest.NewRequest(http.MethodPost, "/api/v1/components", bytes.NewBufferString(body))
			req = req.WithContext(context.WithValue(req.Context(), handler.CtxUserRoleKey, role))

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != http.StatusForbidden {
				t.Errorf("role %s: expected 403, got %d", role, rec.Code)
			}
		}
	})
}
