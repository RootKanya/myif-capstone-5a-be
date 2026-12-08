package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
)

type CriteriaScoreRow struct {
	NamaKriteria string
	BobotPersen  int
	Scores       []int
}

type ComponentRecapRow struct {
	ComponentID       int64
	KodeKomponen      string
	NamaKomponen      string
	BobotKomponen     int
	Status            string // "berjalan", "final", "dirilis"
	NilaiPenyesuaian  *string
	AlasanPenyesuaian *string
	Kriteria          []CriteriaScoreRow
	CatatanAnonim     []string
}

type GroupRecapRow struct {
	KelompokMitraID int64
	KodeKelompok    string
	NamaKelompok    string
	KodeMitra       string
	NamaMitra       string
	JudulProyek     string
	Components      []ComponentRecapRow
}

type RecapRepository struct {
	db *sql.DB
}

func NewRecapRepository(db *sql.DB) *RecapRepository {
	return &RecapRepository{db: db}
}

// IsStudentInGroup verifies whether userID (from users.id) belongs to kodeKelompok.
// Note: Adjust the join/column if mahasiswa membership is mapped via users.identifier -> kelompok_mitra.
func (r *RecapRepository) IsStudentInGroup(ctx context.Context, userID int64, kodeKelompok string) (bool, error) {
	var exists bool
	query := `
		SELECT EXISTS (
			SELECT 1
			FROM kelompok_mitra km
			WHERE km.kode_kelompok = $1
			  AND km.user_id = $2
		)`
	if err := r.db.QueryRowContext(ctx, query, kodeKelompok, userID).Scan(&exists); err != nil {
		return false, err
	}
	return exists, nil
}

