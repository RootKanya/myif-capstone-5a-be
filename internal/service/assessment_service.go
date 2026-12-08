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

type SubmitAssessmentResponse struct {
	AssessmentID    int64                      `json:"assessment_id"`
	Status          string                     `json:"status"`
	SubmittedAt     string                     `json:"submitted_at"`
	RubricLocked    bool                       `json:"rubric_locked"`
	NilaiGabungan   string                     `json:"nilai_gabungan"`
	PerluKalibrasi  bool                       `json:"perlu_kalibrasi"`
	KriteriaTerpicu []string                   `json:"kriteria_terpicu,omitempty"`
	DetailKriteria  []CalculatedCriterionScore `json:"detail_kriteria"`
}

type AssessmentStore interface {
	GroupComponentExists(ctx context.Context, kodeKomponen, kodeKelompok string) (bool, error)
	GetGroupAssessmentsByComponent(ctx context.Context, kodeKomponen, kodeKelompok string) ([]repository.GroupAssessmentRow, error)
	BeginSubmitTx(ctx context.Context) (repository.SubmitTx, error)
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

	var requesterRow *repository.GroupAssessmentRow
	for i := range allRows {
		if allRows[i].PenilaiID == actorID {
			requesterRow = &allRows[i]
			break
		}
	}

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

	if requesterRow.Status != "dikirim" {
		return &GroupAssessmentsResponse{
			KodeKomponen:     kodeKomponen,
			KodeKelompok:     kodeKelompok,
			PeerScoresHidden: true,
			Assessments:      []repository.GroupAssessmentRow{},
		}, nil
	}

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

func (s *AssessmentService) SubmitAssessment(
	ctx context.Context,
	actorID int64,
	role string,
	assessmentID int64,
) (*SubmitAssessmentResponse, error) {
	if role != "dosen" && role != "mitra" {
		s.secLog.Warn("security_access_denied",
			"event", "rbac_violation",
			"actor_id", actorID,
			"role", role,
			"resource", "/api/v1/assessments/submit",
			"reason", "assessor_role_required",
		)
		return nil, domain.NewForbiddenError("Hanya dosen atau mitra penilai yang dapat mengirim penilaian")
	}

	tx, err := s.store.BeginSubmitTx(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		_ = tx.Rollback()
	}()

	locked, err := tx.LockAssessmentForSubmit(ctx, assessmentID)
	if err != nil {
		return nil, err
	}
	if locked == nil {
		return nil, domain.NewNotFoundError("Penilaian tidak ditemukan")
	}

	if locked.PenilaiID != actorID {
		s.secLog.Warn("security_access_denied",
			"event", "ownership_violation",
			"actor_id", actorID,
			"role", role,
			"assessment_id", assessmentID,
			"reason", "not_assessment_owner",
		)
		return nil, domain.NewForbiddenError("Anda tidak berhak mengirim penilaian milik penilai lain")
	}

	if locked.ComponentState == "final" || locked.ComponentState == "dirilis" {
		return nil, domain.NewConflictError("KOMPONEN_SUDAH_FINAL", "Komponen sudah difinalisasi sehingga penilaian baru tidak dapat dikirim")
	}

	if locked.AssessmentState == "dikirim" {
		return nil, domain.NewConflictError("SUDAH_DIKIRIM", "Penilaian ini sudah dikirim dan terkunci permanen")
	}

	complete, err := tx.ValidateAllCriteriaScored(ctx, assessmentID, locked.RubricID)
	if err != nil {
		return nil, err
	}
	if !complete {
		return nil, domain.NewValidationError("Seluruh kriteria rubrik wajib diisi dengan skor 0-100 sebelum mengirim penilaian")
	}

	if err := tx.LockRubric(ctx, locked.RubricID); err != nil {
		return nil, err
	}

	submittedAt, err := tx.MarkAssessmentSubmitted(ctx, assessmentID)
	if err != nil {
		return nil, err
	}

	batches, err := tx.GetSubmittedScoresByCriterion(ctx, locked.KelompokMitraID, locked.ComponentID, locked.RubricID)
	if err != nil {
		return nil, err
	}

	calcInputs := make([]CriterionCalibrationInput, 0, len(batches))
	for _, b := range batches {
		calcInputs = append(calcInputs, CriterionCalibrationInput{
			CriterionID:  b.CriterionID,
			NamaKriteria: b.NamaKriteria,
			BobotPersen:  b.BobotPersen,
			Scores:       b.Scores,
		})
	}

	agg := CalculateComponentAggregation(calcInputs)

	if err := tx.UpsertComponentAggregate(ctx, locked.KelompokMitraID, locked.ComponentID, agg.NilaiGabungan, agg.PerluKalibrasi); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &SubmitAssessmentResponse{
		AssessmentID:    assessmentID,
		Status:          "dikirim",
		SubmittedAt:     submittedAt,
		RubricLocked:    true,
		NilaiGabungan:   agg.NilaiGabungan,
		PerluKalibrasi:  agg.PerluKalibrasi,
		KriteriaTerpicu: agg.KriteriaTerpicu,
		DetailKriteria:  agg.DetailPerKriteria,
	}, nil
}
