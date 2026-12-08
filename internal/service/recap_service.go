package service

import (
	"bytes"
	"context"
	"encoding/csv"
	"fmt"
	"log/slog"
	"math/big"
	"sort"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/domain"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
)

const errMsgGroupResultNotFound = "Hasil kelompok tidak ditemukan"

// StudentCriteriaResultDTO excludes all evaluator identifiers (AC-7).
type StudentCriteriaResultDTO struct {
	NamaKriteria string `json:"nama_kriteria"`
	BobotPersen  int    `json:"bobot_persen"`
	NilaiRata    string `json:"nilai_rata"`
}

// StudentComponentResultDTO represents an anonymized released component result.
type StudentComponentResultDTO struct {
	KodeKomponen      string                     `json:"kode_komponen"`
	NamaKomponen      string                     `json:"nama_komponen"`
	BobotKomponen     int                        `json:"bobot_komponen"`
	NilaiKomponen     string                     `json:"nilai_komponen"`
	AlasanPenyesuaian *string                    `json:"alasan_penyesuaian,omitempty"`
	Kriteria          []StudentCriteriaResultDTO `json:"kriteria"`
	CatatanAnonim     []string                   `json:"catatan_anonim"`
}

// StudentGroupResultResponse is returned by GET /api/v1/groups/{kode_kelompok}/results.
type StudentGroupResultResponse struct {
	KodeKelompok       string                      `json:"kode_kelompok"`
	KomponenDirilis    []StudentComponentResultDTO `json:"komponen_dirilis"`
	NilaiAkhirKelompok *string                     `json:"nilai_akhir_kelompok,omitempty"`
}

type RecapStore interface {
	IsStudentInGroup(ctx context.Context, userID int64, kodeKelompok string) (bool, error)
	GetGroupComponents(ctx context.Context, kodeKelompok string) ([]repository.ComponentRecapRow, error)
	GetAllGroupsRecapData(ctx context.Context) ([]repository.GroupRecapRow, error)
}

type RecapService struct {
	store  RecapStore
	secLog *slog.Logger
}

func NewRecapService(store RecapStore, secLog *slog.Logger) *RecapService {
	if secLog == nil {
		secLog = slog.Default()
	}
	return &RecapService{
		store:  store,
		secLog: secLog,
	}
}

