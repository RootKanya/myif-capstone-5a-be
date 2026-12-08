package domain

import "encoding/json"

// ComponentResult adalah hasil satu komponen untuk satu kelompok-mitra.
// json.Number menjaga nilai numeric tetap dikirim sebagai angka di JSON.
type ComponentResult struct {
	ID                int64        `json:"id"`
	KelompokMitraID   int64        `json:"kelompok_mitra_id"`
	ComponentID       int64        `json:"component_id"`
	NilaiGabungan     *json.Number `json:"nilai_gabungan"`
	NilaiPenyesuaian  *json.Number `json:"nilai_penyesuaian"`
	AlasanPenyesuaian *string      `json:"alasan_penyesuaian"`
	Status            string       `json:"status"`
	PerluKalibrasi    bool         `json:"perlu_kalibrasi"`
}
