# Log Penggunaan AI — MyIF Capstone Modul 5 (Tim 5-A)

## Issue #5 — [M5-02] Create Assessment Component & Weight Validation (`POST /api/v1/components`)

- **Tanggal:** 2026-12-07
- **Anggota:** Jovan Oberto Mishael Sinaga (5053241031 — Backend 3)
- **Alat AI:** Gemini
- **Tujuan Penggunaan:**
  1. Menyelaraskan kerangka paket `domain`, `repository`, `service`, dan `handler` agar kompatibel dengan `go.mod` (`go 1.23.0`, `database/sql`) dan pola `Register(mux *http.ServeMux)` pada kerangka server utama.
  2. Menyusun implementasi endpoint `POST /api/v1/components` serta pengujian otomatis *table-driven* untuk validasi bobot komponen (`422 VALIDASI_GAGAL`), batas akumulasi bobot (`409 BOBOT_KOMPONEN_MELEBIHI_100`), dan kontrol akses peran `koordinator`.
- **Verifikasi Mandiri:**
  - Memeriksa kesesuaian nama kolom tabel `components` (`kode`, `nama`, `rubric_id`, `bobot_komponen`) dengan DDL Bab E2 dan spesifikasi `openapi.yaml`.
  - Menjalankan `go test -v ./...` dan memastikan seluruh skenario unit test maupun HTTP test lulus.
