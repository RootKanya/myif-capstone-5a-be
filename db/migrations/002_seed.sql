INSERT INTO rubrics (kode, nama, versi)
VALUES ('CAPSTONE-5A', 'Rubrik Penilaian Capstone', 1)
ON CONFLICT (kode, versi) DO NOTHING;

INSERT INTO rubric_criteria (rubric_id, nama, bobot_persen, deskripsi_skala)
SELECT r.id, seed.nama, seed.bobot_persen, seed.deskripsi_skala
FROM rubrics r
CROSS JOIN (VALUES
    ('Kualitas solusi', 40, 'Kesesuaian solusi dengan kebutuhan'),
    ('Implementasi', 35, 'Kualitas implementasi sistem'),
    ('Presentasi', 25, 'Kejelasan penyampaian hasil')
) AS seed(nama, bobot_persen, deskripsi_skala)
WHERE r.kode = 'CAPSTONE-5A' AND r.versi = 1
  AND NOT EXISTS (
      SELECT 1 FROM rubric_criteria rc
      WHERE rc.rubric_id = r.id AND rc.nama = seed.nama
  );

INSERT INTO components (kode, nama, rubric_id, bobot_komponen)
SELECT seed.kode, seed.nama, r.id, seed.bobot_komponen
FROM rubrics r
CROSS JOIN (VALUES
    ('sidang-proposal', 'Sidang Proposal', 40),
    ('sidang-akhir', 'Sidang Akhir', 60)
) AS seed(kode, nama, bobot_komponen)
WHERE r.kode = 'CAPSTONE-5A' AND r.versi = 1
ON CONFLICT (kode) DO NOTHING;
