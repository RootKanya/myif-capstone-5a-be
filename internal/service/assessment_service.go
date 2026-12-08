package service

import (
	"context"
	"log/slog"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
)

type GroupAssessmentsResponse struct {
	KodeKomponen     string                          `json:"kode_komponen"`
	KodeKelompok     string                          `json:"kode_kelompok"`
	PeerScoresHidden bool                            `json:"peer_scores_hidden"`
	Assessments      []repository.GroupAssessmentRow `json:"assessments"`
}

type AssessmentStore interface {
	GroupComponentExists(ctx context.Context, kodeKomponen, kodeKelompok string) (bool, error)
	GetGroupAssessmentsByComponent(ctx context.Context, kodeKomponen, kodeKelompok string) ([]repository.GroupAssessmentRow, error)
}

type AssessmentService struct {
	store  AssessmentStore
	secLog *slog.Logger
}

func NewAssessmentService(store AssessmentStore, secLog *slog.Logger) *AssessmentService {
	if secLog == nil {
		secLog = slog.Default()
	}
	return &AssessmentService{
		store:  store,
		secLog: secLog,
	}
}

func (s *AssessmentService) GetGroupAssessments(
	ctx context.Context,
	actorID int64,
	role string,
	kodeKomponen string,
	kodeKelompok string,
) (*GroupAssessmentsResponse, error) {
	if role != "koordinator" && role != "dosen" && role != "mitra" {
		s.secLog.Warn("security_access_denied",
			"event", "rbac_violation",
			"actor_id", actorID,
			"role", role,
			"resource", "/api/v1/components/"+kodeKomponen+"/groups/"+kodeKelompok+"/assessments",
			"reason", "role_not_permitted",
		)
		return nil, domain.NewNotFoundError("Data penilaian kelompok tidak ditemukan")
	}

	exists, err := s.store.GroupComponentExists(ctx, kodeKomponen, kodeKelompok)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, domain.NewNotFoundError("Data penilaian kelompok tidak ditemukan")
	}

	allRows, err := s.store.GetGroupAssessmentsByComponent(ctx, kodeKomponen, kodeKelompok)
	if err != nil {
		return nil, err
	}

	// AC-3: Koordinator sees all assessments unconditionally.
	if role == "koordinator" {
		if allRows == nil {
			allRows = []repository.GroupAssessmentRow{}
		}
		return &GroupAssessmentsResponse{
			KodeKomponen:     kodeKomponen,
			KodeKelompok:     kodeKelompok,
			PeerScoresHidden: false,
			Assessments:      allRows,
		}, nil
	}

	// Evaluator (dosen / mitra): find requester's own assessment record.
	var requesterRow *repository.GroupAssessmentRow
	for i := range allRows {
		if allRows[i].PenilaiID == actorID {
			requesterRow = &allRows[i]
			break
		}
	}

	// Unassigned assessor cannot enumerate other groups -> uniform 404
	if requesterRow == nil {
		s.secLog.Warn("security_access_denied",
			"event", "unassigned_group_assessment_access",
			"actor_id", actorID,
			"role", role,
			"resource", "/api/v1/components/"+kodeKomponen+"/groups/"+kodeKelompok+"/assessments",
			"reason", "assessor_not_assigned",
		)
		return nil, domain.NewNotFoundError("Data penilaian kelompok tidak ditemukan")
	}

	// AC-1 (T2 Anti-Anchoring): While requester's status is still "draf", return 0 items.
	if requesterRow.Status != "dikirim" {
		return &GroupAssessmentsResponse{
			KodeKomponen:     kodeKomponen,
			KodeKelompok:     kodeKelompok,
			PeerScoresHidden: true,
			Assessments:      []repository.GroupAssessmentRow{},
		}, nil
	}

	// AC-2: Requester has submitted ("dikirim") -> show requester's assessment + peer assessments that are also "dikirim".
	visible := make([]repository.GroupAssessmentRow, 0, len(allRows))
	for _, row := range allRows {
		if row.PenilaiID == actorID || row.Status == "dikirim" {
			visible = append(visible, row)
		}
	}

	return &GroupAssessmentsResponse{
		KodeKomponen:     kodeKomponen,
		KodeKelompok:     kodeKelompok,
		PeerScoresHidden: false,
		Assessments:      visible,
	}, nil
}