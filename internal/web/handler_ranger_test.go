package web_test

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestRangerCheckInCheckpointLogAndCrossTrailCheckOutLifecycle(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "ranger-secret")
	h := app.Handler()
	conn := openTestDB(t)

	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	rangerCookie := loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")

	// Hiker books Cibodas for 2026-12-20 (different from fixedNow 2026-12-16).
	bookRec := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-21"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"Raka Pratama"},
		"member_identity":         {"3273011001990001"},
		"member_phone":            {"081234567890"},
	}, hikerCookie)
	if bookRec.Code != http.StatusSeeOther {
		t.Fatalf("create booking failed: %d", bookRec.Code)
	}
	code := strings.TrimPrefix(bookRec.Header().Get("Location"), "/simaksi/")

	// Ranger opens /simaksi/{code}: sees inline Ranger action panel + visual date-mismatch warning.
	sReq := httptest.NewRequest(http.MethodGet, "/simaksi/"+code, nil)
	sReq.AddCookie(rangerCookie)
	sRec := httptest.NewRecorder()
	h.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on /simaksi/%s, got %d", code, sRec.Code)
	}
	sBody := sRec.Body.String()
	if !strings.Contains(sBody, "/ranger/bookings/"+code+"/check-in") {
		t.Fatal("expected inline Ranger Check-In form on /simaksi/{code}")
	}
	if !strings.Contains(sBody, "2026-12-20") || !strings.Contains(sBody, "2026-12-16") {
		t.Fatal("expected non-blocking visual date-mismatch warning comparing climb_date and today WIB")
	}

	// Ranger performs Check-In -> CLIMBING & PAID & initial basecamp log.
	ciRec := postForm(h, "/ranger/bookings/"+code+"/check-in", url.Values{}, rangerCookie)
	if ciRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on Check-In, got %d: %s", ciRec.Code, ciRec.Body.String())
	}

	var status, retStatus string
	var checkedInAt any
	if err := conn.QueryRow(
		"SELECT status, retribution_status, checked_in_at FROM bookings WHERE booking_code = ?",
		code,
	).Scan(&status, &retStatus, &checkedInAt); err != nil {
		t.Fatalf("query booking after check-in: %v", err)
	}
	if status != "CLIMBING" || retStatus != "PAID" || checkedInAt == nil {
		t.Fatalf("unexpected state after check-in: status=%s retStatus=%s checkedInAt=%v", status, retStatus, checkedInAt)
	}

	// Look up checkpoint IDs for Pos 3 Kandang Badak and Pos 2 Air Panas on Cibodas.
	var pos3ID, pos2ID int64
	if err := conn.QueryRow(`
		SELECT c.id FROM checkpoints c JOIN trails t ON t.id = c.trail_id
		WHERE t.slug = 'cibodas' AND c.sequence_order = 4`,
	).Scan(&pos3ID); err != nil {
		t.Fatalf("lookup pos 3: %v", err)
	}
	if err := conn.QueryRow(`
		SELECT c.id FROM checkpoints c JOIN trails t ON t.id = c.trail_id
		WHERE t.slug = 'cibodas' AND c.sequence_order = 3`,
	).Scan(&pos2ID); err != nil {
		t.Fatalf("lookup pos 2: %v", err)
	}

	// Flexible Checkpoint Logs: Pos 3 then Pos 2 (reverse/return movement).
	cp1 := postForm(h, "/ranger/bookings/"+code+"/checkpoint", url.Values{
		"checkpoint_id": {fmt.Sprintf("%d", pos3ID)},
		"note":          {"Naik menuju Kandang Badak"},
	}, rangerCookie)
	if cp1.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on checkpoint 1, got %d: %s", cp1.Code, cp1.Body.String())
	}
	cp2 := postForm(h, "/ranger/bookings/"+code+"/checkpoint", url.Values{
		"checkpoint_id": {fmt.Sprintf("%d", pos2ID)},
		"note":          {"Turun kembali lewat Pos 2 Air Panas"},
	}, rangerCookie)
	if cp2.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on checkpoint 2, got %d: %s", cp2.Code, cp2.Body.String())
	}

	// Verify /simaksi/{code} displays latest checkpoint Pos 2 Air Panas.
	sReq2 := httptest.NewRequest(http.MethodGet, "/simaksi/"+code, nil)
	sReq2.AddCookie(rangerCookie)
	sRec2 := httptest.NewRecorder()
	h.ServeHTTP(sRec2, sReq2)
	if !strings.Contains(sRec2.Body.String(), "Pos 2 Air Panas") {
		t.Fatal("expected /simaksi/{code} to show latest checkpoint Pos 2 Air Panas")
	}

	// Cross-trail Check-Out via gunung-putri -> COMPLETED.
	coRec := postForm(h, "/ranger/bookings/"+code+"/check-out", url.Values{
		"exit_trail_slug": {"gunung-putri"},
	}, rangerCookie)
	if coRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on cross-trail check-out, got %d: %s", coRec.Code, coRec.Body.String())
	}

	var exitSlug string
	var checkedOutAt any
	if err := conn.QueryRow(`
		SELECT b.status, et.slug, b.checked_out_at
		FROM bookings b
		JOIN trails et ON et.id = b.exit_trail_id
		WHERE b.booking_code = ?`,
		code,
	).Scan(&status, &exitSlug, &checkedOutAt); err != nil {
		t.Fatalf("query booking after check-out: %v", err)
	}
	if status != "COMPLETED" || exitSlug != "gunung-putri" || checkedOutAt == nil {
		t.Fatalf("unexpected state after check-out: status=%s exitSlug=%s checkedOutAt=%v", status, exitSlug, checkedOutAt)
	}

	// Subsequent checkpoint or check-out on COMPLETED booking returns 409 Conflict.
	if cpAfter := postForm(h, "/ranger/bookings/"+code+"/checkpoint", url.Values{
		"checkpoint_id": {fmt.Sprintf("%d", pos2ID)},
	}, rangerCookie); cpAfter.Code != http.StatusConflict {
		t.Fatalf("expected 409 on checkpoint after COMPLETED, got %d", cpAfter.Code)
	}
	if coAfter := postForm(h, "/ranger/bookings/"+code+"/check-out", url.Values{}, rangerCookie); coAfter.Code != http.StatusConflict {
		t.Fatalf("expected 409 on check-out after COMPLETED, got %d", coAfter.Code)
	}
}

