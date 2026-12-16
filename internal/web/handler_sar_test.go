package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"github.com/devinoctavian/gunungku/internal/web"
)

func TestSARBoardShowsActiveHikersCheckpointStripAndDeterministicOverdueClock(t *testing.T) {
	conn := openTestDB(t)
	ctx := context.Background()
	if err := db.ResetTestDB(ctx, conn); err != nil {
		t.Fatalf("ResetTestDB: %v", err)
	}
	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	loc := config.WIBLocation()
	currentTime := time.Date(2026, 12, 16, 10, 0, 0, 0, loc)
	if err := db.Seed(ctx, conn, currentTime); err != nil {
		t.Fatalf("Seed: %v", err)
	}

	app, err := web.New(web.Config{
		DB:        conn,
		NodeName:  "Web-1",
		JWTSecret: "sar-secret",
		Now:       func() time.Time { return currentTime },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	h := app.Handler()
	rangerCookie := loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")

	// Full SAR Board page mounts HTMX live polling + initial board.
	req := httptest.NewRequest(http.MethodGet, "/ranger/sar", nil)
	req.AddCookie(rangerCookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on GET /ranger/sar, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		`hx-get="/ranger/partials/sar-board"`,
		`aria-live="polite"`,
		"GNK-DEMO-OVERDUE1",
		"GNK-DEMO-ACTIVE01",
		"Pos 3 Kandang Badak",
		"Alun-alun Suryakencana",
		"Pak Hendra Gunawan",
		"OVERDUE",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected /ranger/sar to contain %q", want)
		}
	}

	// Priority check: GNK-DEMO-OVERDUE1 appears before GNK-DEMO-ACTIVE01.
	idxOverdue := strings.Index(body, "GNK-DEMO-OVERDUE1")
	idxActive := strings.Index(body, "GNK-DEMO-ACTIVE01")
	if idxOverdue == -1 || idxActive == -1 || idxOverdue > idxActive {
		t.Fatalf("expected GNK-DEMO-OVERDUE1 (%d) to be pinned before GNK-DEMO-ACTIVE01 (%d)", idxOverdue, idxActive)
	}

	// Advance injected Clock past GNK-DEMO-ACTIVE01's 2026-12-17 18:00 WIB deadline without any DB write.
	currentTime = time.Date(2026, 12, 17, 18, 5, 0, 0, loc)
	// Re-login after 32-hour jump since stateless JWTs use 24h short expiration (ADR-0003).
	rangerCookie = loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")
	pReq := httptest.NewRequest(http.MethodGet, "/ranger/partials/sar-board?overdue=1", nil)
	pReq.AddCookie(rangerCookie)
	pRec := httptest.NewRecorder()
	h.ServeHTTP(pRec, pReq)
	if pRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /ranger/partials/sar-board, got %d", pRec.Code)
	}
	if push := pRec.Header().Get("HX-Push-Url"); push != "/ranger/sar?overdue=1" {
		t.Fatalf("expected HX-Push-Url=/ranger/sar?overdue=1, got %q", push)
	}
	pBody := pRec.Body.String()
	if !strings.Contains(pBody, "GNK-DEMO-OVERDUE1") || !strings.Contains(pBody, "GNK-DEMO-ACTIVE01") {
		t.Fatalf("expected both active teams to be OVERDUE at 2026-12-17 18:05 WIB: %s", pBody)
	}
	if !strings.Contains(pBody, "2 tim overdue") {
		t.Fatalf("expected summary count '2 tim overdue' in partial, got: %s", pBody)
	}
}

func TestSARBoardShowsEvacuationBannerWhenActiveTrailIsClosedAndEnforcesRBAC(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-2", "sar-evac-secret")
	h := app.Handler()
	conn := openTestDB(t)

	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	rangerCookie := loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")

	// Hiker forbidden on both full SAR page and partial.
	for _, path := range []string{"/ranger/sar", "/ranger/partials/sar-board"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(hikerCookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 for Hiker on %s, got %d", path, rec.Code)
		}
	}

	// Close Cibodas where GNK-DEMO-ACTIVE01 is currently CLIMBING.
	if _, err := conn.Exec("UPDATE trails SET status = 'CLOSED' WHERE slug = 'cibodas'"); err != nil {
		t.Fatalf("close cibodas: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/ranger/partials/sar-board", nil)
	req.AddCookie(rangerCookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /ranger/partials/sar-board, got %d", rec.Code)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "EVAKUASI") || !strings.Contains(body, "Jalur Cibodas") {
		t.Fatalf("expected evacuation alert banner referencing Jalur Cibodas, got: %s", body)
	}
}