// GetGroupResults enforces Section E5 RBAC:
// - mahasiswa: own group only, released components only, uniform 404 otherwise (AC-6, AC-7)
// - koordinator: can inspect any group's released results (404 if group does not exist)
// - dosen / mitra: forbidden (uniform 404 / logged)
func (s *RecapService) GetGroupResults(ctx context.Context, actorID int64, role string, kodeKelompok string) (*StudentGroupResultResponse, error) {
	switch role {
	case "mahasiswa":
		isMember, err := s.store.IsStudentInGroup(ctx, actorID, kodeKelompok)
		if err != nil {
			return nil, err
		}
		if !isMember {
			s.secLog.Warn("security_access_denied",
				"event", "unauthorized_group_result_access",
				"actor_id", actorID,
				"role", role,
				"resource", "/api/v1/groups/"+kodeKelompok+"/results",
				"reason", "not_group_member",
			)
			return nil, domain.NewNotFoundError(errMsgGroupResultNotFound)
		}
	case "koordinator":
		// Allowed per Section E5 matrix
	default:
		s.secLog.Warn("security_access_denied",
			"event", "rbac_violation",
			"actor_id", actorID,
			"role", role,
			"resource", "/api/v1/groups/"+kodeKelompok+"/results",
			"reason", "role_not_permitted",
		)
		return nil, domain.NewNotFoundError(errMsgGroupResultNotFound)
	}

	components, err := s.store.GetGroupComponents(ctx, kodeKelompok)
	if err != nil {
		return nil, err
	}
	if len(components) == 0 {
		return nil, domain.NewNotFoundError(errMsgGroupResultNotFound)
	}

	var releasedDTOs []StudentComponentResultDTO
	totalReleasedWeight := 0
	totalWeightedRat := new(big.Rat)

	for _, comp := range components {
		if comp.Status != "dirilis" {
			continue
		}

		compRat, criteriaDTOs := calculateExactComponentScore(comp)
		totalReleasedWeight += comp.BobotKomponen

		weightFrac := big.NewRat(int64(comp.BobotKomponen), 100)
		weightedComp := new(big.Rat).Mul(compRat, weightFrac)
		totalWeightedRat.Add(totalWeightedRat, weightedComp)

		cleanNotes := make([]string, 0, len(comp.CatatanAnonim))
		for _, n := range comp.CatatanAnonim {
			if trimmed := strings.TrimSpace(n); trimmed != "" {
				cleanNotes = append(cleanNotes, trimmed)
			}
		}

		releasedDTOs = append(releasedDTOs, StudentComponentResultDTO{
			KodeKomponen:      comp.KodeKomponen,
			NamaKomponen:      comp.NamaKomponen,
			BobotKomponen:     comp.BobotKomponen,
			NilaiKomponen:     formatRatHalfUp(compRat, 2),
			AlasanPenyesuaian: comp.AlasanPenyesuaian,
			Kriteria:          criteriaDTOs,
			CatatanAnonim:     cleanNotes,
		})
	}

	// AC-7: Before any component is released, mahasiswa sees nothing (uniform 404).
	if len(releasedDTOs) == 0 {
		if role == "mahasiswa" {
			s.secLog.Warn("security_access_denied",
				"event", "unreleased_group_result_access",
				"actor_id", actorID,
				"role", role,
				"resource", "/api/v1/groups/"+kodeKelompok+"/results",
				"reason", "results_not_released",
			)
		}
		return nil, domain.NewNotFoundError(errMsgGroupResultNotFound)
	}

	resp := &StudentGroupResultResponse{
		KodeKelompok:    kodeKelompok,
		KomponenDirilis: releasedDTOs,
	}

	if totalReleasedWeight == 100 {
		finalStr := formatRatHalfUp(totalWeightedRat, 2)
		resp.NilaiAkhirKelompok = &finalStr
	}

	return resp, nil
}

// ExportRecapCSV generates an Excel-compatible UTF-8 BOM CSV recap for koordinator (M5-10).
func (s *RecapService) ExportRecapCSV(ctx context.Context, actorID int64, role string) ([]byte, error) {
	if role != "koordinator" {
		s.secLog.Warn("security_access_denied",
			"event", "rbac_violation",
			"actor_id", actorID,
			"role", role,
			"resource", "/api/v1/recap/export",
			"reason", "koordinator_only",
		)
		return nil, domain.NewForbiddenError("Akses ditolak: hanya koordinator yang dapat mengekspor rekap")
	}

	groups, err := s.store.GetAllGroupsRecapData(ctx)
	if err != nil {
		return nil, err
	}

	compHeaderMap := make(map[string]string)
	var compCodes []string
	for _, g := range groups {
		for _, c := range g.Components {
			if _, exists := compHeaderMap[c.KodeKomponen]; !exists {
				compHeaderMap[c.KodeKomponen] = fmt.Sprintf("%s (%d%%)", c.NamaKomponen, c.BobotKomponen)
				compCodes = append(compCodes, c.KodeKomponen)
			}
		}
	}
	sort.Strings(compCodes)

	var buf bytes.Buffer
	// UTF-8 BOM ensures Excel opens Indonesian characters cleanly without mojibake
	buf.Write([]byte{0xEF, 0xBB, 0xBF})

	writer := csv.NewWriter(&buf)

	headers := []string{
		"Kode Kelompok",
		"Nama Kelompok",
		"Kode Mitra",
		"Nama Mitra",
		"Judul Proyek",
	}
	for _, code := range compCodes {
		headers = append(headers, compHeaderMap[code])
	}
	headers = append(headers, "Nilai Akhir Kelompok", "Status Rilis")

	if err := writer.Write(headers); err != nil {
		return nil, err
	}

	for _, g := range groups {
		compScoreMap := make(map[string]string)
		totalWeightedRat := new(big.Rat)
		allReleased := len(g.Components) > 0
		totalWeight := 0

		for _, comp := range g.Components {
			if comp.Status != "dirilis" {
				allReleased = false
			}
			compRat, _ := calculateExactComponentScore(comp)
			compScoreMap[comp.KodeKomponen] = formatRatHalfUp(compRat, 2)

			weightFrac := big.NewRat(int64(comp.BobotKomponen), 100)
			weighted := new(big.Rat).Mul(compRat, weightFrac)
			totalWeightedRat.Add(totalWeightedRat, weighted)
			totalWeight += comp.BobotKomponen
		}

		finalScoreStr := "-"
		if totalWeight == 100 {
			finalScoreStr = formatRatHalfUp(totalWeightedRat, 2)
		}

		statusStr := "Belum Rilis"
		if allReleased && totalWeight == 100 {
			statusStr = "Dirilis"
		}

		record := []string{
			sanitizeCSVCell(g.KodeKelompok),
			sanitizeCSVCell(g.NamaKelompok),
			sanitizeCSVCell(g.KodeMitra),
			sanitizeCSVCell(g.NamaMitra),
			sanitizeCSVCell(g.JudulProyek),
		}
		for _, code := range compCodes {
			if val, ok := compScoreMap[code]; ok {
				record = append(record, val)
			} else {
				record = append(record, "-")
			}
		}
		record = append(record, finalScoreStr, statusStr)

		if err := writer.Write(record); err != nil {
			return nil, err
		}
	}

	writer.Flush()
	if err := writer.Error(); err != nil {
		return nil, err
	}

	return buf.Bytes(), nil
}

