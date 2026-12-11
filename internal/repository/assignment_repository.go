package repository

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
)

type CreateAssignmentInput struct {
	ComponentKode string `json:"component_kode"`
	KodeKelompok  string `json:"kode_kelompok"`
	PenilaiID     int64  `json:"penilai_id"`
	PeranPenilai  string `json:"peran_penilai"`
}

type AssignmentItem struct {
	AssignmentID  int64  `json:"assignment_id"`
	AssessmentID  int64  `json:"assessment_id"`
	ComponentKode string `json:"component_kode"`
	NamaKomponen  string `json:"nama_komponen"`
	KodeKelompok  string `json:"kode_kelompok"`
	NamaKelompok  string `json:"nama_kelompok"`
	PeranPenilai  string `json:"peran_penilai"`
	LabelPenilai  string `json:"label_penilai"`
	Status        string `json:"status"`
}

type CriterionScoreInput struct {
	CriterionID int64 `json:"criterion_id"`
	Skor        int   `json:"skor"`
}

type SaveDraftInput struct {
	Scores  []CriterionScoreInput `json:"scores"`
	Catatan string                `json:"catatan"`
}

type AssignmentRepository struct {
	db *sql.DB
}

func NewAssignmentRepository(db *sql.DB) *AssignmentRepository {
	return &AssignmentRepository{db: db}
}

