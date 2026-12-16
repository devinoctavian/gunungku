package loadtest_test

import (
	"context"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"github.com/devinoctavian/gunungku/internal/loadtest"
	"github.com/devinoctavian/gunungku/internal/web"
)

func TestLoadtestRunPreventsOverbookingAcrossConcurrentRequests(t *testing.T) {
	config.LoadDotEnv()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Fatal("TEST_DB_DSN is required")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer conn.Close()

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

	if _, err := conn.ExecContext(ctx, `
		UPDATE daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		SET dq.remaining_quota = 5
		WHERE t.slug = 'gunung-putri' AND dq.quota_date = '2026-12-23'`,
	); err != nil {
		t.Fatalf("cap remaining_quota: %v", err)
	}

	app, err := web.New(web.Config{
		DB:        conn,
		NodeName:  "Web-LoadTest",
		JWTSecret: "loadtest-secret",
		Now:       func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}

	ts := httptest.NewServer(app.Handler())
	defer ts.Close()

	res, err := loadtest.Run(ctx, loadtest.Config{
		BaseURL:           ts.URL,
		Email:             "pendaki@gunungku.id",
		Password:          "gunungku-hiker",
		TrailSlug:         "gunung-putri",
		ClimbDate:         "2026-12-23",
		ExitDate:          "2026-12-23",
		Concurrency:       25,
		MembersPerBooking: 2,
	})
	if err != nil {
		t.Fatalf("loadtest.Run: %v", err)
	}

	if res.CreatedCount != 2 || res.ConflictCount != 23 || res.OtherCount != 0 {
		t.Fatalf("expected 2 created, 23 conflict, 0 other; got created=%d conflict=%d other=%d", res.CreatedCount, res.ConflictCount, res.OtherCount)
	}
	if len(res.BookingCodes) != 2 {
		t.Fatalf("expected 2 booking codes, got %d", len(res.BookingCodes))
	}
	if res.NodeDistribution["Web-LoadTest"] != 25 {
		t.Fatalf("expected NodeDistribution[Web-LoadTest]=25, got %+v", res.NodeDistribution)
	}

	var rem int
	if err := conn.QueryRowContext(ctx, `
		SELECT dq.remaining_quota
		FROM daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'gunung-putri' AND dq.quota_date = '2026-12-23'`,
	).Scan(&rem); err != nil {
		t.Fatalf("query final remaining_quota: %v", err)
	}
	if rem != 1 {
		t.Fatalf("expected remaining_quota=1, got %d", rem)
	}
}
