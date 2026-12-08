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

type LockedAssessmentContext struct {
	AssessmentID    int64
	AssignmentID    int64
	PenilaiID       int64
	AssessmentState string // "draf" or "dikirim"
	ComponentID     int64
	RubricID        int64
	KelompokMitraID int64
	ComponentState  string // "berjalan", "final", "dirilis"
}

type SubmitTx interface {
	LockAssessmentForSubmit(ctx context.Context, assessmentID int64) (*LockedAssessmentContext, error)
	ValidateAllCriteriaScored(ctx context.Context, assessmentID int64, rubricID int64) (bool, error)
	LockRubric(ctx context.Context, rubricID int64) error
	MarkAssessmentSubmitted(ctx context.Context, assessmentID int64) (string, error)
	GetSubmittedScoresByCriterion(ctx context.Context, kelompokMitraID int64, componentID int64, rubricID int64) ([]CriterionScoreBatch, error)
	UpsertComponentAggregate(ctx context.Context, kelompokMitraID int64, componentID int64, nilaiGabungan string, perluKalibrasi bool) error
	Commit() error
	Rollback() error
}

type CriterionScoreBatch struct {
	CriterionID  int64
	NamaKriteria string
	BobotPersen  int
	Scores       []int
}

func (r *AssessmentRepository) BeginSubmitTx(ctx context.Context) (SubmitTx, error) {
	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, err
	}
	return &pgSubmitTx{tx: tx}, nil
}

type pgSubmitTx struct {
	tx *sql.Tx
}

func (t *pgSubmitTx) LockAssessmentForSubmit(ctx context.Context, assessmentID int64) (*LockedAssessmentContext, error) {
	// Ensure component_results row exists before locking so concurrent /submit and /finalize serialize on the exact same row
	initCR := `
		INSERT INTO component_results (kelompok_mitra_id, component_id, status)
		SELECT asg.kelompok_mitra_id, asg.component_id, 'berjalan'
		FROM assessments ast
		JOIN assignments asg ON asg.id = ast.assignment_id
		WHERE ast.id = $1
		ON CONFLICT (kelompok_mitra_id, component_id) DO NOTHING`
	if _, err := t.tx.ExecContext(ctx, initCR, assessmentID); err != nil {
		return nil, err
	}

	// Row-level lock on assessments AND component_results (SELECT ... FOR UPDATE)
	lockQuery := `
		SELECT
			ast.id,
			asg.id,
			asg.penilai_id,
			ast.status,
			asg.component_id,
			c.rubric_id,
			asg.kelompok_mitra_id,
			cr.status
		FROM assessments ast
		JOIN assignments asg ON asg.id = ast.assignment_id
		JOIN components c ON c.id = asg.component_id
		JOIN component_results cr
			ON cr.kelompok_mitra_id = asg.kelompok_mitra_id
			AND cr.component_id = asg.component_id
		WHERE ast.id = $1
		FOR UPDATE OF ast, cr`

	var res LockedAssessmentContext
	err := t.tx.QueryRowContext(ctx, lockQuery, assessmentID).Scan(
		&res.AssessmentID,
		&res.AssignmentID,
		&res.PenilaiID,
		&res.AssessmentState,
		&res.ComponentID,
		&res.RubricID,
		&res.KelompokMitraID,
		&res.ComponentState,
	)
	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &res, nil
}

func (t *pgSubmitTx) ValidateAllCriteriaScored(ctx context.Context, assessmentID int64, rubricID int64) (bool, error) {
	query := `
		SELECT
			COUNT(rc.id) AS total_criteria,
			COUNT(sc.id) FILTER (WHERE sc.skor BETWEEN 0 AND 100) AS valid_scores
		FROM rubric_criteria rc
		LEFT JOIN assessment_scores sc
			ON sc.criterion_id = rc.id
			AND sc.assessment_id = $1
		WHERE rc.rubric_id = $2`

	var total, valid int
	if err := t.tx.QueryRowContext(ctx, query, assessmentID, rubricID).Scan(&total, &valid); err != nil {
		return false, err
	}
	return total > 0 && total == valid, nil
}

func (t *pgSubmitTx) LockRubric(ctx context.Context, rubricID int64) error {
	_, err := t.tx.ExecContext(ctx, `UPDATE rubrics SET is_locked = TRUE WHERE id = $1`, rubricID)
	return err
}

func (t *pgSubmitTx) MarkAssessmentSubmitted(ctx context.Context, assessmentID int64) (string, error) {
	var submittedAt string
	query := `
		UPDATE assessments
		SET status = 'dikirim', submitted_at = NOW(), updated_at = NOW()
		WHERE id = $1
		RETURNING submitted_at::text`
	if err := t.tx.QueryRowContext(ctx, query, assessmentID).Scan(&submittedAt); err != nil {
		return "", err
	}
	return submittedAt, nil
}

func (t *pgSubmitTx) GetSubmittedScoresByCriterion(ctx context.Context, kelompokMitraID int64, componentID int64, rubricID int64) ([]CriterionScoreBatch, error) {
	query := `
		SELECT
			rc.id,
			rc.nama,
			rc.bobot_persen,
			sc.skor
		FROM rubric_criteria rc
		LEFT JOIN assignments asg
			ON asg.kelompok_mitra_id = $1
			AND asg.component_id = $2
		LEFT JOIN assessments ast
			ON ast.assignment_id = asg.id
			AND ast.status = 'dikirim'
		LEFT JOIN assessment_scores sc
			ON sc.assessment_id = ast.id
			AND sc.criterion_id = rc.id
		WHERE rc.rubric_id = $3
		ORDER BY rc.id ASC, ast.id ASC`

	rows, err := t.tx.QueryContext(ctx, query, kelompokMitraID, componentID, rubricID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := make(map[int64]*CriterionScoreBatch)
	var order []int64

	for rows.Next() {
		var cID int64
		var nama string
		var bobot int
		var skor sql.NullInt64

		if err := rows.Scan(&cID, &nama, &bobot, &skor); err != nil {
			return nil, err
		}
		entry, ok := byID[cID]
		if !ok {
			entry = &CriterionScoreBatch{
				CriterionID:  cID,
				NamaKriteria: nama,
				BobotPersen:  bobot,
			}
			byID[cID] = entry
			order = append(order, cID)
		}
		if skor.Valid {
			entry.Scores = append(entry.Scores, int(skor.Int64))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	out := make([]CriterionScoreBatch, 0, len(order))
	for _, id := range order {
		out = append(out, *byID[id])
	}
	return out, nil
}

func (t *pgSubmitTx) UpsertComponentAggregate(ctx context.Context, kelompokMitraID int64, componentID int64, nilaiGabungan string, perluKalibrasi bool) error {
	query := `
		UPDATE component_results
		SET nilai_gabungan = $3::numeric(5,2),
		    perlu_kalibrasi = $4,
		    updated_at = NOW()
		WHERE kelompok_mitra_id = $1
		  AND component_id = $2`
	_, err := t.tx.ExecContext(ctx, query, kelompokMitraID, componentID, nilaiGabungan, perluKalibrasi)
	return err
}

func (t *pgSubmitTx) Commit() error   { return t.tx.Commit() }
func (t *pgSubmitTx) Rollback() error { return t.tx.Rollback() }