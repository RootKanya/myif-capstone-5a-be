package service

import (
	"fmt"
	"math/big"
)

type CriterionCalibrationInput struct {
	CriterionID  int64
	NamaKriteria string
	BobotPersen  int
	Scores       []int // All submitted scores (status = 'dikirim') for this criterion
}

type CalculatedCriterionScore struct {
	CriterionID     int64  `json:"criterion_id"`
	NamaKriteria    string `json:"nama_kriteria"`
	BobotPersen     int    `json:"bobot_persen"`
	NilaiRata       string `json:"nilai_rata"`
	SelisihMaxMin   int    `json:"selisih_max_min"`
	PerluKalibrasi  bool   `json:"perlu_kalibrasi"`
}

type ComponentAggregationResult struct {
	NilaiGabungan      string                     `json:"nilai_gabungan"`
	PerluKalibrasi     bool                       `json:"perlu_kalibrasi"`
	KriteriaTerpicu    []string                   `json:"kriteria_terpicu,omitempty"`
	DetailPerKriteria  []CalculatedCriterionScore `json:"detail_per_kriteria"`
}

// CalculateComponentAggregation computes exact rational scores (AC-3) and detects
// score divergence > 20 on any criterion (AC-4).
func CalculateComponentAggregation(criteria []CriterionCalibrationInput) ComponentAggregationResult {
	totalRat := new(big.Rat)
	needsCalibration := false
	var triggered []string
	details := make([]CalculatedCriterionScore, 0, len(criteria))

	for _, crit := range criteria {
		critAvgRat := new(big.Rat)
		spread := 0
		critTriggered := false

		if len(crit.Scores) > 0 {
			var sum int64
			minScore := crit.Scores[0]
			maxScore := crit.Scores[0]

			for _, sc := range crit.Scores {
				sum += int64(sc)
				if sc < minScore {
					minScore = sc
				}
				if sc > maxScore {
					maxScore = sc
				}
			}

			critAvgRat.SetFrac64(sum, int64(len(crit.Scores)))
			spread = maxScore - minScore
			if spread > 20 {
				critTriggered = true
				needsCalibration = true
				triggered = append(triggered, crit.NamaKriteria)
			}
		}

		weightFrac := big.NewRat(int64(crit.BobotPersen), 100)
		weighted := new(big.Rat).Mul(critAvgRat, weightFrac)
		totalRat.Add(totalRat, weighted)

		details = append(details, CalculatedCriterionScore{
			CriterionID:    crit.CriterionID,
			NamaKriteria:   crit.NamaKriteria,
			BobotPersen:    crit.BobotPersen,
			NilaiRata:      FormatRatHalfUp(critAvgRat, 2),
			SelisihMaxMin:  spread,
			PerluKalibrasi: critTriggered,
		})
	}

	return ComponentAggregationResult{
		NilaiGabungan:     FormatRatHalfUp(totalRat, 2),
		PerluKalibrasi:    needsCalibration,
		KriteriaTerpicu:   triggered,
		DetailPerKriteria: details,
	}
}

// FormatRatHalfUp rounds an exact *big.Rat to `decimals` places using ROUND_HALF_UP.
func FormatRatHalfUp(r *big.Rat, decimals int) string {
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