package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"

	"github.com/RootKanya/myif-capstone-5a-be/internal/config"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	if len(os.Args) != 3 {
		log.Fatal("cara pakai: go run ./cmd/import-users <mahasiswa|dosen|mitra|koordinator> <file.csv>")
	}
	if err := loadEnvFile(".env"); err != nil {
		log.Fatal(err)
	}

	password := os.Getenv("INITIAL_USER_PASSWORD")
	if password == "" {
		log.Fatal("INITIAL_USER_PASSWORD belum diatur di .env")
	}

	cfg := config.Load()
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatal(err)
	}
	defer db.Close()

	file, err := os.Open(os.Args[2])
	if err != nil {
		log.Fatal(err)
	}
	defer file.Close()

	importer := repository.NewUserImportRepository(db)
	count, err := importer.ImportUsersCSV(context.Background(), file, os.Args[1], password)
	if err != nil {
		log.Fatal(err)
	}
	fmt.Printf("akun baru diimpor: %d\n", count)
}

func loadEnvFile(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return fmt.Errorf("baca %s: %w", path, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.Trim(strings.TrimSpace(value), "\"")
		if _, exists := os.LookupEnv(key); !exists {
			if err := os.Setenv(key, value); err != nil {
				return err
			}
		}
	}
	return nil
}
