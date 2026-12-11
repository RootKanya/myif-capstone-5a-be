package repository

import (
	"context"
	"database/sql"
	"encoding/csv"
	"fmt"
	"io"
	"strings"

	"golang.org/x/crypto/bcrypt"
)

type UserImportRepository struct {
	db *sql.DB
}

func NewUserImportRepository(db *sql.DB) *UserImportRepository {
	return &UserImportRepository{db: db}
}

func (r *UserImportRepository) ImportUsersCSV(ctx context.Context, input io.Reader, role, initialPassword string) (int, error) {
	identifierColumn, emailColumn, err := csvColumns(role)
	if err != nil {
		return 0, err
	}
	if initialPassword == "" {
		return 0, fmt.Errorf("password awal belum diatur")
	}

	reader := csv.NewReader(input)
	reader.TrimLeadingSpace = true
	header, err := reader.Read()
	if err != nil {
		return 0, fmt.Errorf("baca header CSV: %w", err)
	}
	columns := make(map[string]int)
	for i, name := range header {
		columns[strings.TrimSpace(name)] = i
	}
	for _, required := range []string{identifierColumn, "nama", emailColumn} {
		if _, ok := columns[required]; !ok {
			return 0, fmt.Errorf("kolom %q tidak ditemukan", required)
		}
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer func() { _ = tx.Rollback() }()

	query := `
		INSERT INTO users (identifier, nama, email, role, password_hash)
		VALUES ($1, $2, NULLIF($3, ''), $4, $5)
		ON CONFLICT (identifier) DO NOTHING`
	inserted := 0
	rowNumber := 1
	for {
		row, readErr := reader.Read()
		if readErr == io.EOF {
			break
		}
		rowNumber++
		if readErr != nil {
			return 0, fmt.Errorf("baris CSV %d: %w", rowNumber, readErr)
		}
		if len(row) == 0 || strings.TrimSpace(strings.Join(row, "")) == "" {
			continue
		}
		identifier := strings.TrimSpace(row[columns[identifierColumn]])
		name := strings.TrimSpace(row[columns["nama"]])
		email := strings.TrimSpace(row[columns[emailColumn]])
		if identifier == "" || name == "" {
			return 0, fmt.Errorf("identifier dan nama wajib diisi pada baris %d", rowNumber)
		}

		hash, hashErr := bcrypt.GenerateFromPassword([]byte(initialPassword), bcrypt.DefaultCost)
		if hashErr != nil {
			return 0, fmt.Errorf("hash password baris %d: %w", rowNumber, hashErr)
		}
		result, insertErr := tx.ExecContext(ctx, query, identifier, name, email, role, string(hash))
		if insertErr != nil {
			return 0, fmt.Errorf("simpan pengguna baris %d: %w", rowNumber, insertErr)
		}
		count, _ := result.RowsAffected()
		inserted += int(count)
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}
	return inserted, nil
}

func csvColumns(role string) (string, string, error) {
	switch role {
	case "mahasiswa":
		return "nrp", "email", nil
	case "dosen":
		return "kode_dosen", "email", nil
	case "mitra":
		return "kode_mitra", "kontak_email", nil
	case "koordinator":
		return "identifier", "email", nil
	default:
		return "", "", fmt.Errorf("role %q tidak dikenal", role)
	}
}
