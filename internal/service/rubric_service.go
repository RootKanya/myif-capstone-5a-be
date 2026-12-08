package service

import (
	"context"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
)

type RubricService struct {
	rubricRepo repository.RubricRepository
	compRepo   repository.ComponentRepository
}

func NewRubricService(rubricRepo repository.RubricRepository, compRepo repository.ComponentRepository) *RubricService {
	return &RubricService{
		rubricRepo: rubricRepo,
		compRepo:   compRepo,
	}
}

// CreateRubric menangani M5-01: Koordinator membuat rubrik beserta kriteria berbobot (total wajib tepat 100).
func (s *RubricService) CreateRubric(ctx context.Context, actorRole string, req domain.CreateRubricRequest) (*domain.Rubric, error) {
	if actorRole != "koordinator" {
		return nil, domain.NewForbiddenError("Hanya koordinator yang dapat membuat rubrik penilaian")
	}

	req.Kode = strings.TrimSpace(req.Kode)
	req.Nama = strings.TrimSpace(req.Nama)

	if req.Kode == "" {
		return nil, domain.NewValidationError("Kode rubrik wajib diisi")
	}
	if req.Nama == "" {
		return nil, domain.NewValidationError("Nama rubrik wajib diisi")
	}
	if req.Versi <= 0 {
		return nil, domain.NewValidationError("Versi rubrik wajib berupa bilangan bulat >= 1")
	}
	if len(req.Criteria) == 0 {
		return nil, domain.NewValidationError("Rubrik wajib memiliki minimal 1 kriteria")
	}

	totalWeight := 0
	for i := range req.Criteria {
		req.Criteria[i].Nama = strings.TrimSpace(req.Criteria[i].Nama)
		if req.Criteria[i].Nama == "" {
			return nil, domain.NewValidationError("Nama kriteria rubrik tidak boleh kosong")
		}
		if req.Criteria[i].BobotPersen <= 0 || req.Criteria[i].BobotPersen > 100 {
			return nil, domain.NewValidationError("bobot_persen tiap kriteria harus berupa integer antara 1 hingga 100")
		}
		totalWeight += req.Criteria[i].BobotPersen
	}

	// AC-1: Jumlah bobot kriteria dalam satu rubrik wajib tepat 100 (99 atau 101 -> 422 VALIDASI_GAGAL)
	if totalWeight != 100 {
		return nil, domain.NewValidationError("Total bobot seluruh kriteria dalam satu rubrik harus tepat 100")
	}

	// Cek duplikat (kode, versi) -> 409 KODE_RUBRIK_DUPLIKAT
	exists, err := s.rubricRepo.RubricCodeVersionExists(ctx, req.Kode, req.Versi)
	if err != nil {
		return nil, err
	}
	if exists {
		return nil, domain.NewConflictError("KODE_RUBRIK_DUPLIKAT", "Kombinasi kode dan versi rubrik sudah terdaftar")
	}

	return s.rubricRepo.CreateRubricWithCriteria(ctx, req)
}

// LockRubricOnSubmit mengunci versi rubrik otomatis saat penilaian dikirim (M5-01).
func (s *RubricService) LockRubricOnSubmit(ctx context.Context, componentID int64) error {
	if componentID <= 0 {
		return domain.NewValidationError("component_id tidak valid")
	}
	return s.rubricRepo.LockRubricByComponentID(ctx, componentID)
}

// CreateComponent menangani M5-02: Koordinator mendefinisikan komponen penilaian dan bobotnya.
func (s *RubricService) CreateComponent(ctx context.Context, actorRole string, req domain.CreateComponentRequest) (*domain.Component, error) {
	if actorRole != "koordinator" {
		return nil, domain.NewForbiddenError("Hanya koordinator yang dapat membuat komponen penilaian")
	}

	req.Kode = strings.TrimSpace(req.Kode)
	req.Nama = strings.TrimSpace(req.Nama)

	if req.Kode == "" {
		return nil, domain.NewValidationError("Kode komponen wajib diisi")
	}
	if req.Nama == "" {
		return nil, domain.NewValidationError("Nama komponen wajib diisi")
	}
	if req.RubricID <= 0 {
		return nil, domain.NewValidationError("rubric_id wajib diisi dengan ID rubrik yang valid")
	}
	if req.BobotKomponen <= 0 || req.BobotKomponen > 100 {
		return nil, domain.NewValidationError("bobot_komponen harus berupa bilangan bulat antara 1 hingga 100")
	}

	rubricExists, err := s.compRepo.RubricExists(ctx, req.RubricID)
	if err != nil {
		return nil, err
	}
	if !rubricExists {
		return nil, domain.NewValidationError("Rubrik dengan rubric_id tersebut tidak ditemukan")
	}

	kodeExists, err := s.compRepo.ComponentKodeExists(ctx, req.Kode)
	if err != nil {
		return nil, err
	}
	if kodeExists {
		return nil, domain.NewConflictError("KODE_KOMPONEN_DUPLIKAT", "Kode komponen sudah digunakan")
	}

	currentTotal, err := s.compRepo.GetTotalComponentWeight(ctx)
	if err != nil {
		return nil, err
	}
	if currentTotal+req.BobotKomponen > 100 {
		return nil, domain.NewConflictError("BOBOT_KOMPONEN_MELEBIHI_100", "Total bobot seluruh komponen melebihi 100")
	}

	return s.compRepo.CreateComponent(ctx, req)
}
