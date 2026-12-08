package service

import (
	"context"
	"math"
	"strconv"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
)

type ComponentLifecycleStore interface {
	Finalize(ctx context.Context, kodeKomponen string, kelompokMitraID int64) (*domain.ComponentResult, error)
	Adjust(ctx context.Context, kodeKomponen string, kelompokMitraID int64, nilai string, alasan string) (*domain.ComponentResult, error)
	Reopen(ctx context.Context, kodeKomponen string, kelompokMitraID int64, actorID int64, alasan string) (*domain.ComponentResult, error)
	Release(ctx context.Context, kodeKomponen string, kelompokMitraID int64) (*domain.ComponentResult, error)
}

type ComponentLifecycleService struct {
	store ComponentLifecycleStore
}

func NewComponentLifecycleService(store ComponentLifecycleStore) *ComponentLifecycleService {
	return &ComponentLifecycleService{store: store}
}

func (s *ComponentLifecycleService) Finalize(ctx context.Context, role, kodeKomponen string, kelompokMitraID int64) (*domain.ComponentResult, error) {
	if err := requireCoordinator(role); err != nil {
		return nil, err
	}
	return s.store.Finalize(ctx, kodeKomponen, kelompokMitraID)
}

func (s *ComponentLifecycleService) Adjust(ctx context.Context, role, kodeKomponen string, kelompokMitraID int64, nilai string, alasan string) (*domain.ComponentResult, error) {
	if err := requireCoordinator(role); err != nil {
		return nil, err
	}
	alasan = strings.TrimSpace(alasan)
	score, err := strconv.ParseFloat(nilai, 64)
	if err != nil || math.IsNaN(score) || math.IsInf(score, 0) || score < 0 || score > 100 || alasan == "" {
		return nil, domain.NewValidationError("Nilai penyesuaian harus 0 sampai 100 dan alasan wajib diisi")
	}
	return s.store.Adjust(ctx, kodeKomponen, kelompokMitraID, nilai, alasan)
}

func (s *ComponentLifecycleService) Reopen(ctx context.Context, role string, actorID int64, kodeKomponen string, kelompokMitraID int64, alasan string) (*domain.ComponentResult, error) {
	if err := requireCoordinator(role); err != nil {
		return nil, err
	}
	alasan = strings.TrimSpace(alasan)
	if alasan == "" {
		return nil, domain.NewValidationError("Alasan pembukaan kembali wajib diisi")
	}
	if actorID < 1 {
		return nil, domain.NewValidationError("ID koordinator tidak valid")
	}
	return s.store.Reopen(ctx, kodeKomponen, kelompokMitraID, actorID, alasan)
}

func (s *ComponentLifecycleService) Release(ctx context.Context, role, kodeKomponen string, kelompokMitraID int64) (*domain.ComponentResult, error) {
	if err := requireCoordinator(role); err != nil {
		return nil, err
	}
	return s.store.Release(ctx, kodeKomponen, kelompokMitraID)
}

func requireCoordinator(role string) error {
	if role == "" {
		return &domain.AppError{
			HTTPStatus: 401,
			Code:       "TIDAK_TERAUTENTIKASI",
			Message:    "Token autentikasi tidak valid atau tidak ditemukan",
		}
	}
	if role != "koordinator" {
		return domain.NewForbiddenError("Hanya koordinator yang dapat mengubah lifecycle komponen")
	}
	return nil
}
