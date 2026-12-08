package repository

import (
	"context"
	"database/sql"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
)

type RubricRepository interface {
	RubricCodeVersionExists(ctx context.Context, kode string, versi int) (bool, error)
	CreateRubricWithCriteria(ctx context.Context, req domain.CreateRubricRequest) (*domain.Rubric, error)
	LockRubric(ctx context.Context, rubricID int64) error
	LockRubricByComponentID(ctx context.Context, componentID int64) error
}

type PostgresRubricRepository struct {
	db *sql.DB
}

func NewPostgresRubricRepository(db *sql.DB) *PostgresRubricRepository {
	return &PostgresRubricRepository{db: db}
}

func (r *PostgresRubricRepository) RubricCodeVersionExists(ctx context.Context, kode string, versi int) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(
		ctx,
		`SELECT EXISTS(SELECT 1 FROM rubrics WHERE kode = $1 AND versi = $2)`,
		kode, versi,
	).Scan(&exists)
	return exists, err
}

func (r *PostgresRubricRepository) CreateRubricWithCriteria(ctx context.Context, req domain.CreateRubricRequest) (*domain.Rubric, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	rubric := &domain.Rubric{
		Criteria: make([]domain.RubricCriterion, 0, len(req.Criteria)),
	}

	insertRubricQuery := `
		INSERT INTO rubrics (kode, nama, versi, is_locked)
		VALUES ($1, $2, $3, FALSE)
		RETURNING id, kode, nama, versi, is_locked
	`
	err = tx.QueryRowContext(ctx, insertRubricQuery, req.Kode, req.Nama, req.Versi).
		Scan(&rubric.ID, &rubric.Kode, &rubric.Nama, &rubric.Versi, &rubric.IsLocked)
	if err != nil {
		return nil, err
	}

	insertCriterionQuery := `
		INSERT INTO rubric_criteria (rubric_id, nama, bobot_persen, deskripsi_skala)
		VALUES ($1, $2, $3, $4)
		RETURNING id, rubric_id, nama, bobot_persen, deskripsi_skala
	`
	for _, c := range req.Criteria {
		var saved domain.RubricCriterion
		err = tx.QueryRowContext(ctx, insertCriterionQuery, rubric.ID, c.Nama, c.BobotPersen, c.DeskripsiSkala).
			Scan(&saved.ID, &saved.RubricID, &saved.Nama, &saved.BobotPersen, &saved.DeskripsiSkala)
		if err != nil {
			return nil, err
		}
		rubric.Criteria = append(rubric.Criteria, saved)
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return rubric, nil
}

// LockRubric mengunci versi rubrik secara langsung berdasarkan rubric_id (M5-01).
func (r *PostgresRubricRepository) LockRubric(ctx context.Context, rubricID int64) error {
	_, err := r.db.ExecContext(ctx, `UPDATE rubrics SET is_locked = TRUE WHERE id = $1`, rubricID)
	return err
}

// LockRubricByComponentID mengunci rubrik yang dipakai oleh komponen saat penilaian dikirim (submit).
func (r *PostgresRubricRepository) LockRubricByComponentID(ctx context.Context, componentID int64) error {
	query := `
		UPDATE rubrics
		SET is_locked = TRUE
		WHERE id = (SELECT rubric_id FROM components WHERE id = $1)
	`
	_, err := r.db.ExecContext(ctx, query, componentID)
	return err
}