// GetGroupComponents fetches all components and submitted assessment scores/notes for a group.
// Intentionally omits penilai_id / evaluator names at the SQL layer (AC-6, AC-7).
func (r *RecapRepository) GetGroupComponents(ctx context.Context, kodeKelompok string) ([]ComponentRecapRow, error) {
	compQuery := `
		SELECT
			c.id,
			c.kode,
			c.nama,
			c.bobot_komponen,
			COALESCE(cr.status, 'berjalan') AS status,
			cr.nilai_penyesuaian::text,
			cr.alasan_penyesuaian
		FROM kelompok_mitra km
		CROSS JOIN components c
		LEFT JOIN component_results cr
			ON cr.kelompok_mitra_id = km.id AND cr.component_id = c.id
		WHERE km.kode_kelompok = $1
		ORDER BY c.id ASC`

	rows, err := r.db.QueryContext(ctx, compQuery, kodeKelompok)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var components []ComponentRecapRow
	for rows.Next() {
		var comp ComponentRecapRow
		var adjVal, adjReason sql.NullString
		if err := rows.Scan(
			&comp.ComponentID,
			&comp.KodeKomponen,
			&comp.NamaKomponen,
			&comp.BobotKomponen,
			&comp.Status,
			&adjVal,
			&adjReason,
		); err != nil {
			return nil, err
		}
		if adjVal.Valid {
			v := adjVal.String
			comp.NilaiPenyesuaian = &v
		}
		if adjReason.Valid {
			v := adjReason.String
			comp.AlasanPenyesuaian = &v
		}
		components = append(components, comp)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range components {
		kriteria, notes, err := r.getComponentDetails(ctx, kodeKelompok, components[i].ComponentID)
		if err != nil {
			return nil, err
		}
		components[i].Kriteria = kriteria
		components[i].CatatanAnonim = notes
	}

	return components, nil
}

func (r *RecapRepository) getComponentDetails(ctx context.Context, kodeKelompok string, componentID int64) ([]CriteriaScoreRow, []string, error) {
	// Fetch anonymized notes from submitted assessments only
	noteQuery := `
		SELECT COALESCE(ast.catatan, '')
		FROM assessments ast
		JOIN assignments asg ON asg.id = ast.assignment_id
		JOIN kelompok_mitra km ON km.id = asg.kelompok_mitra_id
		WHERE km.kode_kelompok = $1
		  AND asg.component_id = $2
		  AND ast.status = 'dikirim'
		ORDER BY ast.id ASC`

	noteRows, err := r.db.QueryContext(ctx, noteQuery, kodeKelompok, componentID)
	if err != nil {
		return nil, nil, err
	}
	defer noteRows.Close()

	var notes []string
	for noteRows.Next() {
		var note string
		if err := noteRows.Scan(&note); err != nil {
			return nil, nil, err
		}
		if trimmed := strings.TrimSpace(note); trimmed != "" {
			notes = append(notes, trimmed)
		}
	}
	if err := noteRows.Err(); err != nil {
		return nil, nil, err
	}

	// Fetch criteria and all submitted scores per criterion
	scoreQuery := `
		SELECT
			rc.id,
			rc.nama,
			rc.bobot_persen,
			sc.skor
		FROM components c
		JOIN rubric_criteria rc ON rc.rubric_id = c.rubric_id
		LEFT JOIN assignments asg
			ON asg.component_id = c.id
			AND asg.kelompok_mitra_id = (SELECT id FROM kelompok_mitra WHERE kode_kelompok = $1)
		LEFT JOIN assessments ast
			ON ast.assignment_id = asg.id
			AND ast.status = 'dikirim'
		LEFT JOIN assessment_scores sc
			ON sc.assessment_id = ast.id
			AND sc.criterion_id = rc.id
		WHERE c.id = $2
		ORDER BY rc.id ASC, sc.id ASC`

	scoreRows, err := r.db.QueryContext(ctx, scoreQuery, kodeKelompok, componentID)
	if err != nil {
		return nil, nil, err
	}
	defer scoreRows.Close()

	criteriaMap := make(map[int64]*CriteriaScoreRow)
	var orderedIDs []int64

	for scoreRows.Next() {
		var critID int64
		var nama string
		var bobot int
		var skor sql.NullInt64

		if err := scoreRows.Scan(&critID, &nama, &bobot, &skor); err != nil {
			return nil, nil, err
		}
		entry, exists := criteriaMap[critID]
		if !exists {
			entry = &CriteriaScoreRow{
				NamaKriteria: nama,
				BobotPersen:  bobot,
			}
			criteriaMap[critID] = entry
			orderedIDs = append(orderedIDs, critID)
		}
		if skor.Valid {
			entry.Scores = append(entry.Scores, int(skor.Int64))
		}
	}
	if err := scoreRows.Err(); err != nil {
		return nil, nil, err
	}

	kriteria := make([]CriteriaScoreRow, 0, len(orderedIDs))
	for _, id := range orderedIDs {
		kriteria = append(kriteria, *criteriaMap[id])
	}

	return kriteria, notes, nil
}

// GetAllGroupsRecapData loads all groups and their component results for CSV export (M5-10).
func (r *RecapRepository) GetAllGroupsRecapData(ctx context.Context) ([]GroupRecapRow, error) {
	groupQuery := `
		SELECT
			id,
			kode_kelompok,
			nama_kelompok,
			kode_mitra,
			nama_mitra,
			COALESCE(judul_proyek, '')
		FROM kelompok_mitra
		ORDER BY kode_kelompok ASC`

	rows, err := r.db.QueryContext(ctx, groupQuery)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var groups []GroupRecapRow
	for rows.Next() {
		var g GroupRecapRow
		if err := rows.Scan(
			&g.KelompokMitraID,
			&g.KodeKelompok,
			&g.NamaKelompok,
			&g.KodeMitra,
			&g.NamaMitra,
			&g.JudulProyek,
		); err != nil {
			return nil, err
		}
		groups = append(groups, g)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range groups {
		comps, err := r.GetGroupComponents(ctx, groups[i].KodeKelompok)
		if err != nil {
			return nil, fmt.Errorf("load components for %s: %w", groups[i].KodeKelompok, err)
		}
		groups[i].Components = comps
	}

	return groups, nil
}