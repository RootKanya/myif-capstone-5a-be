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

## Issue #11 — [M5-09 / M5-10] Anonymized Student Results & Excel-Compatible CSV Recap Export

- **Tanggal:** 2026-12-08
- **Anggota:** Berlian Yafi Kania (5053241046 — Backend 2)
- **Alat AI:** Gemini
- **Tujuan Penggunaan:**
  1. Menyusun implementasi `RecapRepository`, `RecapService`, dan `RecapHandler` untuk endpoint `GET /api/v1/groups/{kode_kelompok}/results` dan `GET /api/v1/recap/export` sesuai kontrak error `domain.AppError`.
  2. Merancang perhitungan agregat berbasis pecahan eksak `math/big.Rat` dengan pembulatan *half-up* 2 desimal di akhir, sanitasi sel CSV terhadap *formula injection*, serta *UTF-8 BOM* agar kompatibel dengan Microsoft Excel.
  3. Menyusun kasus uji otomatis untuk kontrol akses T2 Keamanan (penolakan seragam `404` anti-enumerasi untuk kelompok lain maupun status belum dirilis, penghapusan identitas penilai pada DTO mahasiswa, dan pencatatan audit log).
- **Verifikasi Mandiri:**
  - Memeriksa struktur DTO respons mahasiswa agar tidak memuat kolom `penilai_id` atau identitas dosen/mitra sesuai AC-6 dan AC-7.
  - Menjalankan `go test -v ./...` untuk memverifikasi akurasi pembulatan eksak, header *UTF-8 BOM* CSV, dan seluruh skenario penolakan akses RBAC.
### Issue #8 — `[M5-04-B / M5-05 / M5-06]` Atomic Score Submission, `big.Rat` Exact Math & Calibration Detection
- **Konteks & Tujuan:** Mengimplementasikan `POST /api/v1/assessments/{id}/submit` dengan transaksi atomik `BEGIN ... SELECT ... FOR UPDATE ... COMMIT`, penguncian rubrik saat pengiriman pertama, kalkulasi nilai pecahan eksak `math/big.Rat` (half-up 2 desimal, AC-3), dan deteksi `perlu_kalibrasi` ketika selisih `max(skor) - min(skor) > 20` pada kriteria mana pun (AC-4).
- **Peran AI:** Membantu menyusun mesin agregasi eksak berbasis `*big.Rat` (`grading_calculator.go`), kueri penguncian baris `FOR UPDATE OF ast, cr` untuk mencegah race condition antara `/submit` dan `/finalize`, serta unit test boundary selisih `20` vs `21`.
- **Verifikasi Manusia:** Seluruh unit test pada `internal/service` dan `internal/handler` lulus (`go test -v ./...`).

## Issue #4 — [M5-01] Create Versioned Rubric & Criteria with Total Weight = 100 Validation (POST /api/v1/rubrics)

- **Tanggal:** 2026-12-08
- **Anggota:** Jovan Oberto Mishael Sinaga (5053241031 — Backend 3)
- **Alat AI:** Gemini
- **Tujuan Penggunaan:**
  1. Menyusun model domain (`Rubric`, `RubricCriterion`), transaksi penyimpanan rubrik & kriteria pada `internal/repository/rubric_repository.go`, serta logika penguncian versi rubrik (`is_locked = true`) saat penilaian dikirim.
  2. Mengimplementasikan endpoint `POST /api/v1/rubrics` beserta kasus uji otomatis *table-driven* untuk validasi total bobot tepat 100 (`422 VALIDASI_GAGAL` pada bobot 99/101, AC-1), pengecekan duplikat `(kode, versi)` (`409 KODE_RUBRIK_DUPLIKAT`), penguncian `is_locked`, dan RBAC peran `koordinator`, serta menyelaraskan pemanggilan `NewRubricService` di `cmd/server/main.go` dan `internal/security/rbac_matrix_test.go`.
- **Verifikasi Mandiri:**
  - Memastikan kolom tabel `rubrics` dan `rubric_criteria` konsisten dengan DDL Bab E2 dan `openapi.yaml`.
  - Menjalankan `go test -v ./...` dan memastikan seluruh suite tes lintas package lulus (`PASS`).

## Issue #6 & #7 — [M5-03] Assign Assessors (Max 4 Quota) & [M5-04-A] Assessor Task List & Draft Scoring

- **Tanggal:** 2026-12-10
- **Anggota:** Jovan Oberto Mishael Sinaga (5053241031 — Backend 3)
- **Alat AI:** Gemini
- **Tujuan Penggunaan:**
  1. Mengimplementasikan endpoint `POST /api/v1/assignments` (`M5-03`) beserta transaksi atomik pada `internal/repository/assignment_repository.go` untuk menegakkan batas maksimal 4 penilai unik (`409 KUOTA_PENILAI_PENUH`) serta otomatis membuat baris `assessments` (`status = 'draf'`, `label_penilai = 'user 1'..'user 4'`) dan `component_results` (`status = 'berjalan'`).
  2. Menambahkan endpoint `GET /api/v1/assignments/me` dan `PUT /api/v1/assessments/{id}` (`M5-04-A`) pada `internal/handler/assessment_handler.go`, `internal/service/assessment_service.go`, dan `internal/repository/assessment_repository.go` untuk isolasi daftar tugas milik `claims.UserID`, validasi skor integer `0..100` (`422 VALIDASI_GAGAL` untuk desimal, `-1`, `101` sesuai AC-2), penolakan pengubahan nilai pasca-kirim (`409 SUDAH_DIKIRIM`) maupun pasca-finalisasi (`409 NILAI_TERKUNCI`), serta penolakan anti-enumerasi `404` (T2 Keamanan).
  3. Menyusun unit test (`internal/service/assignment_service_test.go`) dan HTTP integration test (`internal/handler/assignment_and_draft_test.go`) dengan *fake/stub repository* sesuai kontrak Proposal Tim 5-A dan Modul 5.
- **Verifikasi Mandiri:**
  - Memeriksa kesesuaian nama kolom SQL, status HTTP, dan kode galat dengan DDL Bab E2, Matriks RBAC Bab E5, serta Kamus Data Bersama.
  - Menjalankan `go test -count=1 -v ./...` dan memastikan seluruh skenario uji lintas package lulus (`PASS`).
