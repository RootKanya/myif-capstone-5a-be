package security_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type matrixComponentStore struct {
	mu    sync.Mutex
	total int
}

func (s *matrixComponentStore) RubricExists(_ context.Context, rubricID int64) (bool, error) {
	return rubricID == 1, nil
}
func (s *matrixComponentStore) ComponentKodeExists(_ context.Context, _ string) (bool, error) {
	return false, nil
}
func (s *matrixComponentStore) GetTotalComponentWeight(_ context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total, nil
}
func (s *matrixComponentStore) CreateComponent(_ context.Context, req domain.CreateComponentRequest) (*domain.Component, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.total += req.BobotKomponen
	return &domain.Component{
		ID:            1,
		Kode:          req.Kode,
		Nama:          req.Nama,
		RubricID:      req.RubricID,
		BobotKomponen: req.BobotKomponen,
	}, nil
}

type matrixAssessmentStore struct {
	mu              sync.Mutex
	assessmentState string
	componentState  string
	penilaiID       int64
}

func (s *matrixAssessmentStore) GroupComponentExists(_ context.Context, kodeKomponen, kodeKelompok string) (bool, error) {
	return kodeKomponen == "sidang-akhir" && kodeKelompok == "KEL-01", nil
}
func (s *matrixAssessmentStore) GetGroupAssessmentsByComponent(_ context.Context, _, _ string) ([]repository.GroupAssessmentRow, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return []repository.GroupAssessmentRow{
		{AssessmentID: 101, PenilaiID: 10, NamaPenilai: "Dosen A", PeranPenilai: "dosen", Status: s.assessmentState},
		{AssessmentID: 102, PenilaiID: 20, NamaPenilai: "Mitra B", PeranPenilai: "mitra", Status: "dikirim"},
	}, nil
}
func (s *matrixAssessmentStore) BeginSubmitTx(_ context.Context) (repository.SubmitTx, error) {
	s.mu.Lock()
	return &matrixSubmitTx{store: s}, nil
}

type matrixSubmitTx struct {
	store *matrixAssessmentStore
	once  sync.Once
}

func (t *matrixSubmitTx) LockAssessmentForSubmit(_ context.Context, assessmentID int64) (*repository.LockedAssessmentContext, error) {
	if assessmentID != 101 {
		return nil, nil
	}
	return &repository.LockedAssessmentContext{
		AssessmentID:    101,
		PenilaiID:       t.store.penilaiID,
		AssessmentState: t.store.assessmentState,
		ComponentID:     1,
		RubricID:        1,
		KelompokMitraID: 1,
		ComponentState:  t.store.componentState,
	}, nil
}
func (t *matrixSubmitTx) ValidateAllCriteriaScored(_ context.Context, _, _ int64) (bool, error) {
	return true, nil
}
func (t *matrixSubmitTx) LockRubric(_ context.Context, _ int64) error { return nil }
func (t *matrixSubmitTx) MarkAssessmentSubmitted(_ context.Context, _ int64) (string, error) {
	t.store.assessmentState = "dikirim"
	return "2026-12-08T14:00:00Z", nil
}
func (t *matrixSubmitTx) GetSubmittedScoresByCriterion(_ context.Context, _, _, _ int64) ([]repository.CriterionScoreBatch, error) {
	return []repository.CriterionScoreBatch{
		{CriterionID: 1, NamaKriteria: "Arsitektur", BobotPersen: 100, Scores: []int{80, 90}},
	}, nil
}
func (t *matrixSubmitTx) UpsertComponentAggregate(_ context.Context, _, _ int64, _ string, _ bool) error {
	return nil
}
func (t *matrixSubmitTx) Commit() error {
	t.once.Do(func() { t.store.mu.Unlock() })
	return nil
}
func (t *matrixSubmitTx) Rollback() error {
	t.once.Do(func() { t.store.mu.Unlock() })
	return nil
}

type matrixRecapStore struct{}

func (s *matrixRecapStore) IsStudentInGroup(_ context.Context, userID int64, kodeKelompok string) (bool, error) {
	return userID == 501 && kodeKelompok == "KEL-01", nil
}
func (s *matrixRecapStore) GetGroupComponents(_ context.Context, kodeKelompok string) ([]repository.ComponentRecapRow, error) {
	if kodeKelompok != "KEL-01" {
		return nil, nil
	}
	return []repository.ComponentRecapRow{
		{
			ComponentID:   1,
			KodeKomponen:  "sidang-akhir",
			NamaKomponen:  "Sidang Akhir",
			BobotKomponen: 100,
			Status:        "dirilis",
			Kriteria: []repository.CriteriaScoreRow{
				{NamaKriteria: "Arsitektur", BobotPersen: 100, Scores: []int{88, 89}},
			},
			CatatanAnonim: []string{"Arsitektur sangat rapi"},
		},
	}, nil
}
func (s *matrixRecapStore) GetAllGroupsRecapData(_ context.Context) ([]repository.GroupRecapRow, error) {
	comps, _ := s.GetGroupComponents(context.Background(), "KEL-01")
	return []repository.GroupRecapRow{
		{
			KelompokMitraID: 1,
			KodeKelompok:    "KEL-01",
			NamaKelompok:    "Smart Campus",
			KodeMitra:       "MTR-01",
			NamaMitra:       "PT Mitra",
			JudulProyek:     "Smart Campus",
			Components:      comps,
		},
	}, nil
}

