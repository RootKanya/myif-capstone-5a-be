package domain

type RubricCriterion struct {
	ID             int64   `json:"id"`
	RubricID       int64   `json:"rubric_id"`
	Nama           string  `json:"nama"`
	BobotPersen    int     `json:"bobot_persen"`
	DeskripsiSkala *string `json:"deskripsi_skala"`
}

type Rubric struct {
	ID       int64             `json:"id"`
	Kode     string            `json:"kode"`
	Nama     string            `json:"nama"`
	Versi    int               `json:"versi"`
	IsLocked bool              `json:"is_locked"`
	Criteria []RubricCriterion `json:"criteria"`
}

type RubricCriterionInput struct {
	Nama           string  `json:"nama"`
	BobotPersen    int     `json:"bobot_persen"`
	DeskripsiSkala *string `json:"deskripsi_skala,omitempty"`
}

type CreateRubricRequest struct {
	Kode     string                 `json:"kode"`
	Nama     string                 `json:"nama"`
	Versi    int                    `json:"versi"`
	Criteria []RubricCriterionInput `json:"criteria"`
}
