package service

import (
	"context"
	"database/sql"
	"encoding/json"
	"log/slog"
	"strings"
	"time"
)

// SecurityAuditEvent represents a denied access attempt (401/403/404) recorded for T2 auditing.
type SecurityAuditEvent struct {
	EventType  string
	ActorID    int64
	ActorRole  string
	Method     string
	Resource   string
	StatusCode int
	Reason     string
	ClientIP   string
	Metadata   map[string]any
	OccurredAt time.Time
}

// AuditLogStore persists sanitized security audit events to storage (e.g., PostgreSQL security_audit_logs).
type AuditLogStore interface {
	InsertSecurityAuditLog(ctx context.Context, event SecurityAuditEvent, metadataJSON []byte) error
}

// PostgresAuditLogStore implements AuditLogStore using database/sql.
type PostgresAuditLogStore struct {
	db *sql.DB
}

func NewPostgresAuditLogStore(db *sql.DB) *PostgresAuditLogStore {
	return &PostgresAuditLogStore{db: db}
}

func (s *PostgresAuditLogStore) InsertSecurityAuditLog(ctx context.Context, event SecurityAuditEvent, metadataJSON []byte) error {
	if s.db == nil {
		return nil
	}
	const q = `
		INSERT INTO security_audit_logs (
			event_type, actor_id, actor_role, http_method, resource_path, status_code, reason, client_ip, metadata, created_at
		) VALUES ($1, NULLIF($2, 0), NULLIF($3, ''), $4, $5, $6, $7, NULLIF($8, ''), $9::jsonb, $10)
	`
	_, err := s.db.ExecContext(
		ctx, q,
		event.EventType,
		event.ActorID,
		event.ActorRole,
		event.Method,
		event.Resource,
		event.StatusCode,
		event.Reason,
		event.ClientIP,
		string(metadataJSON),
		event.OccurredAt.UTC(),
	)
	return err
}

// SecurityAuditService records denied access attempts (403/404) to structured logs and PostgreSQL
// while guaranteeing passwords, tokens, and secrets are never persisted.
type SecurityAuditService struct {
	store  AuditLogStore
	logger *slog.Logger
}

func NewSecurityAuditService(store AuditLogStore, logger *slog.Logger) *SecurityAuditService {
	if logger == nil {
		logger = slog.Default()
	}
	return &SecurityAuditService{
		store:  store,
		logger: logger,
	}
}

func (s *SecurityAuditService) RecordAccessDenied(ctx context.Context, event SecurityAuditEvent) {
	if event.OccurredAt.IsZero() {
		event.OccurredAt = time.Now().UTC()
	}
	if event.EventType == "" {
		event.EventType = "security_access_denied"
	}

	sanitized := sanitizeMetadata(event.Metadata)
	metaBytes, err := json.Marshal(sanitized)
	if err != nil {
		metaBytes = []byte("{}")
	}

	s.logger.Warn("security_access_denied",
		"event", event.EventType,
		"actor_id", event.ActorID,
		"role", event.ActorRole,
		"method", event.Method,
		"resource", event.Resource,
		"status", event.StatusCode,
		"reason", event.Reason,
		"client_ip", event.ClientIP,
	)

	if s.store != nil {
		if dbErr := s.store.InsertSecurityAuditLog(ctx, event, metaBytes); dbErr != nil {
			s.logger.Error("security_audit_db_write_failed", "error", dbErr.Error())
		}
	}
}

func sanitizeMetadata(meta map[string]any) map[string]any {
	if len(meta) == 0 {
		return map[string]any{}
	}
	clean := make(map[string]any, len(meta))
	for k, v := range meta {
		lower := strings.ToLower(k)
		if strings.Contains(lower, "password") ||
			strings.Contains(lower, "token") ||
			strings.Contains(lower, "secret") ||
			strings.Contains(lower, "authorization") ||
			strings.Contains(lower, "cookie") {
			continue
		}
		clean[k] = v
	}
	return clean
}
