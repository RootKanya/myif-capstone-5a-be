package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type fakeRecapStore struct {
	memberMap  map[string]bool
	components map[string][]repository.ComponentRecapRow
	allGroups  []repository.GroupRecapRow
}

func (f *fakeRecapStore) IsStudentInGroup(_ context.Context, userID int64, kodeKelompok string) (bool, error) {
	key := kodeKelompok + ":" + string(rune(userID+'0'))
	return f.memberMap[key], nil
}

func (f *fakeRecapStore) GetGroupComponents(_ context.Context, kodeKelompok string) ([]repository.ComponentRecapRow, error) {
	return f.components[kodeKelompok], nil
}

func (f *fakeRecapStore) GetAllGroupsRecapData(_ context.Context) ([]repository.GroupRecapRow, error) {
	return f.allGroups, nil
}

func TestGetGroupResults_SecurityAndAnonymity(t *testing.T) {
	store := &fakeRecapStore{
		memberMap: map[string]bool{
			"KEL-01:1": true,
			"KEL-02:1": true,
		},
		components: map[string][]repository.ComponentRecapRow{
			"KEL-01": {
				{
					ComponentID:   1,
					KodeKomponen:  "sidang-proposal",
					NamaKomponen:  "Sidang Proposal",
					BobotKomponen: 100,
					Status:        "final", // Not yet dirilis!
				},
			},
			"KEL-02": {
				{
					ComponentID:   1,
					KodeKomponen:  "sidang-proposal",
					NamaKomponen:  "Sidang Proposal",
					BobotKomponen: 100,
					Status:        "dirilis",
					Kriteria: []repository.CriteriaScoreRow{
						// Avg = (85 + 86) / 2 = 85.50; weight 50% -> 42.75
						{NamaKriteria: "Presentasi", BobotPersen: 50, Scores: []int{85, 86}},
						// Avg = (90 + 91 + 90) / 3 = 90.3333...; weight 50% -> 45.1666...
						// Total = 42.75 + 45.1666... = 87.9166... -> half-up 2 decimals = 87.92
						{NamaKriteria: "Dokumen", BobotPersen: 50, Scores: []int{90, 91, 90}},
					},
					CatatanAnonim: []string{"Arsitektur sudah baik", "   ", "Perbaiki pengujian"},
				},
			},
		},
	}

	svc := service.NewRecapService(store, nil)
	ctx := context.Background()

	// 1. Unreleased status -> uniform 404 (AC-7)
	_, errUnreleased := svc.GetGroupResults(ctx, 1, "mahasiswa", "KEL-01")
	appErr1, ok := domain.AsAppError(errUnreleased)
	if !ok || appErr1.HTTPStatus != 404 {
		t.Fatalf("expected 404 for unreleased group, got: %v", errUnreleased)
	}

	// 2. Other group's released results -> identical 404 (AC-6)
	_, errOtherGroup := svc.GetGroupResults(ctx, 2, "mahasiswa", "KEL-02")
	appErr2, ok := domain.AsAppError(errOtherGroup)
	if !ok || appErr2.HTTPStatus != 404 {
		t.Fatalf("expected 404 for unauthorized group, got: %v", errOtherGroup)
	}
	if appErr1.Code != appErr2.Code || appErr1.Message != appErr2.Message {
		t.Fatalf("anti-enumeration violated: %+v != %+v", appErr1, appErr2)
	}

	// 3. Valid student access -> exact math/big.Rat score & zero evaluator identity leakage
	res, err := svc.GetGroupResults(ctx, 1, "mahasiswa", "KEL-02")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if res.NilaiAkhirKelompok == nil || *res.NilaiAkhirKelompok != "87.92" {
		t.Fatalf("expected exact half-up score 87.92, got: %v", res.NilaiAkhirKelompok)
	}
	if len(res.KomponenDirilis[0].CatatanAnonim) != 2 {
		t.Fatalf("expected blank notes filtered out, got: %v", res.KomponenDirilis[0].CatatanAnonim)
	}

	rawJSON, _ := json.Marshal(res)
	jsonStr := strings.ToLower(string(rawJSON))
	for _, forbiddenKey := range []string{"penilai", "dosen", "mitra", "user 1", "evaluator"} {
		if strings.Contains(jsonStr, forbiddenKey) {
			t.Fatalf("student DTO leaked evaluator metadata %q in JSON: %s", forbiddenKey, jsonStr)
		}
	}
}

func TestExportRecapCSV_RBACAndExcelCompatibility(t *testing.T) {
	store := &fakeRecapStore{
		allGroups: []repository.GroupRecapRow{
			{
				KodeKelompok: "KEL-01",
				NamaKelompok: "=HYPERLINK(\"evil\")",
				KodeMitra:    "MTR-01",
				NamaMitra:    "PT Maju Bersama",
				JudulProyek:  "Sistem Capstone",
				Components: []repository.ComponentRecapRow{
					{
						KodeKomponen:  "sidang-akhir",
						NamaKomponen:  "Sidang Akhir",
						BobotKomponen: 100,
						Status:        "dirilis",
						Kriteria: []repository.CriteriaScoreRow{
							{NamaKriteria: "Kualitas", BobotPersen: 100, Scores: []int{88, 89}},
						},
					},
				},
			},
		},
	}

	svc := service.NewRecapService(store, nil)
	ctx := context.Background()

	// Non-coordinator denied with 403
	for _, role := range []string{"mahasiswa", "dosen", "mitra"} {
		_, err := svc.ExportRecapCSV(ctx, 1, role)
		appErr, ok := domain.AsAppError(err)
		if !ok || appErr.HTTPStatus != 403 {
			t.Fatalf("expected 403 for role %s, got: %v", role, err)
		}
	}

	// Coordinator receives UTF-8 BOM CSV with formula injection neutralized
	csvBytes, err := svc.ExportRecapCSV(ctx, 99, "koordinator")
	if err != nil {
		t.Fatalf("unexpected export error: %v", err)
	}
	if !bytes.HasPrefix(csvBytes, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatalf("missing UTF-8 BOM for Excel compatibility")
	}
	csvText := string(csvBytes[3:])
	if !strings.Contains(csvText, "'=HYPERLINK") {
		t.Fatalf("expected CSV formula injection prefix, got:\n%s", csvText)
	}
	if !strings.Contains(csvText, "88.50") {
		t.Fatalf("expected exact score 88.50 in CSV, got:\n%s", csvText)
	}
}