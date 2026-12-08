package service_test

import (
	"context"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

func TestCalculateComponentAggregation_ExactMathAndCalibration(t *testing.T) {
	// Boundary 1: spread == 20 (90 - 70 = 20) -> perlu_kalibrasi MUST be false
	noCalib := service.CalculateComponentAggregation([]service.CriterionCalibrationInput{
		{
			CriterionID:  1,
			NamaKriteria: "Desain Sistem",
			BobotPersen:  50,
			Scores:       []int{70, 90}, // avg = 80.00, spread = 20
		},
		{
			CriterionID:  2,
			NamaKriteria: "Implementasi",
			BobotPersen:  50,
			// avg = (85 + 86 + 86) / 3 = 257/3 = 85.6666...
			// Total = 0.5*80 + 0.5*(257/3) = 40 + 128.5/3 = 248.5/3 = 82.8333... -> 82.83
			Scores: []int{85, 86, 86},
		},
	})

	if noCalib.PerluKalibrasi {
		t.Fatalf("expected perlu_kalibrasi=false when spread == 20, got true")
	}
	if noCalib.NilaiGabungan != "82.83" {
		t.Fatalf("expected exact big.Rat score 82.83, got %s", noCalib.NilaiGabungan)
	}

	// Boundary 2: spread == 21 (91 - 70 = 21 > 20) -> perlu_kalibrasi MUST be true
	withCalib := service.CalculateComponentAggregation([]service.CriterionCalibrationInput{
		{
			CriterionID:  1,
			NamaKriteria: "Desain Sistem",
			BobotPersen:  100,
			Scores:       []int{70, 91}, // avg = 80.50, spread = 21 > 20
		},
	})

	if !withCalib.PerluKalibrasi {
		t.Fatalf("expected perlu_kalibrasi=true when spread == 21, got false")
	}
	if len(withCalib.KriteriaTerpicu) != 1 || withCalib.KriteriaTerpicu[0] != "Desain Sistem" {
		t.Fatalf("expected Desain Sistem in triggered criteria, got %v", withCalib.KriteriaTerpicu)
	}
}

type fakeSubmitTx struct {
	locked        *repository.LockedAssessmentContext
	complete      bool
	rubricLocked  bool
	submitted     bool
	batches       []repository.CriterionScoreBatch
	savedScore    string
	savedCalib    bool
	committed     bool
	rolledBack    bool
}

func (f *fakeSubmitTx) LockAssessmentForSubmit(_ context.Context, _ int64) (*repository.LockedAssessmentContext, error) {
	return f.locked, nil
}
func (f *fakeSubmitTx) ValidateAllCriteriaScored(_ context.Context, _, _ int64) (bool, error) {
	return f.complete, nil
}
func (f *fakeSubmitTx) LockRubric(_ context.Context, _ int64) error {
	f.rubricLocked = true
	return nil
}
func (f *fakeSubmitTx) MarkAssessmentSubmitted(_ context.Context, _ int64) (string, error) {
	f.submitted = true
	return "2026-12-08T13:35:00Z", nil
}
func (f *fakeSubmitTx) GetSubmittedScoresByCriterion(_ context.Context, _, _, _ int64) ([]repository.CriterionScoreBatch, error) {
	return f.batches, nil
}
func (f *fakeSubmitTx) UpsertComponentAggregate(_ context.Context, _, _ int64, nilai string, calib bool) error {
	f.savedScore = nilai
	f.savedCalib = calib
	return nil
}
func (f *fakeSubmitTx) Commit() error   { f.committed = true; return nil }
func (f *fakeSubmitTx) Rollback() error { f.rolledBack = true; return nil }

type fakeSubmitStore struct {
	fakeAssessmentStore
	tx *fakeSubmitTx
}

func (f *fakeSubmitStore) BeginSubmitTx(_ context.Context) (repository.SubmitTx, error) {
	return f.tx, nil
}

func TestSubmitAssessment_AtomicLockingAndStates(t *testing.T) {
	ctx := context.Background()

	// 1. Concurrent /finalize already marked component "final" -> 409 KOMPONEN_SUDAH_FINAL
	txFinalized := &fakeSubmitTx{
		locked: &repository.LockedAssessmentContext{
			AssessmentID:    1,
			PenilaiID:       10,
			AssessmentState: "draf",
			ComponentState:  "final",
		},
	}
	svc1 := service.NewAssessmentService(&fakeSubmitStore{tx: txFinalized}, nil)
	_, err := svc1.SubmitAssessment(ctx, 10, "dosen", 1)
	appErr, ok := domain.AsAppError(err)
	if !ok || appErr.HTTPStatus != 409 || appErr.Code != "KOMPONEN_SUDAH_FINAL" {
		t.Fatalf("expected 409 KOMPONEN_SUDAH_FINAL, got: %v", err)
	}
	if !txFinalized.rolledBack || txFinalized.committed {
		t.Fatalf("expected transaction rollback when component is finalized")
	}

	// 2. Valid atomic submit -> locks rubric, calculates exact score & triggers calibration
	txValid := &fakeSubmitTx{
		locked: &repository.LockedAssessmentContext{
			AssessmentID:    1,
			PenilaiID:       10,
			AssessmentState: "draf",
			ComponentID:     2,
			RubricID:        3,
			KelompokMitraID: 4,
			ComponentState:  "berjalan",
		},
		complete: true,
		batches: []repository.CriterionScoreBatch{
			{CriterionID: 1, NamaKriteria: "Kualitas", BobotPersen: 100, Scores: []int{65, 90}}, // spread = 25 > 20 -> true, avg = 77.50
		},
	}
	svc2 := service.NewAssessmentService(&fakeSubmitStore{tx: txValid}, nil)
	res, err := svc2.SubmitAssessment(ctx, 10, "dosen", 1)
	if err != nil {
		t.Fatalf("unexpected error on valid submit: %v", err)
	}
	if !txValid.committed || !txValid.rubricLocked || !res.PerluKalibrasi || res.NilaiGabungan != "77.50" {
		t.Fatalf("unexpected submit outcome: res=%+v, committed=%v, rubricLocked=%v",
			res, txValid.committed, txValid.rubricLocked)
	}
}