func TestClosedTrailBlocksCheckInButAllowsCheckpointAndCheckOutForActiveTeams(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "closed-trail-secret")
	h := app.Handler()
	conn := openTestDB(t)

	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	rangerCookie := loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")

	bookRec := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-20"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"Raka Pratama"},
		"member_identity":         {"3273011001990001"},
		"member_phone":            {"081234567890"},
	}, hikerCookie)
	if bookRec.Code != http.StatusSeeOther {
		t.Fatalf("create booking failed: %d", bookRec.Code)
	}
	confirmedCode := strings.TrimPrefix(bookRec.Header().Get("Location"), "/simaksi/")

	// Admin/emergency closes Cibodas.
	if _, err := conn.Exec("UPDATE trails SET status = 'CLOSED' WHERE slug = 'cibodas'"); err != nil {
		t.Fatalf("close cibodas: %v", err)
	}

	// Check-In on CLOSED trail must fail 409.
	ciRec := postForm(h, "/ranger/bookings/"+confirmedCode+"/check-in", url.Values{}, rangerCookie)
	if ciRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 blocking Check-In on CLOSED trail, got %d", ciRec.Code)
	}

	// Active CLIMBING team GNK-DEMO-ACTIVE01 on closed Cibodas CAN still log checkpoint & Check-Out!
	var basecampID int64
	if err := conn.QueryRow(`
		SELECT c.id FROM checkpoints c JOIN trails t ON t.id = c.trail_id
		WHERE t.slug = 'cibodas' AND c.sequence_order = 1`,
	).Scan(&basecampID); err != nil {
		t.Fatalf("lookup basecamp: %v", err)
	}

	cpRec := postForm(h, "/ranger/bookings/GNK-DEMO-ACTIVE01/checkpoint", url.Values{
		"checkpoint_id": {fmt.Sprintf("%d", basecampID)},
		"note":          {"Evakuasi tiba di basecamp"},
	}, rangerCookie)
	if cpRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 allowing checkpoint on CLOSED trail for active team, got %d", cpRec.Code)
	}

	coRec := postForm(h, "/ranger/bookings/GNK-DEMO-ACTIVE01/check-out", url.Values{}, rangerCookie)
	if coRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 allowing check-out on CLOSED trail for active team, got %d", coRec.Code)
	}

	var activeStatus string
	if err := conn.QueryRow("SELECT status FROM bookings WHERE booking_code = 'GNK-DEMO-ACTIVE01'").Scan(&activeStatus); err != nil {
		t.Fatalf("query active status: %v", err)
	}
	if activeStatus != "COMPLETED" {
		t.Fatalf("expected GNK-DEMO-ACTIVE01 to become COMPLETED, got %s", activeStatus)
	}
}

func TestRangerWeatherUpdateReflectedOnPublicHomeAndRejectsInvalidCondition(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "weather-secret")
	h := app.Handler()

	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	rangerCookie := loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")

	// Hiker forbidden from Ranger endpoints.
	if hWeather := postForm(h, "/ranger/trails/cibodas/weather", url.Values{
		"weather_condition": {"BADAI"},
	}, hikerCookie); hWeather.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Hiker updating weather, got %d", hWeather.Code)
	}
	if hCheckIn := postForm(h, "/ranger/bookings/GNK-DEMO-ACTIVE01/check-in", url.Values{}, hikerCookie); hCheckIn.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for Hiker calling check-in, got %d", hCheckIn.Code)
	}

	// Invalid weather condition -> 422.
	badRec := postForm(h, "/ranger/trails/cibodas/weather", url.Values{
		"weather_condition": {"SALJU"},
		"weather_note":      {"Bad input"},
	}, rangerCookie)
	if badRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on invalid weather condition, got %d", badRec.Code)
	}

	// Valid weather update -> 303 and immediately visible on public GET /.
	okRec := postForm(h, "/ranger/trails/cibodas/weather", url.Values{
		"weather_condition": {"BADAI"},
		"weather_note":      {"Angin kencang di puncak"},
	}, rangerCookie)
	if okRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on weather update, got %d", okRec.Code)
	}

	homeReq := httptest.NewRequest(http.MethodGet, "/", nil)
	homeRec := httptest.NewRecorder()
	h.ServeHTTP(homeRec, homeReq)
	if homeRec.Code != http.StatusOK || !strings.Contains(homeRec.Body.String(), "BADAI") || !strings.Contains(homeRec.Body.String(), "Angin kencang di puncak") {
		t.Fatal("expected updated weather BADAI and note on public home page")
	}
}
