package repository

import (
	"context"
	"database/sql"
)

type AssessmentCriterionDetail struct {
	CriterionID  int64  `json:"criterion_id"`
	NamaKriteria string `json:"nama_kriteria"`
	BobotPersen  int    `json:"bobot_persen"`
	Skor         int    `json:"skor"`
}

type GroupAssessmentRow struct {
	AssessmentID   int64                       `json:"assessment_id"`
	AssignmentID   int64                       `json:"assignment_id"`
	PenilaiID      int64                       `json:"penilai_id"`
	NamaPenilai    string                      `json:"nama_penilai"`
	PeranPenilai   string                      `json:"peran_penilai"`
	Status         string                      `json:"status"` // "draf" or "dikirim"
	Catatan        string                      `json:"catatan"`
	SubmittedAt    *string                     `json:"submitted_at,omitempty"`
	DetailKriteria []AssessmentCriterionDetail `json:"detail_kriteria"`
}

type AssessmentRepository struct {
	db *sql.DB
}

func NewAssessmentRepository(db *sql.DB) *AssessmentRepository {
	return &AssessmentRepository{db: db}
}

// GroupComponentExists checks if both the component and group exist (to distinguish 404 vs empty list).
func (r *AssessmentRepository) GroupComponentExists(ctx context.Context, kodeKomponen, kodeKelompok string) (bool, error) {
	var exists bool
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM components c
			CROSS JOIN kelompok_mitra km
			WHERE c.kode = $1
			  AND km.kode_kelompok = $2
		)`
	if err := r.db.QueryRowContext(ctx, query, kodeKomponen, kodeKelompok).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// GetGroupAssessmentsByComponent retrieves all evaluator assessments for a group and component.
func (r *AssessmentRepository) GetGroupAssessmentsByComponent(ctx context.Context, kodeKomponen, kodeKelompok string) ([]GroupAssessmentRow, error) {
	query := `
		SELECT
			ast.id,
			asg.id,
			u.id,
			u.nama,
			u.role,
			ast.status,
			COALESCE(ast.catatan, ''),
			ast.submitted_at::text
		FROM assignments asg
		JOIN components c ON c.id = asg.component_id
		JOIN kelompok_mitra km ON km.id = asg.kelompok_mitra_id
		JOIN users u ON u.id = asg.penilai_id
		JOIN assessments ast ON ast.assignment_id = asg.id
		WHERE c.kode = $1
		  AND km.kode_kelompok = $2
		ORDER BY ast.id ASC`

	rows, err := r.db.QueryContext(ctx, query, kodeKomponen, kodeKelompok)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var list []GroupAssessmentRow
	for rows.Next() {
		var item GroupAssessmentRow
		var submitted sql.NullString
		if err := rows.Scan(
			&item.AssessmentID,
			&item.AssignmentID,
			&item.PenilaiID,
			&item.NamaPenilai,
			&item.PeranPenilai,
			&item.Status,
			&item.Catatan,
			&submitted,
		); err != nil {
			return nil, err
		}
		if submitted.Valid {
			v := submitted.String
			item.SubmittedAt = &v
		}
		list = append(list, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range list {
		details, err := r.getAssessmentScores(ctx, list[i].AssessmentID)
		if err != nil {
			return nil, err
		}
		list[i].DetailKriteria = details
	}

	return list, nil
}

func (r *AssessmentRepository) getAssessmentScores(ctx context.Context, assessmentID int64) ([]AssessmentCriterionDetail, error) {
	query := `
		SELECT
			rc.id,
			rc.nama,
			rc.bobot_persen,
			sc.skor
		FROM assessment_scores sc
		JOIN rubric_criteria rc ON rc.id = sc.criterion_id
		WHERE sc.assessment_id = $1
		ORDER BY rc.id ASC`

	rows, err := r.db.QueryContext(ctx, query, assessmentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var details []AssessmentCriterionDetail
	for rows.Next() {
		var d AssessmentCriterionDetail
		if err := rows.Scan(&d.CriterionID, &d.NamaKriteria, &d.BobotPersen, &d.Skor); err != nil {
			return nil, err
		}
		details = append(details, d)
	}
	return details, rows.Err()
}