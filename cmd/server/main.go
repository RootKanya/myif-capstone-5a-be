package main

import (
	"context"
	"database/sql"
	"log"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/RootKanya/myif-capstone-5a-be/internal/config"
	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	"github.com/RootKanya/myif-capstone-5a-be/internal/middleware"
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

	jwtSecret := middleware.JWTSecret()
	mux := http.NewServeMux()
	(&handler.HealthHandler{DB: db}).Register(mux)
	(&handler.DocsHandler{}).Register(mux)

	handler.NewAuthHandler(db, func(userID int64, role, nama, sessionID string, exp time.Time) (string, error) {
		return middleware.SignHS256(middleware.JWTClaims{
			Sub:  userID,
			Role: role,
			Name: nama,
			Jti:  sessionID,
			Exp:  exp.Unix(),
			Iat:  time.Now().Unix(),
		}, jwtSecret)
	}).Register(mux)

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

	assignmentRepo := repository.NewAssignmentRepository(db)
	handler.NewAssignmentHandler(assignmentRepo).Register(mux)

	checkRevokedToken := func(ctx context.Context, tokenHash string) (bool, error) {
		var revoked bool
		err := db.QueryRowContext(ctx, `
			SELECT EXISTS (
				SELECT 1 FROM security_audit_logs
				WHERE event_type = 'auth_logout'
				  AND metadata->>'token_hash' = $1
				  AND created_at > NOW() - INTERVAL '12 hours'
			)`, tokenHash).Scan(&revoked)
		return revoked, err
	}

	wrapped := handler.CORS(cfg.AllowedOrigins)(middleware.Authenticate(jwtSecret, checkRevokedToken)(mux))

	server := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           wrapped,
		ReadHeaderTimeout: 5 * time.Second,
	}

	log.Printf("API listening on :%s", cfg.Port)
	log.Fatal(server.ListenAndServe())
}
