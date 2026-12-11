package main

import (
	"database/sql"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/RootKanya/myif-capstone-5a-be/internal/config"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	"github.com/RootKanya/myif-capstone-5a-be/internal/repository"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
	_ "github.com/jackc/pgx/v5/stdlib"
)

func main() {
	cfg := config.Load()
	db, err := sql.Open("pgx", cfg.DatabaseURL)
	if err != nil {
		log.Fatal("open database: ", err)
	}
	defer db.Close()

	secLogger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{
		Level: slog.LevelInfo,
	}))

	mux := http.NewServeMux()
	(&handler.HealthHandler{DB: db}).Register(mux)
	(&handler.DocsHandler{}).Register(mux)

	rubricRepo := repository.NewPostgresRubricRepository(db)
	componentRepo := repository.NewPostgresComponentRepository(db)
	rubricSvc := service.NewRubricService(rubricRepo, componentRepo)
	handler.NewRubricHandler(rubricSvc).Register(mux)
	handler.NewComponentHandler(rubricSvc).Register(mux)

	recapRepo := repository.NewRecapRepository(db)
	recapSvc := service.NewRecapService(recapRepo, secLogger)
	handler.NewRecapHandler(recapSvc).Register(mux)

	assessmentRepo := repository.NewAssessmentRepository(db)
	assessmentSvc := service.NewAssessmentService(assessmentRepo, secLogger)
	handler.NewAssessmentHandler(assessmentSvc).Register(mux)

	lifecycleRepo := repository.NewComponentLifecycleRepository(db)
	lifecycleSvc := service.NewComponentLifecycleService(lifecycleRepo)
	handler.NewLifecycleHandler(lifecycleSvc).Register(mux)

	catalogRepo := repository.NewCatalogRepository(db)
	handler.NewCatalogHandler(catalogRepo).Register(mux)

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           handler.CORS(cfg.AllowedOrigins)(mux),
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("API listening on :%s", cfg.Port)
	log.Fatal(server.ListenAndServe())
}
