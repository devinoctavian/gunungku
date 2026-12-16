package db_test

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"golang.org/x/crypto/bcrypt"
)

func openAndResetTestDB(t *testing.T) *sql.DB {
	t.Helper()
	config.LoadDotEnv()
	dsn := os.Getenv("TEST_DB_DSN")
	if dsn == "" {
		t.Fatal("TEST_DB_DSN is required")
	}
	conn, err := db.Open(dsn)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })

	if err := db.ResetTestDB(context.Background(), conn); err != nil {
		t.Fatalf("ResetTestDB: %v", err)
	}
	return conn
}

func TestMigrateAndIdempotentSeed(t *testing.T) {
	conn := openAndResetTestDB(t)
	ctx := context.Background()

	if err := db.Migrate(ctx, conn); err != nil {
		t.Fatalf("Migrate: %v", err)
	}

	expectedTables := []string{
		"users",
		"trails",
		"checkpoints",
		"daily_quotas",
		"bookings",
		"booking_members",
		"checkpoint_logs",
	}
	for _, tbl := range expectedTables {
		var count int
		err := conn.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM information_schema.tables WHERE table_schema = DATABASE() AND table_name = ?",
			tbl,
		).Scan(&count)
		if err != nil || count != 1 {
			t.Fatalf("expected table %s to exist, count=%d err=%v", tbl, count, err)
		}
	}

	fixedNow := time.Date(2026, 12, 16, 10, 0, 0, 0, config.WIBLocation())

	if err := db.Seed(ctx, conn, fixedNow); err != nil {
		t.Fatalf("first Seed: %v", err)
	}
	if err := db.Seed(ctx, conn, fixedNow); err != nil {
		t.Fatalf("second Seed (idempotency): %v", err)
	}

	assertCount := func(table string, want int) {
		t.Helper()
		var got int
		if err := conn.QueryRowContext(ctx, "SELECT COUNT(*) FROM `"+table+"`").Scan(&got); err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if got != want {
			t.Fatalf("table %s: expected %d rows, got %d", table, want, got)
		}
	}

	assertCount("users", 3)
	assertCount("trails", 3)
	assertCount("checkpoints", 14)
	assertCount("daily_quotas", 42)
	assertCount("bookings", 2)
	assertCount("booking_members", 5)
	assertCount("checkpoint_logs", 2)

	// Verify demo account passwords validate via bcrypt.
	creds := map[string]string{
		"admin@gunungku.id":   "gunungku-admin",
		"ranger@gunungku.id":  "gunungku-ranger",
		"pendaki@gunungku.id": "gunungku-hiker",
	}
	for email, pass := range creds {
		var hash string
		if err := conn.QueryRowContext(ctx, "SELECT password_hash FROM users WHERE email = ?", email).Scan(&hash); err != nil {
			t.Fatalf("query user %s: %v", email, err)
		}
		if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte(pass)); err != nil {
			t.Fatalf("bcrypt mismatch for %s: %v", email, err)
		}
	}

	// Verify active vs overdue deterministic timestamps in WIB.
	var activeReturn, overdueReturn time.Time
	if err := conn.QueryRowContext(ctx, "SELECT expected_return_at FROM bookings WHERE booking_code = 'GNK-DEMO-ACTIVE01'").Scan(&activeReturn); err != nil {
		t.Fatalf("query GNK-DEMO-ACTIVE01: %v", err)
	}
	if err := conn.QueryRowContext(ctx, "SELECT expected_return_at FROM bookings WHERE booking_code = 'GNK-DEMO-OVERDUE1'").Scan(&overdueReturn); err != nil {
		t.Fatalf("query GNK-DEMO-OVERDUE1: %v", err)
	}

	if !activeReturn.After(fixedNow) {
		t.Fatalf("expected GNK-DEMO-ACTIVE01 expected_return_at (%s) > fixedNow (%s)", activeReturn, fixedNow)
	}
	if !overdueReturn.Before(fixedNow) {
		t.Fatalf("expected GNK-DEMO-OVERDUE1 expected_return_at (%s) < fixedNow (%s)", overdueReturn, fixedNow)
	}

	var todayRem int
	if err := conn.QueryRowContext(ctx, `
		SELECT dq.remaining_quota
		FROM daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'cibodas' AND dq.quota_date = '2026-12-16'`,
	).Scan(&todayRem); err != nil {
		t.Fatalf("query today cibodas quota: %v", err)
	}
	if todayRem != 57 {
		t.Fatalf("expected cibodas 2026-12-16 remaining_quota=57 after active seed, got %d", todayRem)
	}
}