func buildTestMux(logBuf *bytes.Buffer) *http.ServeMux {
	logger := slog.New(slog.NewJSONHandler(logBuf, nil))
	mux := http.NewServeMux()

	handler.NewComponentHandler(service.NewRubricService(nil, &matrixComponentStore{})).Register(mux)
	handler.NewAssessmentHandler(service.NewAssessmentService(&matrixAssessmentStore{
		assessmentState: "draf",
		componentState:  "berjalan",
		penilaiID:       10,
	}, logger)).Register(mux)
	handler.NewRecapHandler(service.NewRecapService(&matrixRecapStore{}, logger)).Register(mux)

	return mux
}

func withActor(req *http.Request, userID int64, role string) *http.Request {
	if role == "" {
		return req
	}
	ctx := context.WithValue(req.Context(), handler.CtxUserIDKey, userID)
	ctx = context.WithValue(ctx, handler.CtxUserRoleKey, role)
	return req.WithContext(ctx)
}

func TestRBACMatrix_100PercentForbiddenCells(t *testing.T) {
	cells := []struct {
		name           string
		method         string
		path           string
		body           string
		actorID        int64
		role           string
		expectedStatus int
		expectAuditLog bool
	}{
		{name: "components: unauth -> 401", method: "POST", path: "/api/v1/components", body: `{"kode":"K1","nama":"Ujian","bobot_komponen":50,"rubric_id":1}`, expectedStatus: 401},
		{name: "components: dosen -> 403", method: "POST", path: "/api/v1/components", body: `{"kode":"K1","nama":"Ujian","bobot_komponen":50,"rubric_id":1}`, actorID: 10, role: "dosen", expectedStatus: 403},
		{name: "components: mitra -> 403", method: "POST", path: "/api/v1/components", body: `{"kode":"K1","nama":"Ujian","bobot_komponen":50,"rubric_id":1}`, actorID: 20, role: "mitra", expectedStatus: 403},
		{name: "components: mahasiswa -> 403", method: "POST", path: "/api/v1/components", body: `{"kode":"K1","nama":"Ujian","bobot_komponen":50,"rubric_id":1}`, actorID: 501, role: "mahasiswa", expectedStatus: 403},

		{name: "group-assessments: unauth -> 401", method: "GET", path: "/api/v1/components/sidang-akhir/groups/KEL-01/assessments", expectedStatus: 401},
		{name: "group-assessments: mahasiswa -> 404", method: "GET", path: "/api/v1/components/sidang-akhir/groups/KEL-01/assessments", actorID: 501, role: "mahasiswa", expectedStatus: 404, expectAuditLog: true},
		{name: "group-assessments: unassigned dosen -> 404", method: "GET", path: "/api/v1/components/sidang-akhir/groups/KEL-01/assessments", actorID: 99, role: "dosen", expectedStatus: 404, expectAuditLog: true},
		{name: "group-assessments: unassigned mitra -> 404", method: "GET", path: "/api/v1/components/sidang-akhir/groups/KEL-01/assessments", actorID: 88, role: "mitra", expectedStatus: 404, expectAuditLog: true},

		{name: "submit: unauth -> 401", method: "POST", path: "/api/v1/assessments/101/submit", expectedStatus: 401},
		{name: "submit: koordinator -> 403", method: "POST", path: "/api/v1/assessments/101/submit", actorID: 1, role: "koordinator", expectedStatus: 403, expectAuditLog: true},
		{name: "submit: mahasiswa -> 403", method: "POST", path: "/api/v1/assessments/101/submit", actorID: 501, role: "mahasiswa", expectedStatus: 403, expectAuditLog: true},
		{name: "submit: non-owner dosen -> 403", method: "POST", path: "/api/v1/assessments/101/submit", actorID: 99, role: "dosen", expectedStatus: 403, expectAuditLog: true},

		{name: "results: unauth -> 401", method: "GET", path: "/api/v1/groups/KEL-01/results", expectedStatus: 401},
		{name: "results: dosen -> 404", method: "GET", path: "/api/v1/groups/KEL-01/results", actorID: 10, role: "dosen", expectedStatus: 404, expectAuditLog: true},
		{name: "results: mitra -> 404", method: "GET", path: "/api/v1/groups/KEL-01/results", actorID: 20, role: "mitra", expectedStatus: 404, expectAuditLog: true},
		{name: "results: other group mahasiswa -> 404", method: "GET", path: "/api/v1/groups/KEL-02/results", actorID: 501, role: "mahasiswa", expectedStatus: 404, expectAuditLog: true},

		{name: "recap: unauth -> 401", method: "GET", path: "/api/v1/recap/export", expectedStatus: 401},
		{name: "recap: dosen -> 403", method: "GET", path: "/api/v1/recap/export", actorID: 10, role: "dosen", expectedStatus: 403, expectAuditLog: true},
		{name: "recap: mitra -> 403", method: "GET", path: "/api/v1/recap/export", actorID: 20, role: "mitra", expectedStatus: 403, expectAuditLog: true},
		{name: "recap: mahasiswa -> 403", method: "GET", path: "/api/v1/recap/export", actorID: 501, role: "mahasiswa", expectedStatus: 403, expectAuditLog: true},
	}

	for _, tc := range cells {
		t.Run(tc.name, func(t *testing.T) {
			var logBuf bytes.Buffer
			mux := buildTestMux(&logBuf)

			req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req = withActor(req, tc.actorID, tc.role)

			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, req)

			if rec.Code != tc.expectedStatus {
				t.Fatalf("expected %d, got %d (body: %s)", tc.expectedStatus, rec.Code, rec.Body.String())
			}
			if tc.expectAuditLog && !strings.Contains(logBuf.String(), "security_access_denied") {
				t.Fatalf("missing security_access_denied log: %s", logBuf.String())
			}
		})
	}
}

