package repository

import (
	"context"
	"database/sql"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
)

type UserListItem struct {
	ID         int64   `json:"id"`
	Identifier string  `json:"identifier"`
	Nama       string  `json:"nama"`
	Email      *string `json:"email,omitempty"`
	Role       string  `json:"role"`
}

type GroupListItem struct {
	ID           int64   `json:"id"`
	KodeKelompok string  `json:"kode_kelompok"`
	NamaKelompok string  `json:"nama_kelompok"`
	KodeMitra    *string `json:"kode_mitra,omitempty"`
	NamaMitra    *string `json:"nama_mitra,omitempty"`
	JudulProyek  *string `json:"judul_proyek,omitempty"`
}

type CatalogRepository struct {
	db *sql.DB
}

func NewCatalogRepository(db *sql.DB) *CatalogRepository {
	return &CatalogRepository{db: db}
}

func (r *CatalogRepository) ListUsers(ctx context.Context, roleFilter string) ([]UserListItem, error) {
	query := `
		SELECT id, identifier, nama, email, role
		FROM users
		WHERE ($1 = '' OR role = $1)
		ORDER BY id ASC`
	rows, err := r.db.QueryContext(ctx, query, roleFilter)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]UserListItem, 0)
	for rows.Next() {
		var u UserListItem
		if err := rows.Scan(&u.ID, &u.Identifier, &u.Nama, &u.Email, &u.Role); err != nil {
			return nil, err
		}
		items = append(items, u)
	}
	return items, rows.Err()
}

func (r *CatalogRepository) ListGroups(ctx context.Context) ([]GroupListItem, error) {
	query := `
		SELECT id, kode_kelompok, nama_kelompok, kode_mitra, nama_mitra, judul_proyek
		FROM kelompok_mitra
		ORDER BY id ASC`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]GroupListItem, 0)
	for rows.Next() {
		var g GroupListItem
		if err := rows.Scan(&g.ID, &g.KodeKelompok, &g.NamaKelompok, &g.KodeMitra, &g.NamaMitra, &g.JudulProyek); err != nil {
			return nil, err
		}
		items = append(items, g)
	}
	return items, rows.Err()
}

func (r *CatalogRepository) ListRubrics(ctx context.Context) ([]domain.Rubric, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, kode, nama, versi, is_locked
		FROM rubrics
		ORDER BY kode ASC, versi DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	rubrics := make([]domain.Rubric, 0)
	indexByID := make(map[int64]int)
	for rows.Next() {
		var rb domain.Rubric
		rb.Criteria = make([]domain.RubricCriterion, 0)
		if err := rows.Scan(&rb.ID, &rb.Kode, &rb.Nama, &rb.Versi, &rb.IsLocked); err != nil {
			return nil, err
		}
		indexByID[rb.ID] = len(rubrics)
		rubrics = append(rubrics, rb)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(rubrics) == 0 {
		return rubrics, nil
	}

	cRows, err := r.db.QueryContext(ctx, `
		SELECT id, rubric_id, nama, bobot_persen, deskripsi_skala
		FROM rubric_criteria
		ORDER BY rubric_id ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer cRows.Close()

	for cRows.Next() {
		var c domain.RubricCriterion
		if err := cRows.Scan(&c.ID, &c.RubricID, &c.Nama, &c.BobotPersen, &c.DeskripsiSkala); err != nil {
			return nil, err
		}
		if idx, ok := indexByID[c.RubricID]; ok {
			rubrics[idx].Criteria = append(rubrics[idx].Criteria, c)
		}
	}
	return rubrics, cRows.Err()
}

func (r *CatalogRepository) ListComponents(ctx context.Context) ([]domain.Component, error) {
	rows, err := r.db.QueryContext(ctx, `
		SELECT id, kode, nama, rubric_id, bobot_komponen
		FROM components
		ORDER BY id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]domain.Component, 0)
	for rows.Next() {
		var c domain.Component
		if err := rows.Scan(&c.ID, &c.Kode, &c.Nama, &c.RubricID, &c.BobotKomponen); err != nil {
			return nil, err
		}
		items = append(items, c)
	}
	return items, rows.Err()
}
