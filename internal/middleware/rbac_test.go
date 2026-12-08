package middleware_test

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/RootKanya/myif-capstone-5a-be/internal/handler"
	"github.com/RootKanya/myif-capstone-5a-be/internal/middleware"
	"github.com/RootKanya/myif-capstone-5a-be/internal/service"
)

type spyAuditStore struct {
	events []service.SecurityAuditEvent
	metas  []string
}

func (s *spyAuditStore) InsertSecurityAuditLog(_ context.Context, event service.SecurityAuditEvent, metadataJSON []byte) error {
	s.events = append(s.events, event)
	s.metas = append(s.metas, string(metadataJSON))
	return nil
}

func TestRequireRoles_BlocksForbiddenWithoutExecutingBusinessLogic(t *testing.T) {
	store := &spyAuditStore{}
	auditSvc := service.NewSecurityAuditService(store, nil)

	businessLogicCalled := false
	protected := middleware.RequireRoles(auditSvc, "koordinator")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		businessLogicCalled = true
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodPost, "/api/v1/components", nil)
	ctx := context.WithValue(req.Context(), handler.CtxUserIDKey, int64(42))
	ctx = context.WithValue(ctx, handler.CtxUserRoleKey, "dosen")
	req = req.WithContext(ctx)

	rec := httptest.NewRecorder()
	protected.ServeHTTP(rec, req)

	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 Forbidden, got %d", rec.Code)
	}
	if businessLogicCalled {
		t.Fatal("business logic must not execute when RBAC middleware rejects request")
	}
	if len(store.events) != 1 || store.events[0].StatusCode != http.StatusForbidden {
		t.Fatalf("expected 1 persisted audit log for 403, got %+v", store.events)
	}
}

func TestUniformNotFound_IdenticalPayloadAndAuditSanitization(t *testing.T) {
	store := &spyAuditStore{}
	auditSvc := service.NewSecurityAuditService(store, nil)

	auditSvc.RecordAccessDenied(context.Background(), service.SecurityAuditEvent{
		ActorID:    10,
		ActorRole:  "mahasiswa",
		Method:     "GET",
		Resource:   "/api/v1/groups/KEL-99/results",
		StatusCode: http.StatusNotFound,
		Reason:     "idor_group_mismatch",
		Metadata: map[string]any{
			"password":      "supersecret",
			"access_token":  "jwt-secret",
			"kode_kelompok": "KEL-99",
		},
	})

	if len(store.metas) != 1 || strings.Contains(store.metas[0], "supersecret") || strings.Contains(store.metas[0], "jwt-secret") {
		t.Fatalf("sensitive credentials leaked into audit metadata: %v", store.metas)
	}

	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/api/v1/groups/KEL-99/results", nil)
	middleware.WriteUniformNotFound(rec1, req1, auditSvc, "not_found")

	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/groups/KEL-02/results", nil)
	middleware.WriteUniformNotFound(rec2, req2, auditSvc, "idor_unauthorized")

	if !bytes.Equal(rec1.Body.Bytes(), rec2.Body.Bytes()) {
		t.Fatalf("404 anti-enumeration responses differ:\n1: %s\n2: %s", rec1.Body.String(), rec2.Body.String())
	}
}
