package repository

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
)

type ComponentLifecycleRepository struct {
	db *sql.DB
}

func NewComponentLifecycleRepository(db *sql.DB) *ComponentLifecycleRepository {
	return &ComponentLifecycleRepository{db: db}
}

// Finalize memeriksa seluruh penilai lalu mengubah status hasil menjadi final.
func (r *ComponentLifecycleRepository) Finalize(ctx context.Context, kodeKomponen string, kelompokMitraID int64) (*domain.ComponentResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	// Buat baris hasil jika belum ada agar pengecekan penilai yang belum mengirim
	// tetap menghasilkan BELUM_LENGKAP, bukan dianggap komponen tidak ditemukan.
	_, err = tx.ExecContext(ctx, `
		INSERT INTO component_results (kelompok_mitra_id, component_id, status)
		SELECT km.id, c.id, 'berjalan'
		FROM kelompok_mitra km
		CROSS JOIN components c
		WHERE km.id = $1 AND c.kode = $2
		ON CONFLICT (kelompok_mitra_id, component_id) DO NOTHING`,
		kelompokMitraID, kodeKomponen,
	)
	if err != nil {
		return nil, err
	}

	result, err := lockComponentResult(ctx, tx, kodeKomponen, kelompokMitraID)
	if err != nil {
		return nil, err
	}
	if result.Status == "dirilis" {
		return nil, domain.NewConflictError("STATUS_SUDAH_DIRILIS", "Komponen sudah dirilis")
	}
	if result.Status == "final" {
		return nil, domain.NewConflictError("KOMPONEN_SUDAH_FINAL", "Komponen sudah difinalisasi")
	}

	var totalPenilai, penilaiTerkirim int
	err = tx.QueryRowContext(ctx, `
		SELECT COUNT(asg.id), COUNT(*) FILTER (WHERE ast.status = 'dikirim')
		FROM assignments asg
		LEFT JOIN assessments ast ON ast.assignment_id = asg.id
		WHERE asg.kelompok_mitra_id = $1
		  AND asg.component_id = $2`,
		kelompokMitraID, result.ComponentID,
	).Scan(&totalPenilai, &penilaiTerkirim)
	if err != nil {
		return nil, err
	}
	if penilaiTerkirim < 2 || penilaiTerkirim != totalPenilai {
		return nil, domain.NewConflictError("BELUM_LENGKAP", "Minimal dua penilaian harus dikirim dan tidak boleh ada penilaian draf")
	}

	if err := updateComponentStatus(ctx, tx, result.ID, "final"); err != nil {
		return nil, err
	}
	result.Status = "final"
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// Adjust menyimpan nilai dan alasannya selama hasil belum dirilis.
func (r *ComponentLifecycleRepository) Adjust(ctx context.Context, kodeKomponen string, kelompokMitraID int64, nilai string, alasan string) (*domain.ComponentResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := lockComponentResult(ctx, tx, kodeKomponen, kelompokMitraID)
	if err != nil {
		return nil, err
	}
	if result.Status == "dirilis" {
		return nil, domain.NewConflictError("STATUS_SUDAH_DIRILIS", "Nilai yang sudah dirilis tidak dapat disesuaikan")
	}

	_, err = tx.ExecContext(ctx, `
		UPDATE component_results
		SET nilai_penyesuaian = $1::numeric(5,2),
		    alasan_penyesuaian = $2,
		    updated_at = NOW()
		WHERE id = $3`, nilai, alasan, result.ID)
	if err != nil {
		return nil, err
	}
	number := json.Number(nilai)
	result.NilaiPenyesuaian = &number
	result.AlasanPenyesuaian = &alasan
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// Reopen membuka hasil final dan mencatat alasan ke security_audit_logs.
func (r *ComponentLifecycleRepository) Reopen(ctx context.Context, kodeKomponen string, kelompokMitraID int64, actorID int64, alasan string) (*domain.ComponentResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := lockComponentResult(ctx, tx, kodeKomponen, kelompokMitraID)
	if err != nil {
		return nil, err
	}
	if result.Status != "final" {
		return nil, domain.NewConflictError("STATUS_BUKAN_FINAL", "Hanya komponen berstatus final yang dapat dibuka kembali")
	}

	if err := updateComponentStatus(ctx, tx, result.ID, "berjalan"); err != nil {
		return nil, err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO security_audit_logs
			(actor_id, role, event_type, resource, reason, created_at)
		VALUES ($1, 'koordinator', 'component_reopened', $2, $3, NOW())`,
		actorID, fmt.Sprintf("component_result:%d", result.ID), alasan,
	)
	if err != nil {
		return nil, err
	}
	result.Status = "berjalan"
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

// Release mengubah hasil final menjadi dirilis agar dapat ditampilkan ke mahasiswa.
func (r *ComponentLifecycleRepository) Release(ctx context.Context, kodeKomponen string, kelompokMitraID int64) (*domain.ComponentResult, error) {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	result, err := lockComponentResult(ctx, tx, kodeKomponen, kelompokMitraID)
	if err != nil {
		return nil, err
	}
	if result.Status != "final" {
		return nil, domain.NewConflictError("BELUM_FINAL", "Komponen harus berstatus final sebelum dirilis")
	}
	if err := updateComponentStatus(ctx, tx, result.ID, "dirilis"); err != nil {
		return nil, err
	}
	result.Status = "dirilis"
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return result, nil
}

func lockComponentResult(ctx context.Context, tx *sql.Tx, kodeKomponen string, kelompokMitraID int64) (*domain.ComponentResult, error) {
	var result domain.ComponentResult
	var nilaiGabungan, nilaiPenyesuaian, alasan sql.NullString
	err := tx.QueryRowContext(ctx, `
		SELECT cr.id, cr.kelompok_mitra_id, cr.component_id,
		       cr.nilai_gabungan::text, cr.nilai_penyesuaian::text,
		       cr.alasan_penyesuaian, cr.status, cr.perlu_kalibrasi
		FROM component_results cr
		JOIN components c ON c.id = cr.component_id
		WHERE c.kode = $1 AND cr.kelompok_mitra_id = $2
		FOR UPDATE OF cr`, kodeKomponen, kelompokMitraID,
	).Scan(&result.ID, &result.KelompokMitraID, &result.ComponentID,
		&nilaiGabungan, &nilaiPenyesuaian, &alasan, &result.Status, &result.PerluKalibrasi)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, domain.NewNotFoundError("Komponen atau kelompok-mitra tidak ditemukan")
	}
	if err != nil {
		return nil, err
	}
	if nilaiGabungan.Valid {
		n := json.Number(nilaiGabungan.String)
		result.NilaiGabungan = &n
	}
	if nilaiPenyesuaian.Valid {
		n := json.Number(nilaiPenyesuaian.String)
		result.NilaiPenyesuaian = &n
	}
	if alasan.Valid {
		result.AlasanPenyesuaian = &alasan.String
	}
	return &result, nil
}

func updateComponentStatus(ctx context.Context, tx *sql.Tx, resultID int64, status string) error {
	_, err := tx.ExecContext(ctx, `
		UPDATE component_results
		SET status = $1, updated_at = NOW()
		WHERE id = $2`, status, resultID)
	return err
}
