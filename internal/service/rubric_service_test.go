package service_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type fakeRubricRepo struct {
	rubricsByKey  map[string]*domain.Rubric
	rubricsByID   map[int64]*domain.Rubric
	compToRubric  map[int64]int64
	nextRubricID  int64
	nextCriterion int64
}

func newFakeRubricRepo() *fakeRubricRepo {
	return &fakeRubricRepo{
		rubricsByKey:  make(map[string]*domain.Rubric),
		rubricsByID:   make(map[int64]*domain.Rubric),
		compToRubric:  map[int64]int64{1: 1},
		nextRubricID:  1,
		nextCriterion: 1,
	}
}

func (f *fakeRubricRepo) RubricCodeVersionExists(_ context.Context, kode string, versi int) (bool, error) {
	_, ok := f.rubricsByKey[fmt.Sprintf("%s:%d", kode, versi)]
	return ok, nil
}

func (f *fakeRubricRepo) CreateRubricWithCriteria(_ context.Context, req domain.CreateRubricRequest) (*domain.Rubric, error) {
	r := &domain.Rubric{
		ID:       f.nextRubricID,
		Kode:     req.Kode,
		Nama:     req.Nama,
		Versi:    req.Versi,
		IsLocked: false,
		Criteria: make([]domain.RubricCriterion, 0, len(req.Criteria)),
	}
	f.nextRubricID++

	for _, c := range req.Criteria {
		r.Criteria = append(r.Criteria, domain.RubricCriterion{
			ID:             f.nextCriterion,
			RubricID:       r.ID,
			Nama:           c.Nama,
			BobotPersen:    c.BobotPersen,
			DeskripsiSkala: c.DeskripsiSkala,
		})
		f.nextCriterion++
	}

	f.rubricsByKey[fmt.Sprintf("%s:%d", r.Kode, r.Versi)] = r
	f.rubricsByID[r.ID] = r
	return r, nil
}

func (f *fakeRubricRepo) LockRubric(_ context.Context, rubricID int64) error {
	if r, ok := f.rubricsByID[rubricID]; ok {
		r.IsLocked = true
	}
	return nil
}

func (f *fakeRubricRepo) LockRubricByComponentID(ctx context.Context, componentID int64) error {
	if rubricID, ok := f.compToRubric[componentID]; ok {
		return f.LockRubric(ctx, rubricID)
	}
	return nil
}

type mockComponentRepo struct {
	rubrics    map[int64]bool
	components map[string]domain.Component
	nextID     int64
}

func newMockComponentRepo() *mockComponentRepo {
	return &mockComponentRepo{
		rubrics:    map[int64]bool{1: true},
		components: make(map[string]domain.Component),
		nextID:     1,
	}
}

func (m *mockComponentRepo) RubricExists(_ context.Context, rubricID int64) (bool, error) {
	return m.rubrics[rubricID], nil
}

func (m *mockComponentRepo) ComponentKodeExists(_ context.Context, kode string) (bool, error) {
	_, ok := m.components[kode]
	return ok, nil
}

func (m *mockComponentRepo) GetTotalComponentWeight(_ context.Context) (int, error) {
	total := 0
	for _, c := range m.components {
		total += c.BobotKomponen
	}
	return total, nil
}

func (m *mockComponentRepo) CreateComponent(_ context.Context, req domain.CreateComponentRequest) (*domain.Component, error) {
	comp := domain.Component{
		ID:            m.nextID,
		Kode:          req.Kode,
		Nama:          req.Nama,
		RubricID:      req.RubricID,
		BobotKomponen: req.BobotKomponen,
	}
	m.nextID++
	m.components[req.Kode] = comp
	return &comp, nil
}

