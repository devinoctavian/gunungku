package web_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
)

func TestAdminCanManageTrailsCheckpointsQuotasAndEmergencyClosure(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "admin-secret")
	h := app.Handler()
	conn := openTestDB(t)

	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	rangerCookie := loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")
	adminCookie := loginUser(t, h, "admin@gunungku.id", "gunungku-admin")

	// Hiker & Ranger receive 403 Forbidden on Admin routes.
	for _, c := range []*http.Cookie{hikerCookie, rangerCookie} {
		for _, path := range []string{"/admin", "/admin/reports", "/admin/health"} {
			req := httptest.NewRequest(http.MethodGet, path, nil)
			req.AddCookie(c)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("expected 403 on GET %s for non-admin, got %d", path, rec.Code)
			}
		}
		postRec := postForm(h, "/admin/trails/cibodas/status", url.Values{"status": {"CLOSED"}}, c)
		if postRec.Code != http.StatusForbidden {
			t.Fatalf("expected 403 on POST trail status for non-admin, got %d", postRec.Code)
		}
	}

	// Admin creates a new trail, adds a checkpoint, and sets quotas.
	createTrailRec := postForm(h, "/admin/trails", url.Values{
		"slug":             {"pangrango"},
		"name":             {"Jalur Pangrango"},
		"elevation_m":      {"3019"},
		"daily_tariff_idr": {"35000"},
		"description":      {"Pendakian puncak Mandalawangi via Cibodas."},
	}, adminCookie)
	if createTrailRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on create trail, got %d: %s", createTrailRec.Code, createTrailRec.Body.String())
	}

	cpRec := postForm(h, "/admin/trails/pangrango/checkpoints", url.Values{
		"name":           {"Pos Puncak Pangrango"},
		"sequence_order": {"1"},
		"elevation_m":    {"3019"},
		"is_basecamp":    {"0"},
	}, adminCookie)
	if cpRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on add checkpoint, got %d: %s", cpRec.Code, cpRec.Body.String())
	}

	// Admin updates the newly added checkpoint (rename + mark as basecamp).
	var pangrangoCPID int64
	if err := conn.QueryRow(`
		SELECT c.id FROM checkpoints c JOIN trails t ON t.id = c.trail_id
		WHERE t.slug = 'pangrango' AND c.sequence_order = 1`,
	).Scan(&pangrangoCPID); err != nil {
		t.Fatalf("lookup pangrango checkpoint: %v", err)
	}
	cpUpdRec := postForm(h, "/admin/trails/pangrango/checkpoints/"+strconv.FormatInt(pangrangoCPID, 10), url.Values{
		"name":           {"Basecamp Pangrango"},
		"sequence_order": {"1"},
		"elevation_m":    {"1450"},
		"is_basecamp":    {"1"},
	}, adminCookie)
	if cpUpdRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on update checkpoint, got %d: %s", cpUpdRec.Code, cpUpdRec.Body.String())
	}
	var updatedCPName string
	var updatedCPBasecamp bool
	if err := conn.QueryRow("SELECT name, is_basecamp FROM checkpoints WHERE id = ?", pangrangoCPID).Scan(&updatedCPName, &updatedCPBasecamp); err != nil {
		t.Fatalf("verify updated checkpoint: %v", err)
	}
	if updatedCPName != "Basecamp Pangrango" || !updatedCPBasecamp {
		t.Fatalf("unexpected updated checkpoint: name=%q is_basecamp=%v", updatedCPName, updatedCPBasecamp)
	}

	quotaRec := postForm(h, "/admin/quotas", url.Values{
		"trail_slug": {"pangrango"},
		"start_date": {"2026-12-20"},
		"end_date":   {"2026-12-22"},
		"max_quota":  {"40"},
	}, adminCookie)
	if quotaRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on upsert quotas, got %d: %s", quotaRec.Code, quotaRec.Body.String())
	}

	// Public home immediately shows Jalur Pangrango and 40/40.
	homeReq := httptest.NewRequest(http.MethodGet, "/", nil)
	homeRec := httptest.NewRecorder()
	h.ServeHTTP(homeRec, homeReq)
	if !strings.Contains(homeRec.Body.String(), "Jalur Pangrango") || !strings.Contains(homeRec.Body.String(), "40/40") {
		t.Fatal("expected public home to show newly created Jalur Pangrango and 40/40 quota")
	}

	// Admin updates existing trail and toggles Cibodas to CLOSED.
	updRec := postForm(h, "/admin/trails/cibodas", url.Values{
		"name":             {"Jalur Cibodas Utama"},
		"elevation_m":      {"2958"},
		"daily_tariff_idr": {"30000"},
		"description":      {"Jalur utama terawat."},
	}, adminCookie)
	if updRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on update trail, got %d", updRec.Code)
	}

	closeRec := postForm(h, "/admin/trails/cibodas/status", url.Values{"status": {"CLOSED"}}, adminCookie)
	if closeRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on close trail, got %d", closeRec.Code)
	}

	// Booking on closed Cibodas returns 409 Conflict; SAR Board shows EVAKUASI for Jalur Cibodas Utama.
	bookClosed := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-20"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"Raka Pratama"},
		"member_identity":         {"3273011001990001"},
		"member_phone":            {"081234567890"},
	}, hikerCookie)
	if bookClosed.Code != http.StatusConflict {
		t.Fatalf("expected 409 booking on CLOSED cibodas, got %d", bookClosed.Code)
	}

	sarReq := httptest.NewRequest(http.MethodGet, "/ranger/partials/sar-board", nil)
	sarReq.AddCookie(rangerCookie)
	sarRec := httptest.NewRecorder()
	h.ServeHTTP(sarRec, sarReq)
	if !strings.Contains(sarRec.Body.String(), "EVAKUASI") || !strings.Contains(sarRec.Body.String(), "Jalur Cibodas Utama") {
		t.Fatal("expected SAR Board to show EVAKUASI banner for Jalur Cibodas Utama")
	}

	// Hiker books 3 seats on gunung-putri (50 -> 47), then Admin adjusts max_quota from 50 to 40 -> remaining becomes 37!
	gpBook := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"gunung-putri"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-20"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"A", "B", "C"},
		"member_identity":         {"3273011001990101", "3273011001990102", "3273011001990103"},
		"member_phone":            {"081200000001", "081200000002", "081200000003"},
	}, hikerCookie)
	if gpBook.Code != http.StatusSeeOther {
		t.Fatalf("gp booking failed: %d", gpBook.Code)
	}
	gpCode := strings.TrimPrefix(gpBook.Header().Get("Location"), "/simaksi/")

	adjRec := postForm(h, "/admin/quotas", url.Values{
		"trail_slug": {"gunung-putri"},
		"start_date": {"2026-12-20"},
		"end_date":   {"2026-12-20"},
		"max_quota":  {"40"},
	}, adminCookie)
	if adjRec.Code != http.StatusSeeOther {
		t.Fatalf("adjust quota failed: %d", adjRec.Code)
	}

	var maxQ, remQ int
	if err := conn.QueryRow(`
		SELECT dq.max_quota, dq.remaining_quota
		FROM daily_quotas dq JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'gunung-putri' AND dq.quota_date = '2026-12-20'`,
	).Scan(&maxQ, &remQ); err != nil {
		t.Fatalf("query adjusted quota: %v", err)
	}
	if maxQ != 40 || remQ != 37 {
		t.Fatalf("expected max_quota=40 and remaining_quota=37 (preserving 3 booked seats), got max=%d rem=%d", maxQ, remQ)
	}

	// Admin cancels gpCode with return_to=/admin -> 303 to /admin and remaining_quota=40.
	adminCancel := postForm(h, "/bookings/"+gpCode+"/cancel", url.Values{"return_to": {"/admin"}}, adminCookie)
	if adminCancel.Code != http.StatusSeeOther || adminCancel.Header().Get("Location") != "/admin" {
		t.Fatalf("expected 303 redirect to /admin, got %d (%q)", adminCancel.Code, adminCancel.Header().Get("Location"))
	}
	if err := conn.QueryRow(`
		SELECT dq.remaining_quota
		FROM daily_quotas dq JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'gunung-putri' AND dq.quota_date = '2026-12-20'`,
	).Scan(&remQ); err != nil {
		t.Fatalf("query restored quota: %v", err)
	}
	if remQ != 40 {
		t.Fatalf("expected remaining_quota=40 after admin cancel, got %d", remQ)
	}
}