func (r *AssignmentRepository) CreateAssignment(ctx context.Context, req CreateAssignmentInput) (*AssignmentItem, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var componentID int64
	var namaKomponen string
	err = tx.QueryRowContext(ctx, `SELECT id, nama FROM components WHERE kode = $1`, req.ComponentKode).
		Scan(&componentID, &namaKomponen)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.NewNotFoundError("Komponen penilaian tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}

	var kelompokMitraID int64
	var namaKelompok string
	err = tx.QueryRowContext(ctx, `
		SELECT id, nama_kelompok
		FROM kelompok_mitra
		WHERE kode_kelompok = $1
		ORDER BY id ASC
		LIMIT 1`, req.KodeKelompok).Scan(&kelompokMitraID, &namaKelompok)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.NewNotFoundError("Kelompok tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}

	var actualRole string
	err = tx.QueryRowContext(ctx, `SELECT role FROM users WHERE id = $1`, req.PenilaiID).Scan(&actualRole)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.NewNotFoundError("Pengguna penilai tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	if actualRole != "dosen" && actualRole != "mitra" {
		return nil, domain.NewValidationError("Penilai harus memiliki peran dosen atau mitra")
	}
	if req.PeranPenilai != "" && req.PeranPenilai != actualRole {
		return nil, domain.NewValidationError("peran_penilai tidak sesuai dengan peran pengguna di sistem")
	}

	// Lock existing assignments for this (kelompok_mitra, component) pair to prevent quota race
	rows, err := tx.QueryContext(ctx, `
		SELECT penilai_id
		FROM assignments
		WHERE kelompok_mitra_id = $1 AND component_id = $2
		FOR UPDATE`, kelompokMitraID, componentID)
	if err != nil {
		return nil, err
	}
	var existingCount int
	for rows.Next() {
		var existingPenilaiID int64
		if err := rows.Scan(&existingPenilaiID); err != nil {
			rows.Close()
			return nil, err
		}
		if existingPenilaiID == req.PenilaiID {
			rows.Close()
			return nil, domain.NewConflictError("PENILAI_SUDAH_DITUGASKAN", "Penilai sudah ditugaskan pada kelompok dan komponen ini")
		}
		existingCount++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()

	if existingCount >= 4 {
		return nil, domain.NewConflictError("KUOTA_PENILAI_PENUH", "Maksimal 4 penilai per kelompok pada setiap komponen")
	}

	labelPenilai := fmt.Sprintf("user_%d", existingCount+1)

	var assignmentID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO assignments (penilai_id, kelompok_mitra_id, component_id)
		VALUES ($1, $2, $3)
		RETURNING id`, req.PenilaiID, kelompokMitraID, componentID).Scan(&assignmentID)
	if err != nil {
		return nil, err
	}

	var assessmentID int64
	err = tx.QueryRowContext(ctx, `
		INSERT INTO assessments (assignment_id, label_penilai, status)
		VALUES ($1, $2, 'draf')
		RETURNING id`, assignmentID, labelPenilai).Scan(&assessmentID)
	if err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &AssignmentItem{
		AssignmentID:  assignmentID,
		AssessmentID:  assessmentID,
		ComponentKode: req.ComponentKode,
		NamaKomponen:  namaKomponen,
		KodeKelompok:  req.KodeKelompok,
		NamaKelompok:  namaKelompok,
		PeranPenilai:  actualRole,
		LabelPenilai:  labelPenilai,
		Status:        "draf",
	}, nil
}

func (r *AssignmentRepository) ListMyAssignments(ctx context.Context, penilaiID int64) ([]AssignmentItem, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT
			asg.id,
			ast.id,
			c.kode,
			c.nama,
			km.kode_kelompok,
			km.nama_kelompok,
			u.role,
			COALESCE(ast.label_penilai, ''),
			ast.status
		FROM assignments asg
		JOIN assessments ast ON ast.assignment_id = asg.id
		JOIN components c ON c.id = asg.component_id
		JOIN kelompok_mitra km ON km.id = asg.kelompok_mitra_id
		JOIN users u ON u.id = asg.penilai_id
		WHERE asg.penilai_id = $1
		ORDER BY asg.id ASC`, penilaiID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]AssignmentItem, 0)
	for rows.Next() {
		var item AssignmentItem
		if err := rows.Scan(
			&item.AssignmentID,
			&item.AssessmentID,
			&item.ComponentKode,
			&item.NamaKomponen,
			&item.KodeKelompok,
			&item.NamaKelompok,
			&item.PeranPenilai,
			&item.LabelPenilai,
			&item.Status,
		); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (r *AssignmentRepository) SaveDraftAssessment(ctx context.Context, assessmentID, actorID int64, req SaveDraftInput) (*GroupAssessmentRow, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var ownerID, assignmentID, rubricID, componentID, kelompokMitraID int64
	var status, namaPenilai, peranPenilai string
	err = tx.QueryRowContext(ctx, `
		SELECT
			asg.penilai_id,
			asg.id,
			c.rubric_id,
			c.id,
			asg.kelompok_mitra_id,
			ast.status,
			u.nama,
			u.role
		FROM assessments ast
		JOIN assignments asg ON asg.id = ast.assignment_id
		JOIN components c ON c.id = asg.component_id
		JOIN users u ON u.id = asg.penilai_id
		WHERE ast.id = $1
		FOR UPDATE OF ast`, assessmentID).
		Scan(&ownerID, &assignmentID, &rubricID, &componentID, &kelompokMitraID, &status, &namaPenilai, &peranPenilai)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.NewNotFoundError("Data penilaian tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}

	// Uniform 404 anti-enumeration when another assessor accesses this assessment ID
	if ownerID != actorID {
		return nil, domain.NewNotFoundError("Data penilaian tidak ditemukan")
	}
	if status == "dikirim" {
		return nil, domain.NewConflictError("SUDAH_DIKIRIM", "Penilaian yang sudah dikirim tidak dapat diubah")
	}

	var compStatus string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM component_results
		WHERE kelompok_mitra_id = $1 AND component_id = $2`,
		kelompokMitraID, componentID).Scan(&compStatus)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	if compStatus == "final" || compStatus == "dirilis" {
		return nil, domain.NewConflictError("NILAI_TERKUNCI", "Komponen sudah dikunci sehingga draf tidak dapat diubah")
	}

	// Load valid criteria for this rubric
	critRows, err := tx.QueryContext(ctx, `
		SELECT id, nama, bobot_persen
		FROM rubric_criteria
		WHERE rubric_id = $1`, rubricID)
	if err != nil {
		return nil, err
	}
	type critMeta struct {
		nama  string
		bobot int
	}
	validCriteria := make(map[int64]critMeta)
	for critRows.Next() {
		var cid int64
		var cm critMeta
		if err := critRows.Scan(&cid, &cm.nama, &cm.bobot); err != nil {
			critRows.Close()
			return nil, err
		}
		validCriteria[cid] = cm
	}
	if err := critRows.Err(); err != nil {
		critRows.Close()
		return nil, err
	}
	critRows.Close()

	seen := make(map[int64]struct{}, len(req.Scores))
	for _, s := range req.Scores {
		if s.Skor < 0 || s.Skor > 100 {
			return nil, domain.NewValidationError("Skor kriteria wajib bilangan bulat antara 0 hingga 100")
		}
		if _, ok := validCriteria[s.CriterionID]; !ok {
			return nil, domain.NewValidationError("criterion_id tidak sesuai dengan rubrik komponen ini")
		}
		if _, dup := seen[s.CriterionID]; dup {
			return nil, domain.NewValidationError("Terdapat duplikasi criterion_id dalam payload")
		}
		seen[s.CriterionID] = struct{}{}

		_, err = tx.ExecContext(ctx, `
			INSERT INTO assessment_scores (assessment_id, criterion_id, skor)
			VALUES ($1, $2, $3)
			ON CONFLICT (assessment_id, criterion_id)
			DO UPDATE SET skor = EXCLUDED.skor`, assessmentID, s.CriterionID, s.Skor)
		if err != nil {
			return nil, err
		}
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE assessments
		SET catatan = $1, updated_at = NOW()
		WHERE id = $2`, req.Catatan, assessmentID)
	if err != nil {
		return nil, err
	}

	detailRows, err := tx.QueryContext(ctx, `
		SELECT rc.id, rc.nama, rc.bobot_persen, COALESCE(sc.skor, 0)
		FROM rubric_criteria rc
		LEFT JOIN assessment_scores sc
			ON sc.criterion_id = rc.id AND sc.assessment_id = $1
		WHERE rc.rubric_id = $2
		ORDER BY rc.id ASC`, assessmentID, rubricID)
	if err != nil {
		return nil, err
	}
	defer detailRows.Close()

	details := make([]AssessmentCriterionDetail, 0)
	for detailRows.Next() {
		var d AssessmentCriterionDetail
		if err := detailRows.Scan(&d.CriterionID, &d.NamaKriteria, &d.BobotPersen, &d.Skor); err != nil {
			return nil, err
		}
		details = append(details, d)
	}
	if err := detailRows.Err(); err != nil {
		return nil, err
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return &GroupAssessmentRow{
		AssessmentID:   assessmentID,
		AssignmentID:   assignmentID,
		PenilaiID:      ownerID,
		NamaPenilai:    namaPenilai,
		PeranPenilai:   peranPenilai,
		Status:         "draf",
		Catatan:        req.Catatan,
		DetailKriteria: details,
	}, nil
}