func TestCreateRubric_TableDriven(t *testing.T) {
	tests := []struct {
		name        string
		role        string
		seedRubric  *domain.CreateRubricRequest
		req         domain.CreateRubricRequest
		wantStatus  int
		wantErrCode string
	}{
		{
			name: "Berhasil membuat rubrik dengan 3 kriteria total bobot tepat 100 (is_locked = false)",
			role: "koordinator",
			req: domain.CreateRubricRequest{
				Kode:  "RUB-SIDANG",
				Nama:  "Rubrik Sidang Capstone",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 40},
					{Nama: "Implementasi", BobotPersen: 30},
					{Nama: "Demo", BobotPersen: 30},
				},
			},
			wantStatus:  201,
			wantErrCode: "",
		},
		{
			name: "AC-1: Ditolak 422 VALIDASI_GAGAL bila total bobot = 99",
			role: "koordinator",
			req: domain.CreateRubricRequest{
				Kode:  "RUB-99",
				Nama:  "Rubrik Kurang",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 40},
					{Nama: "Implementasi", BobotPersen: 30},
					{Nama: "Demo", BobotPersen: 29},
				},
			},
			wantStatus:  422,
			wantErrCode: "VALIDASI_GAGAL",
		},
		{
			name: "AC-1: Ditolak 422 VALIDASI_GAGAL bila total bobot = 101",
			role: "koordinator",
			req: domain.CreateRubricRequest{
				Kode:  "RUB-101",
				Nama:  "Rubrik Berlebih",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 40},
					{Nama: "Implementasi", BobotPersen: 30},
					{Nama: "Demo", BobotPersen: 31},
				},
			},
			wantStatus:  422,
			wantErrCode: "VALIDASI_GAGAL",
		},
		{
			name: "Ditolak 422 VALIDASI_GAGAL bila ada bobot kriteria <= 0",
			role: "koordinator",
			req: domain.CreateRubricRequest{
				Kode:  "RUB-ZERO",
				Nama:  "Rubrik Nol",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 100},
					{Nama: "Implementasi", BobotPersen: 0},
				},
			},
			wantStatus:  422,
			wantErrCode: "VALIDASI_GAGAL",
		},
		{
			name: "Ditolak 409 KODE_RUBRIK_DUPLIKAT bila kombinasi (kode, versi) sudah ada",
			role: "koordinator",
			seedRubric: &domain.CreateRubricRequest{
				Kode:  "RUB-SIDANG",
				Nama:  "Rubrik Sidang v1",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 100},
				},
			},
			req: domain.CreateRubricRequest{
				Kode:  "RUB-SIDANG",
				Nama:  "Rubrik Sidang Duplikat",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 100},
				},
			},
			wantStatus:  409,
			wantErrCode: "KODE_RUBRIK_DUPLIKAT",
		},
		{
			name: "Berhasil membuat versi baru (versi 2) untuk kode rubrik yang sama",
			role: "koordinator",
			seedRubric: &domain.CreateRubricRequest{
				Kode:  "RUB-SIDANG",
				Nama:  "Rubrik Sidang v1",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 100},
				},
			},
			req: domain.CreateRubricRequest{
				Kode:  "RUB-SIDANG",
				Nama:  "Rubrik Sidang v2",
				Versi: 2,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 50},
					{Nama: "Demo", BobotPersen: 50},
				},
			},
			wantStatus:  201,
			wantErrCode: "",
		},
		{
			name: "Ditolak 403 AKSES_DITOLAK bila role bukan koordinator (mitra)",
			role: "mitra",
			req: domain.CreateRubricRequest{
				Kode:  "RUB-MITRA",
				Nama:  "Rubrik Mitra",
				Versi: 1,
				Criteria: []domain.RubricCriterionInput{
					{Nama: "Kualitas Ide", BobotPersen: 100},
				},
			},
			wantStatus:  403,
			wantErrCode: "AKSES_DITOLAK",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rubricRepo := newFakeRubricRepo()
			compRepo := newMockComponentRepo()
			svc := service.NewRubricService(rubricRepo, compRepo)

			if tc.seedRubric != nil {
				if _, err := svc.CreateRubric(context.Background(), "koordinator", *tc.seedRubric); err != nil {
					t.Fatalf("failed to seed rubric: %v", err)
				}
			}

			got, err := svc.CreateRubric(context.Background(), tc.role, tc.req)
			if tc.wantErrCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got.IsLocked {
					t.Errorf("expected new rubric is_locked = false, got true")
				}
				if len(got.Criteria) != len(tc.req.Criteria) {
					t.Errorf("expected %d criteria, got %d", len(tc.req.Criteria), len(got.Criteria))
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error %s, got nil", tc.wantErrCode)
			}
			appErr, ok := domain.AsAppError(err)
			if !ok {
				t.Fatalf("expected AppError, got %T: %v", err, err)
			}
			if appErr.HTTPStatus != tc.wantStatus || appErr.Code != tc.wantErrCode {
				t.Errorf("got (%d, %s), want (%d, %s)", appErr.HTTPStatus, appErr.Code, tc.wantStatus, tc.wantErrCode)
			}
		})
	}
}