func TestAdminReportsComputesAccurateVisitsAndRetributionChartData(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "reports-secret")
	h := app.Handler()

	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	adminCookie := loginUser(t, h, "admin@gunungku.id", "gunungku-admin")

	// Create 1 CONFIRMED (UNPAID) 2-person 1-day Cibodas booking -> Rp 58.000.
	b1 := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-20"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"P1", "P2"},
		"member_identity":         {"3273011001990201", "3273011001990202"},
		"member_phone":            {"081200000201", "081200000202"},
	}, hikerCookie)
	if b1.Code != http.StatusSeeOther {
		t.Fatalf("b1 failed: %d", b1.Code)
	}

	// Create 1 booking and immediately cancel it -> must be excluded from PNBP & visits.
	b2 := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-21"},
		"exit_date":               {"2026-12-21"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"P3"},
		"member_identity":         {"3273011001990203"},
		"member_phone":            {"081200000203"},
	}, hikerCookie)
	if b2.Code != http.StatusSeeOther {
		t.Fatalf("b2 failed: %d", b2.Code)
	}
	b2Code := strings.TrimPrefix(b2.Header().Get("Location"), "/simaksi/")
	_ = postForm(h, "/bookings/"+b2Code+"/cancel", url.Values{}, hikerCookie)

	req := httptest.NewRequest(http.MethodGet, "/admin/reports", nil)
	req.AddCookie(adminCookie)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /admin/reports, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"chart.umd.min.js",
		`id="visits-chart"`,
		`id="retribution-chart"`,
		`id="reports-chart-data"`,
		"Rp 290.000", // 174.000 (Cibodas active) + 116.000 (Gunung Putri overdue)
		"Rp 58.000",  // UNPAID confirmed booking
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected /admin/reports to contain %q", want)
		}
	}

	// Verify embedded JSON chart payload parses cleanly and excludes cancelled booking.
	const marker = `<script type="application/json" id="reports-chart-data">`
	start := strings.Index(body, marker)
	if start == -1 {
		t.Fatal("missing reports-chart-data JSON block")
	}
	rest := body[start+len(marker):]
	end := strings.Index(rest, "</script>")
	if end == -1 {
		t.Fatal("unterminated reports-chart-data JSON block")
	}
	var chartPayload struct {
		Dates          []string `json:"dates"`
		RetributionMap struct {
			Paid   []int `json:"paid"`
			Unpaid []int `json:"unpaid"`
		} `json:"retribution"`
	}
	if err := json.Unmarshal([]byte(rest[:end]), &chartPayload); err != nil {
		t.Fatalf("unmarshal reports-chart-data: %v", err)
	}
	if len(chartPayload.Dates) != 14 {
		t.Fatalf("expected 14 dates in chart payload, got %d", len(chartPayload.Dates))
	}
	paidSum := 0
	for _, v := range chartPayload.RetributionMap.Paid {
		paidSum += v
	}
	unpaidSum := 0
	for _, v := range chartPayload.RetributionMap.Unpaid {
		unpaidSum += v
	}
	if paidSum != 290000 || unpaidSum != 58000 {
		t.Fatalf("expected paidSum=290000 unpaidSum=58000, got paid=%d unpaid=%d", paidSum, unpaidSum)
	}
}

func TestAdminSystemHealthDisplaysNodeAndDBPoolStats(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-4", "health-admin-secret")
	h := app.Handler()
	adminCookie := loginUser(t, h, "admin@gunungku.id", "gunungku-admin")

	for _, path := range []string{"/admin/health", "/admin/partials/health"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(adminCookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("expected 200 on GET %s, got %d", path, rec.Code)
		}
		body := rec.Body.String()
		for _, want := range []string{"Web-4", "ms", "15", "OpenConnections", "InUse", "Idle"} {
			if !strings.Contains(body, want) {
				t.Fatalf("expected %s response to contain %q", path, want)
			}
		}
	}
}