// calculateExactComponentScore computes exact rational scores per Aturan Bisnis #3.
// If coordinator applied a custom adjustment (nilai_penyesuaian), it overrides the raw aggregate.
func calculateExactComponentScore(comp repository.ComponentRecapRow) (*big.Rat, []StudentCriteriaResultDTO) {
	compTotalRat := new(big.Rat)
	criteriaDTOs := make([]StudentCriteriaResultDTO, 0, len(comp.Kriteria))

	for _, crit := range comp.Kriteria {
		critAvgRat := new(big.Rat)
		if len(crit.Scores) > 0 {
			var sum int64
			for _, sc := range crit.Scores {
				sum += int64(sc)
			}
			critAvgRat.SetFrac64(sum, int64(len(crit.Scores)))
		}

		weightFrac := big.NewRat(int64(crit.BobotPersen), 100)
		weightedCrit := new(big.Rat).Mul(critAvgRat, weightFrac)
		compTotalRat.Add(compTotalRat, weightedCrit)

		criteriaDTOs = append(criteriaDTOs, StudentCriteriaResultDTO{
			NamaKriteria: crit.NamaKriteria,
			BobotPersen:  crit.BobotPersen,
			NilaiRata:    formatRatHalfUp(critAvgRat, 2),
		})
	}

	if comp.NilaiPenyesuaian != nil && strings.TrimSpace(*comp.NilaiPenyesuaian) != "" {
		if adjRat, ok := new(big.Rat).SetString(strings.TrimSpace(*comp.NilaiPenyesuaian)); ok {
			return adjRat, criteriaDTOs
		}
	}

	return compTotalRat, criteriaDTOs
}

func formatRatHalfUp(r *big.Rat, decimals int) string {
	if r == nil {
		return "0.00"
	}

	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	scaled := new(big.Rat).Mul(r, new(big.Rat).SetInt(scale))

	num := new(big.Int).Set(scaled.Num())
	den := scaled.Denom()

	isNeg := num.Sign() < 0
	if isNeg {
		num.Abs(num)
	}

	quot, rem := new(big.Int).QuoRem(num, den, new(big.Int))
	twiceRem := new(big.Int).Mul(rem, big.NewInt(2))
	if twiceRem.Cmp(den) >= 0 {
		quot.Add(quot, big.NewInt(1))
	}

	intPart := new(big.Int).Quo(quot, scale)
	fracPart := new(big.Int).Rem(quot, scale)

	sign := ""
	if isNeg && (intPart.Sign() > 0 || fracPart.Sign() > 0) {
		sign = "-"
	}

	formatStr := fmt.Sprintf("%%s%%s.%%0%dd", decimals)
	return fmt.Sprintf(formatStr, sign, intPart.String(), fracPart.Int64())
}

func sanitizeCSVCell(val string) string {
	if val == "" {
		return val
	}
	switch val[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + val
	default:
		return val
	}
}