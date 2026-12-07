package service_test

import (
	"context"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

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
			name:        "Ditolak 422 bila bobot_komponen negatif (-10)",
			role:        "koordinator",
			req:         domain.CreateComponentRequest{Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: -10},
			wantStatus:  422,
			wantErrCode: "VALIDASI_GAGAL",
		},
		{
			name:        "Ditolak 422 bila bobot_komponen > 100 (101)",
			role:        "koordinator",
			req:         domain.CreateComponentRequest{Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: 101},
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
			name:           "Ditolak 409 bila kode komponen duplikat",
			role:           "koordinator",
			seedComponents: []domain.Component{{ID: 1, Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 1, BobotKomponen: 40}},
			req:            domain.CreateComponentRequest{Kode: "sidang-proposal", Nama: "Sidang Proposal Duplikat", RubricID: 1, BobotKomponen: 30},
			wantStatus:     409,
			wantErrCode:    "KODE_KOMPONEN_DUPLIKAT",
		},
		{
			name:        "Ditolak 422 bila rubric_id tidak ditemukan",
			role:        "koordinator",
			req:         domain.CreateComponentRequest{Kode: "sidang-proposal", Nama: "Sidang Proposal", RubricID: 999, BobotKomponen: 40},
			wantStatus:  422,
			wantErrCode: "VALIDASI_GAGAL",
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
			repo := newMockComponentRepo()
			for _, seed := range tc.seedComponents {
				repo.components[seed.Kode] = seed
			}
			svc := service.NewRubricService(repo)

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
