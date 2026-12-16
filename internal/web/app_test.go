package web_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"github.com/devinoctavian/gunungku/internal/web"
)

func openTestDB(t *testing.T) *sql.DB {
	t.Helper()
	config.LoadDotEnv()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Fatal("TEST_DB_DSN is required to run integration tests against real InnoDB")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func TestServerConfigEnforcesALBIdleTimeoutAndPoolCap(t *testing.T) {
	conn := openTestDB(t)
	if got := conn.Stats().MaxOpenConnections; got != 15 {
		t.Fatalf("expected MaxOpenConnections = 15, got %d", got)
	}

	srv := web.NewHTTPServer(":8080", http.NewServeMux())
	if srv.IdleTimeout < 75*time.Second {
		t.Fatalf("expected IdleTimeout >= 75s for AWS ALB, got %s", srv.IdleTimeout)
	}
}

func TestHealthEndpointReturns200WhenHealthyAnd503WhenDBClosed(t *testing.T) {
	conn := openTestDB(t)
	app, err := web.New(web.Config{
		DB:        conn,
		NodeName:  "Web-2",
		JWTSecret: "test-secret",
		Now: func() time.Time {
			return time.Date(2026, 12, 16, 10, 0, 0, 0, config.WIBLocation())
		},
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}

	ts := httptest.NewServer(app.Handler())
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/health")
	if err != nil {
		t.Fatalf("GET /health: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("X-GunungKu-Node"); got != "Web-2" {
		t.Fatalf("expected X-GunungKu-Node=Web-2, got %q", got)
	}

	var payload struct {
		Status      string  `json:"status"`
		Node        string  `json:"node"`
		DBLatencyMS float64 `json:"db_latency_ms"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		t.Fatalf("decode /health json: %v", err)
	}
	if payload.Status != "ok" || payload.Node != "Web-2" || payload.DBLatencyMS < 0 {
		t.Fatalf("unexpected healthy payload: %+v", payload)
	}

	// Simulate DB outage with an isolated pool that is closed.
	config.LoadDotEnv()
	badConn, err := db.Open(os.Getenv("TEST_DB_DSN"))
	if err != nil {
		t.Fatalf("open second test db: %v", err)
	}
	_ = badConn.Close()

	degradedApp, err := web.New(web.Config{
		DB:        badConn,
		NodeName:  "Web-2",
		JWTSecret: "test-secret",
	})
	if err != nil {
		t.Fatalf("web.New degraded: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/health", nil)
	rec := httptest.NewRecorder()
	degradedApp.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 Service Unavailable, got %d", rec.Code)
	}
	if got := rec.Header().Get("X-GunungKu-Node"); got != "Web-2" {
		t.Fatalf("expected X-GunungKu-Node=Web-2 on degraded response, got %q", got)
	}

	var badPayload struct {
		Status string `json:"status"`
		Node   string `json:"node"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&badPayload); err != nil {
		t.Fatalf("decode degraded /health json: %v", err)
	}
	if badPayload.Status != "degraded" || badPayload.Node != "Web-2" {
		t.Fatalf("unexpected degraded payload: %+v", badPayload)
	}
	_ = context.Background()
}

func TestHomeRendersAlpineShellAndNodeTelemetryPill(t *testing.T) {
	conn := openTestDB(t)
	ctx := context.Background()
	if err := db.ResetTestDB(ctx, conn); err != nil {
		t.Fatalf("ResetTestDB: %v", err)
	}
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	fixedNow := time.Date(2026, 12, 16, 10, 0, 0, 0, config.WIBLocation())
	if err := db.Seed(ctx, conn, fixedNow); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	app, err := web.New(web.Config{
		DB:        conn,
		NodeName:  "Web-3",
		JWTSecret: "test-secret",
		Now:       func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	app.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for GET /, got %d: %s", rec.Code, rec.Body.String())
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("expected text/html content-type, got %q", ct)
	}
	if nodeHdr := rec.Header().Get("X-GunungKu-Node"); nodeHdr != "Web-3" {
		t.Fatalf("expected X-GunungKu-Node=Web-3, got %q", nodeHdr)
	}

	body := rec.Body.String()
	requiredTokens := []string{
		`href="#main-content"`,
		`<main id="main-content"`,
		`Plus Jakarta Sans`,
		`JetBrains Mono`,
		`#F5F7FA`,
		`#003B95`,
		`#006CE4`,
		`#FFB700`,
		`Web-3`,
		`ms`,
		`GunungKu`,
		`Rp 29.000`,
	}
	for _, tok := range requiredTokens {
		if !strings.Contains(body, tok) {
			t.Fatalf("expected response HTML to contain %q", tok)
		}
	}
}
