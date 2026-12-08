package service_test

import (
	"context"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type fakeAssessmentStore struct {
	exists bool
	rows   []repository.GroupAssessmentRow
}

func (f *fakeAssessmentStore) GroupComponentExists(_ context.Context, _, _ string) (bool, error) {
	return f.exists, nil
}

func (f *fakeAssessmentStore) GetGroupAssessmentsByComponent(_ context.Context, _, _ string) ([]repository.GroupAssessmentRow, error) {
	return f.rows, nil
}

func TestGetGroupAssessments_AntiAnchoring(t *testing.T) {
	store := &fakeAssessmentStore{
		exists: true,
		rows: []repository.GroupAssessmentRow{
			{
				AssessmentID: 101,
				PenilaiID:    10,
				NamaPenilai:  "Dosen A",
				PeranPenilai: "dosen",
				Status:       "draf", // Still draft!
				Catatan:      "Draf dosen A",
			},
			{
				AssessmentID: 102,
				PenilaiID:    20,
				NamaPenilai:  "Mitra B",
				PeranPenilai: "mitra",
				Status:       "dikirim", // Already submitted!
				Catatan:      "Sangat baik",
			},
			{
				AssessmentID: 103,
				PenilaiID:    30,
				NamaPenilai:  "Dosen C",
				PeranPenilai: "dosen",
				Status:       "dikirim", // Already submitted!
				Catatan:      "Mantap",
			},
		},
	}

	svc := service.NewAssessmentService(store, nil)
	ctx := context.Background()

	// AC-1: Dosen A (status = draf) MUST see 0 items (peer scores hidden)
	resDraft, err := svc.GetGroupAssessments(ctx, 10, "dosen", "sidang-akhir", "KEL-01")
	if err != nil {
		t.Fatalf("unexpected error for draft assessor: %v", err)
	}
	if !resDraft.PeerScoresHidden || len(resDraft.Assessments) != 0 {
		t.Fatalf("AC-1 violated: expected 0 items while requester is draf, got %d items (hidden=%v)",
			len(resDraft.Assessments), resDraft.PeerScoresHidden)
	}

	// AC-2: Mitra B (status = dikirim) sees own score + Dosen C's submitted score, NOT Dosen A's draft
	resSubmitted, err := svc.GetGroupAssessments(ctx, 20, "mitra", "sidang-akhir", "KEL-01")
	if err != nil {
		t.Fatalf("unexpected error for submitted assessor: %v", err)
	}
	if resSubmitted.PeerScoresHidden || len(resSubmitted.Assessments) != 2 {
		t.Fatalf("AC-2 violated: expected 2 submitted assessments, got %d", len(resSubmitted.Assessments))
	}
	for _, a := range resSubmitted.Assessments {
		if a.PenilaiID == 10 {
			t.Fatalf("AC-2 violated: draft assessment from PenilaiID=10 should not be visible")
		}
	}

	// AC-3: Koordinator sees all 3 assessments (including drafts)
	resCoord, err := svc.GetGroupAssessments(ctx, 1, "koordinator", "sidang-akhir", "KEL-01")
	if err != nil {
		t.Fatalf("unexpected error for koordinator: %v", err)
	}
	if len(resCoord.Assessments) != 3 {
		t.Fatalf("AC-3 violated: expected 3 assessments for koordinator, got %d", len(resCoord.Assessments))
	}

	// Security: Unassigned assessor gets uniform 404
	_, errUnassigned := svc.GetGroupAssessments(ctx, 999, "dosen", "sidang-akhir", "KEL-01")
	appErr, ok := domain.AsAppError(errUnassigned)
	if !ok || appErr.HTTPStatus != 404 {
		t.Fatalf("expected 404 for unassigned assessor, got: %v", errUnassigned)
	}
}
func (f *fakeAssessmentStore) BeginSubmitTx(_ context.Context) (repository.SubmitTx, error) {
	return nil, nil
}
