package main

import (
	"database/sql"
	"log"
	"net/http"
	"time"

	"github.com/RootKanya/myif-capstone-5a-be/internal/config"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	cfg := config.Load()
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatal("open database: ", err)
	}
	defer db.Close()

	mux := http.NewServeMux()
	(&handler.HealthHandler{DB: db}).Register(mux)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.CORS(cfg.AllowedOrigins)(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("API listening on :%s", cfg.Port)
	log.Fatal(server.ListenAndServe())
}
