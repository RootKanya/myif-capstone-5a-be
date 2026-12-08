package domain

type Component struct {
	ID            int64  `json:"id"`
	Kode          string `json:"kode"`
	Nama          string `json:"nama"`
	RubricID      int64  `json:"rubric_id"`
	BobotKomponen int    `json:"bobot_komponen"`
}

type CreateComponentRequest struct {
	Kode          string `json:"kode"`
	Nama          string `json:"nama"`
	RubricID      int64  `json:"rubric_id"`
	BobotKomponen int    `json:"bobot_komponen"`
}
