package repository

import (
	"context"
	"database/sql"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
)

type ComponentRepository interface {
	RubricExists(ctx context.Context, rubricID int64) (bool, error)
	ComponentKodeExists(ctx context.Context, kode string) (bool, error)
	GetTotalComponentWeight(ctx context.Context) (int, error)
	CreateComponent(ctx context.Context, req domain.CreateComponentRequest) (*domain.Component, error)
}

type PostgresComponentRepository struct {
	db *sql.DB
}

func NewPostgresComponentRepository(db *sql.DB) *PostgresComponentRepository {
	return &PostgresComponentRepository{db: db}
}

func (r *PostgresComponentRepository) RubricExists(ctx context.Context, rubricID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM rubrics WHERE id = $1)`, rubricID).Scan(&exists)
	return exists, err
}

func (r *PostgresComponentRepository) ComponentKodeExists(ctx context.Context, kode string) (bool, error) {
	var exists bool
	err := r.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM components WHERE kode = $1)`, kode).Scan(&exists)
	return exists, err
}

func (r *PostgresComponentRepository) GetTotalComponentWeight(ctx context.Context) (int, error) {
	var total int
	err := r.db.QueryRowContext(ctx, `SELECT COALESCE(SUM(bobot_komponen), 0) FROM components`).Scan(&total)
	return total, err
}

func (r *PostgresComponentRepository) CreateComponent(ctx context.Context, req domain.CreateComponentRequest) (*domain.Component, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	var currentTotal int
	err = tx.QueryRowContext(ctx, `SELECT COALESCE(SUM(bobot_komponen), 0) FROM components`).Scan(&currentTotal)
	if err != nil {
		return nil, err
	}
	if currentTotal+req.BobotKomponen > 100 {
		err = domain.NewConflictError("BOBOT_KOMPONEN_MELEBIHI_100", "Total bobot seluruh komponen tidak boleh melebihi 100")
		return nil, err
	}

	comp := &domain.Component{}
	query := `
		INSERT INTO components (kode, nama, rubric_id, bobot_komponen)
		VALUES ($1, $2, $3, $4)
		RETURNING id, kode, nama, rubric_id, bobot_komponen
	`
	err = tx.QueryRowContext(ctx, query, req.Kode, req.Nama, req.RubricID, req.BobotKomponen).
		Scan(&comp.ID, &comp.Kode, &comp.Nama, &comp.RubricID, &comp.BobotKomponen)
	if err != nil {
		return nil, err
	}

	if err = tx.Commit(); err != nil {
		return nil, err
	}
	return comp, nil
}