func TestOWASP_APITop10_SixControls(t *testing.T) {
	var logBuf bytes.Buffer
	mux := buildTestMux(&logBuf)

	// API1 (BOLA)
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, withActor(httptest.NewRequest("GET", "/api/v1/groups/KEL-02/results", nil), 501, "mahasiswa"))
	if rec1.Code != http.StatusNotFound {
		t.Fatalf("[API1] expected 404, got %d", rec1.Code)
	}

	// API2 (Broken Auth)
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest("GET", "/api/v1/recap/export", nil))
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("[API2] expected 401, got %d", rec2.Code)
	}

	// API3 (BOPLA / Excessive Data Exposure)
	rec3 := httptest.NewRecorder()
	mux.ServeHTTP(rec3, withActor(httptest.NewRequest("GET", "/api/v1/groups/KEL-01/results", nil), 501, "mahasiswa"))
	if rec3.Code != http.StatusOK || strings.Contains(rec3.Body.String(), "penilai_id") || strings.Contains(rec3.Body.String(), "Dosen A") {
		t.Fatalf("[API3] leaked evaluator identity or failed: code=%d body=%s", rec3.Code, rec3.Body.String())
	}

	// API4 (Resource & Input Bounds)
	rec4 := httptest.NewRecorder()
	mux.ServeHTTP(rec4, withActor(httptest.NewRequest("POST", "/api/v1/components", bytes.NewBufferString(`{"kode":"K1","nama":"Ujian","bobot_komponen":50.5,"rubric_id":1}`)), 1, "koordinator"))
	if rec4.Code != http.StatusUnprocessableEntity {
		t.Fatalf("[API4] expected 422, got %d", rec4.Code)
	}

	// API5 (BFLA)
	rec5 := httptest.NewRecorder()
	mux.ServeHTTP(rec5, withActor(httptest.NewRequest("GET", "/api/v1/recap/export", nil), 10, "dosen"))
	if rec5.Code != http.StatusForbidden {
		t.Fatalf("[API5] expected 403, got %d", rec5.Code)
	}

	// API8 (Security Misconfiguration - CORS)
	rec8 := httptest.NewRecorder()
	req8 := httptest.NewRequest("OPTIONS", "/api/v1/recap/export", nil)
	req8.Header.Set("Origin", "https://evil.example.com")
	handler.CORS([]string{"https://myif.its.ac.id"})(mux).ServeHTTP(rec8, req8)
	if rec8.Header().Get("Access-Control-Allow-Origin") != "" {
		t.Fatalf("[API8] untrusted CORS origin allowed")
	}
}

func TestConcurrentSubmit_RaceSafety(t *testing.T) {
	var logBuf bytes.Buffer
	mux := buildTestMux(&logBuf)

	const workers = 8
	var wg sync.WaitGroup
	var okCount, conflictCount int32

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			rec := httptest.NewRecorder()
			mux.ServeHTTP(rec, withActor(httptest.NewRequest("POST", "/api/v1/assessments/101/submit", nil), 10, "dosen"))
			switch rec.Code {
			case http.StatusOK:
				atomic.AddInt32(&okCount, 1)
			case http.StatusConflict:
				var appErr domain.AppError
				_ = json.Unmarshal(rec.Body.Bytes(), &appErr)
				if appErr.Code == "SUDAH_DIKIRIM" {
					atomic.AddInt32(&conflictCount, 1)
				}
			}
		}()
	}
	wg.Wait()

	if okCount != 1 || conflictCount != workers-1 {
		t.Fatalf("expected 1 success and %d conflicts, got ok=%d conflict=%d", workers-1, okCount, conflictCount)
	}
}