func TestLockRubricOnSubmit(t *testing.T) {
	rubricRepo := newFakeRubricRepo()
	compRepo := newMockComponentRepo()
	svc := service.NewRubricService(rubricRepo, compRepo)

	created, err := svc.CreateRubric(context.Background(), "koordinator", domain.CreateRubricRequest{
		Kode:  "RUB-LOCK-TEST",
		Nama:  "Rubrik Uji Kunci",
		Versi: 1,
		Criteria: []domain.RubricCriterionInput{
			{Nama: "Kriteria 1", BobotPersen: 100},
		},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if created.IsLocked {
		t.Fatalf("expected initial is_locked = false")
	}

	// Simulasi penilaian dikirim pada component_id = 1 yang memakai rubric_id = 1
	if err := svc.LockRubricOnSubmit(context.Background(), 1); err != nil {
		t.Fatalf("LockRubricOnSubmit error: %v", err)
	}

	if !rubricRepo.rubricsByID[created.ID].IsLocked {
		t.Errorf("expected is_locked = true after assessment submitted, got false")
	}
}

func TestCreateComponent_TableDriven(t *testing.T) {
	tests := []struct {
		name           string
		role           string
		seedComponents []domain.Component
		req            domain.CreateComponentRequest
		wantStatus     int
		wantErrCode    string
	}{
		{
			name:        "Berhasil membuat komponen pertama bobot 40",
			role:        "koordinator",
			req:         domain.CreateComponentRequest{Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: 40},
			wantStatus:  201,
			wantErrCode: "",
		},
		{
			name:           "Berhasil melengkapi total bobot tepat 100",
			role:           "koordinator",
			seedComponents: []domain.Component{{ID: 1, Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: 40}},
			req:            domain.CreateComponentRequest{Kode: "sidang-akhir", Nama: "Sidang Akhir", RubricID: 1, BobotKomponen: 60},
			wantStatus:     201,
			wantErrCode:    "",
		},
		{
			name:        "Ditolak 422 bila bobot_komponen = 0",
			role:        "koordinator",
			req:         domain.CreateComponentRequest{Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: 0},
			wantStatus:  422,
			wantErrCode: "VALIDASI_GAGAL",
		},
		{
			name:           "Ditolak 409 BOBOT_KOMPONEN_MELEBIHI_100 bila akumulasi 40 + 61 = 101",
			role:           "koordinator",
			seedComponents: []domain.Component{{ID: 1, Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: 40}},
			req:            domain.CreateComponentRequest{Kode: "sidang-akhir", Nama: "Sidang Akhir", RubricID: 1, BobotKomponen: 61},
			wantStatus:     409,
			wantErrCode:    "BOBOT_KOMPONEN_MELEBIHI_100",
		},
		{
			name:        "Ditolak 403 bila role bukan koordinator (dosen)",
			role:        "dosen",
			req:         domain.CreateComponentRequest{Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: 40},
			wantStatus:  403,
			wantErrCode: "AKSES_DITOLAK",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			rubricRepo := newFakeRubricRepo()
			repo := newMockComponentRepo()
			for _, seed := range tc.seedComponents {
				repo.components[seed.Kode] = seed
			}
			svc := service.NewRubricService(rubricRepo, repo)

			got, err := svc.CreateComponent(context.Background(), tc.role, tc.req)
			if tc.wantErrCode == "" {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if got.Kode != tc.req.Kode || got.BobotKomponen != tc.req.BobotKomponen {
					t.Errorf("got %+v, want %+v", got, tc.req)
				}
				return
			}

			if err == nil {
				t.Fatalf("expected error %s, got nil", tc.wantErrCode)
			}
			appErr, ok := domain.AsAppError(err)
			if !ok {
				t.Fatalf("expected AppError, got %T: %v", err, err)
			}
			if appErr.HTTPStatus != tc.wantStatus || appErr.Code != tc.wantErrCode {
				t.Errorf("got (%d, %s), want (%d, %s)", appErr.HTTPStatus, appErr.Code, tc.wantStatus, tc.wantErrCode)
			}
		})
	}
}
