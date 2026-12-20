package handler

import (
	"fmt"
	"net/http"

	"github.com/pontiki-ab/gokit/v3/httpserver"
	"go.uber.org/zap"

	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/audit"
	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/store"
)

type Server struct {
	store  *store.Store
	audit  *audit.Store
	logger *zap.Logger
}

func NewServer(s *store.Store, auditStore *audit.Store, logger *zap.Logger) *Server {
	return &Server{store: s, audit: auditStore, logger: logger}
}

// ListUsers serves GET /users: every stored user, oldest first.
func (s *Server) ListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		httpserver.WriteError(w, r, s.logger, fmt.Errorf("list users: %w", err), "")
		return
	}

	httpserver.WriteJSON(w, r, s.logger, http.StatusOK, users)
}

// ListAudit serves GET /audit: the audit events of recently active users, keyed by user UUID.
func (s *Server) ListAudit(w http.ResponseWriter, r *http.Request) {
	events, err := s.audit.ListAll(r.Context())
	if err != nil {
		httpserver.WriteError(w, r, s.logger, fmt.Errorf("list audit: %w", err), "")
		return
	}

	httpserver.WriteJSON(w, r, s.logger, http.StatusOK, events)
}
