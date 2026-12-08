package service

import (
	"context"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
)

type RubricService struct {
	compRepo repository.ComponentRepository
}

func NewRubricService(compRepo repository.ComponentRepository) *RubricService {
	return &RubricService{compRepo: compRepo}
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
