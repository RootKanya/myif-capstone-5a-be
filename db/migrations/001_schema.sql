CREATE TABLE IF NOT EXISTS users (
    id BIGSERIAL PRIMARY KEY,
    identifier TEXT NOT NULL UNIQUE,
    nama TEXT NOT NULL,
    email TEXT UNIQUE,
    role TEXT NOT NULL CHECK (role IN ('mahasiswa', 'dosen', 'mitra', 'koordinator')),
    password_hash TEXT NOT NULL,
    angkatan INT,
    ipk NUMERIC(3,2) CHECK (ipk IS NULL OR ipk BETWEEN 0 AND 4)
);

CREATE TABLE IF NOT EXISTS kelompok_mitra (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT REFERENCES users(id),
    kode_kelompok TEXT NOT NULL,
    nama_kelompok TEXT NOT NULL,
    kode_mitra TEXT NOT NULL,
    nama_mitra TEXT NOT NULL,
    judul_proyek TEXT,
    final_score NUMERIC(5,2) CHECK (final_score IS NULL OR final_score BETWEEN 0 AND 100),
    UNIQUE (kode_kelompok, kode_mitra)
);

CREATE TABLE IF NOT EXISTS rubrics (
    id BIGSERIAL PRIMARY KEY,
    kode TEXT NOT NULL,
    nama TEXT NOT NULL,
    versi INT NOT NULL CHECK (versi > 0),
    is_locked BOOLEAN NOT NULL DEFAULT FALSE,
    UNIQUE (kode, versi)
);

CREATE TABLE IF NOT EXISTS rubric_criteria (
    id BIGSERIAL PRIMARY KEY,
    rubric_id BIGINT NOT NULL REFERENCES rubrics(id) ON DELETE CASCADE,
    nama TEXT NOT NULL,
    bobot_persen INT NOT NULL CHECK (bobot_persen BETWEEN 1 AND 100),
    deskripsi_skala TEXT
);

CREATE TABLE IF NOT EXISTS components (
    id BIGSERIAL PRIMARY KEY,
    kode TEXT NOT NULL UNIQUE,
    nama TEXT NOT NULL,
    rubric_id BIGINT NOT NULL REFERENCES rubrics(id),
    bobot_komponen INT NOT NULL CHECK (bobot_komponen BETWEEN 1 AND 100)
);

CREATE TABLE IF NOT EXISTS assignments (
    id BIGSERIAL PRIMARY KEY,
    penilai_id BIGINT NOT NULL REFERENCES users(id),
    kelompok_mitra_id BIGINT NOT NULL REFERENCES kelompok_mitra(id),
    component_id BIGINT NOT NULL REFERENCES components(id),
    final_score_assessment NUMERIC(5,2) CHECK (final_score_assessment IS NULL OR final_score_assessment BETWEEN 0 AND 100),
    UNIQUE (penilai_id, kelompok_mitra_id, component_id)
);

CREATE TABLE IF NOT EXISTS assessments (
    id BIGSERIAL PRIMARY KEY,
    assignment_id BIGINT NOT NULL UNIQUE REFERENCES assignments(id) ON DELETE CASCADE,
    label_penilai TEXT CHECK (label_penilai IS NULL OR label_penilai IN ('user_1', 'user_2', 'user_3', 'user_4')),
    catatan TEXT,
    status TEXT NOT NULL DEFAULT 'draf' CHECK (status IN ('draf', 'dikirim')),
    submitted_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS assessment_scores (
    id BIGSERIAL PRIMARY KEY,
    assessment_id BIGINT NOT NULL REFERENCES assessments(id) ON DELETE CASCADE,
    criterion_id BIGINT NOT NULL REFERENCES rubric_criteria(id),
    skor INT NOT NULL CHECK (skor BETWEEN 0 AND 100),
    UNIQUE (assessment_id, criterion_id)
);

CREATE TABLE IF NOT EXISTS component_results (
    id BIGSERIAL PRIMARY KEY,
    kelompok_mitra_id BIGINT NOT NULL REFERENCES kelompok_mitra(id) ON DELETE CASCADE,
    component_id BIGINT NOT NULL REFERENCES components(id),
    nilai_gabungan NUMERIC(5,2) CHECK (nilai_gabungan IS NULL OR nilai_gabungan BETWEEN 0 AND 100),
    nilai_penyesuaian NUMERIC(5,2) CHECK (nilai_penyesuaian IS NULL OR nilai_penyesuaian BETWEEN 0 AND 100),
    alasan_penyesuaian TEXT,
    status TEXT NOT NULL DEFAULT 'berjalan' CHECK (status IN ('berjalan', 'final', 'dirilis')),
    perlu_kalibrasi BOOLEAN NOT NULL DEFAULT FALSE,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    UNIQUE (kelompok_mitra_id, component_id)
);

CREATE TABLE IF NOT EXISTS security_audit_logs (
    id BIGSERIAL PRIMARY KEY,
    actor_id BIGINT REFERENCES users(id) ON DELETE SET NULL,
    role TEXT,
    actor_role TEXT,
    event_type TEXT NOT NULL,
    http_method TEXT,
    resource TEXT,
    resource_path TEXT,
    status_code INT,
    reason TEXT NOT NULL,
    client_ip TEXT,
    metadata JSONB NOT NULL DEFAULT '{}'::jsonb,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_security_audit_logs_created_at
    ON security_audit_logs(created_at);
