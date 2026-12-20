package handler_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/pontiki-ab/gokit/v3/pgstoretest"
	"github.com/redis/go-redis/v9"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"

	"github.com/pontiki-ab/pi5-k8s-sample-app/api"
	"github.com/pontiki-ab/pi5-k8s-sample-app/data"
	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/audit"
	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/handler"
	"github.com/pontiki-ab/pi5-k8s-sample-app/internal/store"
)

// Follows the Docker Hub postgres image, so it may run one major ahead of the
// chart's postgresVersion, which waits for CloudNativePG.
const pgMajor = 19

func newStore(t *testing.T) *store.Store {
	t.Helper()

	return store.New(pgstoretest.NewDB(t, pgMajor, data.FS))
}

func TestListUsers(t *testing.T) {
	t.Parallel()

	st := newStore(t)

	// Seed two users with distinct creation times so ordering (oldest first) is observable.
	older := uuid.NewString()
	newer := uuid.NewString()
	require.NoError(t, st.CreateUser(t.Context(), older, time.Now().Add(-time.Hour)))
	require.NoError(t, st.CreateUser(t.Context(), newer, time.Now()))

	router := chi.NewRouter()
	// GET /users never touches the audit store, so nil is safe here.
	api.HandlerFromMux(handler.NewServer(st, nil, zap.NewNop()), router)
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, srv.URL+"/users", nil)
	require.NoError(t, err)

	resp, err := srv.Client().Do(req)
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Equal(t, "application/json", resp.Header.Get("Content-Type"))

	var users []store.User
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&users))
	require.Len(t, users, 2)

	// Oldest first, and every user has a UUID + a valid UTC timestamp.
	assert.Equal(t, older, users[0].ID)
	assert.Equal(t, newer, users[1].ID)
	for _, u := range users {
		_, perr := uuid.Parse(u.ID)
		require.NoError(t, perr)
		assert.False(t, u.CreatedAt.IsZero())
	}
}

func get(t *testing.T, st *store.Store, au *audit.Store, path string) *httptest.ResponseRecorder {
	t.Helper()

	router := chi.NewRouter()
	api.HandlerFromMux(handler.NewServer(st, au, zap.NewNop()), router)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	return rec
}

func requireProblem500(t *testing.T, resp *httptest.ResponseRecorder, path string) {
	t.Helper()

	require.Equal(t, http.StatusInternalServerError, resp.Code)
	require.Equal(t, "application/problem+json", resp.Header().Get("Content-Type"))

	var body map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&body))
	assert.Equal(t, map[string]any{
		"type":     "about:blank",
		"title":    "Internal Server Error",
		"status":   float64(http.StatusInternalServerError),
		"detail":   nil,
		"instance": path,
		"code":     nil,
	}, body)
}

func TestListUsersFailure(t *testing.T) {
	t.Parallel()

	db := pgstoretest.NewDB(t, pgMajor, data.FS)
	require.NoError(t, db.Close())

	requireProblem500(t, get(t, store.New(db), nil, "/users"), "/users")
}

func TestListAudit(t *testing.T) {
	t.Parallel()

	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	t.Cleanup(func() { _ = rdb.Close() })

	resp := get(t, nil, audit.New(rdb), "/audit")

	require.Equal(t, http.StatusOK, resp.Code)
	require.Equal(t, "application/json", resp.Header().Get("Content-Type"))

	var events map[string]any
	require.NoError(t, json.NewDecoder(resp.Body).Decode(&events))
	assert.Empty(t, events)
}

func TestListAuditFailure(t *testing.T) {
	t.Parallel()

	rdb := redis.NewClient(&redis.Options{Addr: miniredis.RunT(t).Addr()})
	require.NoError(t, rdb.Close())

	requireProblem500(t, get(t, nil, audit.New(rdb), "/audit"), "/audit")
}
