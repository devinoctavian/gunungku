package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/devinoctavian/gunungku/internal/db"
)

func loginUser(t *testing.T, h http.Handler, email, password string) *http.Cookie {
	t.Helper()
	rec := postForm(h, "/login", url.Values{
		"email":    {email},
		"password": {password},
	})
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("login %s failed: %d (%s)", email, rec.Code, rec.Body.String())
	}
	c := findSessionCookie(rec)
	if c == nil {
		t.Fatalf("missing session cookie for %s", email)
	}
	return c
}

func TestHikerBookingFlowCalculatesRetributionDeductsQuotaAndRendersSimaksi(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "booking-secret")
	h := app.Handler()
	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")

	// GET /bookings/new renders preselected trail & date cleanly.
	formReq := httptest.NewRequest(http.MethodGet, "/bookings/new?trail=cibodas&date=2026-12-20", nil)
	formReq.AddCookie(hikerCookie)
	formRec := httptest.NewRecorder()
	h.ServeHTTP(formRec, formReq)
	if formRec.Code != http.StatusOK || !strings.Contains(formRec.Body.String(), "Jalur Cibodas") {
		t.Fatalf("expected 200 on GET /bookings/new, got %d", formRec.Code)
	}

	// Submit 3-person 2-day booking with second member chosen as leader: 29000 * 3 * 2 = 174000.
	form := url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-21"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"leader_index":            {"1"},
		"member_name":             {"Raka Pratama", "Dina Kartika", "Yoga Saputra"},
		"member_identity":         {"3273011001990001", "3273011001990009", "3273011001990010"},
		"member_phone":            {"081234567890", "081234567898", "081234567899"},
	}
	rec := postForm(h, "/bookings", form, hikerCookie)
	if rec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after POST /bookings, got %d: %s", rec.Code, rec.Body.String())
	}
	loc := rec.Header().Get("Location")
	if !strings.HasPrefix(loc, "/simaksi/GNK-") {
		t.Fatalf("expected redirect to /simaksi/GNK-..., got %q", loc)
	}
	bookingCode := strings.TrimPrefix(loc, "/simaksi/")

	// Verify quota deducted from 60 to 57 in InnoDB.
	conn := openTestDB(t)
	var rem int
	if err := conn.QueryRow(`
		SELECT dq.remaining_quota
		FROM daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'cibodas' AND dq.quota_date = '2026-12-20'`,
	).Scan(&rem); err != nil {
		t.Fatalf("query remaining_quota: %v", err)
	}
	if rem != 57 {
		t.Fatalf("expected remaining_quota = 57, got %d", rem)
	}

	var leaderName string
	if err := conn.QueryRow(`
		SELECT bm.full_name
		FROM booking_members bm
		JOIN bookings b ON b.id = bm.booking_id
		WHERE b.booking_code = ? AND bm.is_leader = 1`,
		bookingCode,
	).Scan(&leaderName); err != nil {
		t.Fatalf("query booking leader: %v", err)
	}
	if leaderName != "Dina Kartika" {
		t.Fatalf("expected leader Dina Kartika (leader_index=1), got %q", leaderName)
	}

	// Verify e-Simaksi page shows CONFIRMED, UNPAID, Rp 174.000, deadline 18:00 WIB, 3 members, and SVG QR.
	sReq := httptest.NewRequest(http.MethodGet, loc, nil)
	sReq.AddCookie(hikerCookie)
	sRec := httptest.NewRecorder()
	h.ServeHTTP(sRec, sReq)
	if sRec.Code != http.StatusOK {
		t.Fatalf("expected 200 on %s, got %d", loc, sRec.Code)
	}
	sBody := sRec.Body.String()
	for _, want := range []string{
		bookingCode,
		"CONFIRMED",
		"UNPAID",
		"Rp 174.000",
		"21 Dec 2026 18:00 WIB",
		"Raka Pratama",
		"Dina Kartika",
		"Yoga Saputra",
		"<svg",
		"Batalkan Booking",
	} {
		if !strings.Contains(sBody, want) {
			t.Fatalf("expected e-Simaksi page to contain %q", want)
		}
	}

	// Verify /hiker lists the new booking with cancel action.
	hReq := httptest.NewRequest(http.MethodGet, "/hiker", nil)
	hReq.AddCookie(hikerCookie)
	hRec := httptest.NewRecorder()
	h.ServeHTTP(hRec, hReq)
	if hRec.Code != http.StatusOK || !strings.Contains(hRec.Body.String(), bookingCode) {
		t.Fatalf("expected /hiker to list %s, got %d", bookingCode, hRec.Code)
	}
}

func TestBookingValidationRejectsDuplicateNIKInvalidDurationAndClosedTrail(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "booking-val-secret")
	h := app.Handler()
	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")

	// Duplicate identity_number within same booking -> 422.
	dupRec := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-20"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"A", "B"},
		"member_identity":         {"3273011001990001", "3273011001990001"},
		"member_phone":            {"081211111111", "081222222222"},
	}, hikerCookie)
	if dupRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on duplicate NIK, got %d", dupRec.Code)
	}

	// Duration > 5 days (2026-12-20..2026-12-26 = 7 days) -> 422.
	longRec := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-26"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"A"},
		"member_identity":         {"3273011001990001"},
		"member_phone":            {"081211111111"},
	}, hikerCookie)
	if longRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on duration > 5 days, got %d", longRec.Code)
	}

	// exit_date < climb_date -> 422.
	revRec := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"cibodas"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-19"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"A"},
		"member_identity":         {"3273011001990001"},
		"member_phone":            {"081211111111"},
	}, hikerCookie)
	if revRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on exit_date < climb_date, got %d", revRec.Code)
	}

	// CLOSED trail -> 409 Conflict and quota unchanged.
	conn := openTestDB(t)
	if _, err := conn.Exec("UPDATE trails SET status = 'CLOSED' WHERE slug = 'selabintana'"); err != nil {
		t.Fatalf("close trail: %v", err)
	}
	closedRec := postForm(h, "/bookings", url.Values{
		"trail_slug":              {"selabintana"},
		"climb_date":              {"2026-12-20"},
		"exit_date":               {"2026-12-20"},
		"emergency_contact_name":  {"Ibu Dewi"},
		"emergency_contact_phone": {"081200009999"},
		"member_name":             {"A"},
		"member_identity":         {"3273011001990001"},
		"member_phone":            {"081211111111"},
	}, hikerCookie)
	if closedRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 Conflict on CLOSED trail, got %d", closedRec.Code)
	}

	var rem int
	if err := conn.QueryRow(`
		SELECT dq.remaining_quota
		FROM daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'selabintana' AND dq.quota_date = '2026-12-20'`,
	).Scan(&rem); err != nil {
		t.Fatalf("query selabintana quota: %v", err)
	}
	if rem != 35 {
		t.Fatalf("expected selabintana remaining_quota unchanged at 35, got %d", rem)
	}
}

func TestConcurrentWarKuotaPreventsOverbookingUnderInnoDBRowLock(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "warkuota-secret")
	conn := openTestDB(t)

	// Cap gunung-putri remaining_quota on 2026-12-22 to exactly 5 slots.
	if _, err := conn.Exec(`
		UPDATE daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		SET dq.remaining_quota = 5
		WHERE t.slug = 'gunung-putri' AND dq.quota_date = '2026-12-22'`,
	); err != nil {
		t.Fatalf("set remaining_quota=5: %v", err)
	}

	ts := httptest.NewServer(app.Handler())
	defer ts.Close()

	// Log in once to obtain valid stateless JWT cookie.
	hikerCookie := loginUser(t, app.Handler(), "pendaki@gunungku.id", "gunungku-hiker")

	const goroutines = 20
	startGate := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex
	createdCount := 0
	conflictCount := 0
	otherCount := 0

	client := &http.Client{}
	for i := 0; i < goroutines; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			form := url.Values{
				"trail_slug":              {"gunung-putri"},
				"climb_date":              {"2026-12-22"},
				"exit_date":               {"2026-12-23"},
				"emergency_contact_name":  {"Kontak Darurat"},
				"emergency_contact_phone": {"081200001111"},
				"member_name":             {"Pendaki Satu", "Pendaki Dua"},
				"member_identity":         {"3201010101010001", "3201010101010002"},
				"member_phone":            {"081211110001", "081211110002"},
			}
			req, err := http.NewRequest(http.MethodPost, ts.URL+"/bookings", strings.NewReader(form.Encode()))
			if err != nil {
				t.Errorf("new req %d: %v", idx, err)
				return
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Accept", "application/json")
			req.AddCookie(hikerCookie)

			<-startGate
			resp, err := client.Do(req)
			if err != nil {
				mu.Lock()
				otherCount++
				mu.Unlock()
				return
			}
			defer resp.Body.Close()

			var body struct {
				BookingCode string `json:"booking_code"`
				Status      string `json:"status"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&body)

			mu.Lock()
			switch resp.StatusCode {
			case http.StatusCreated:
				createdCount++
			case http.StatusConflict:
				conflictCount++
			default:
				otherCount++
				t.Logf("unexpected status %d on worker %d", resp.StatusCode, idx)
			}
			mu.Unlock()
		}(i)
	}

	close(startGate)
	wg.Wait()

	if otherCount != 0 {
		t.Fatalf("expected 0 unexpected/500 responses, got %d (created=%d conflict=%d)", otherCount, createdCount, conflictCount)
	}
	if createdCount != 2 || conflictCount != 18 {
		t.Fatalf("expected exactly 2 created and 18 conflict for 5 slots / 2-person teams, got created=%d conflict=%d", createdCount, conflictCount)
	}

	var rem int
	if err := conn.QueryRow(`
		SELECT dq.remaining_quota
		FROM daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'gunung-putri' AND dq.quota_date = '2026-12-22'`,
	).Scan(&rem); err != nil {
		t.Fatalf("query final remaining_quota: %v", err)
	}
	if rem != 1 {
		t.Fatalf("expected remaining_quota = 1, got %d", rem)
	}

	var confirmedMembers int
	if err := conn.QueryRow(`
		SELECT COALESCE(SUM(b.member_count), 0)
		FROM bookings b
		JOIN trails t ON t.id = b.trail_id
		WHERE t.slug = 'gunung-putri' AND b.climb_date = '2026-12-22' AND b.status = 'CONFIRMED'`,
	).Scan(&confirmedMembers); err != nil {
		t.Fatalf("query confirmed member sum: %v", err)
	}
	if confirmedMembers != 4 {
		t.Fatalf("expected confirmed member sum = 4, got %d", confirmedMembers)
	}
	_ = context.Background()
	_ = db.MaxOpenConns
}

func TestAtomicCancellationRestoresQuotaAndBlocksClimbingOrOtherHiker(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "cancel-secret")
	h := app.Handler()
	conn := openTestDB(t)

	ownerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	adminCookie := loginUser(t, h, "admin@gunungku.id", "gunungku-admin")

	// Register a second hiker who must not cancel owner's booking.
	otherReg := postForm(h, "/register", url.Values{
		"full_name": {"Budi Lain"},
		"email":     {"budi@gunungku.id"},
		"phone":     {"081277778888"},
		"password":  {"rahasia123"},
	})
	otherCookie := findSessionCookie(otherReg)
	if otherCookie == nil {
		t.Fatal("failed to register second hiker")
	}

	createBooking := func() string {
		rec := postForm(h, "/bookings", url.Values{
			"trail_slug":              {"cibodas"},
			"climb_date":              {"2026-12-24"},
			"exit_date":               {"2026-12-24"},
			"emergency_contact_name":  {"Ibu Dewi"},
			"emergency_contact_phone": {"081200009999"},
			"member_name":             {"Raka Pratama", "Adi Putra", "Sari Lestari"},
			"member_identity":         {"3273011001990001", "3273011001990021", "3273011001990022"},
			"member_phone":            {"081234567890", "081234567821", "081234567822"},
		}, ownerCookie)
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("create booking failed: %d (%s)", rec.Code, rec.Body.String())
		}
		return strings.TrimPrefix(rec.Header().Get("Location"), "/simaksi/")
	}

	code1 := createBooking()

	// Other hiker cannot cancel owner's booking -> 403.
	forbiddenRec := postForm(h, "/bookings/"+code1+"/cancel", url.Values{}, otherCookie)
	if forbiddenRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when another hiker cancels, got %d", forbiddenRec.Code)
	}

	// Owner cancels -> 303, status CANCELLED, quota restored to 60.
	cancelRec := postForm(h, "/bookings/"+code1+"/cancel", url.Values{}, ownerCookie)
	if cancelRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on owner cancel, got %d: %s", cancelRec.Code, cancelRec.Body.String())
	}

	var status string
	if err := conn.QueryRow("SELECT status FROM bookings WHERE booking_code = ?", code1).Scan(&status); err != nil {
		t.Fatalf("query status: %v", err)
	}
	if status != "CANCELLED" {
		t.Fatalf("expected CANCELLED, got %q", status)
	}

	var rem int
	if err := conn.QueryRow(`
		SELECT dq.remaining_quota
		FROM daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'cibodas' AND dq.quota_date = '2026-12-24'`,
	).Scan(&rem); err != nil {
		t.Fatalf("query restored quota: %v", err)
	}
	if rem != 60 {
		t.Fatalf("expected remaining_quota restored to 60, got %d", rem)
	}

	// Second cancel on already-cancelled booking -> 409 Conflict.
	twiceRec := postForm(h, "/bookings/"+code1+"/cancel", url.Values{}, ownerCookie)
	if twiceRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on double cancel, got %d", twiceRec.Code)
	}

	// CLIMBING booking cannot be cancelled even by owner or admin -> 409 Conflict.
	climbOwnerRec := postForm(h, "/bookings/GNK-DEMO-ACTIVE01/cancel", url.Values{}, ownerCookie)
	if climbOwnerRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when cancelling CLIMBING booking as owner, got %d", climbOwnerRec.Code)
	}
	climbAdminRec := postForm(h, "/bookings/GNK-DEMO-ACTIVE01/cancel", url.Values{}, adminCookie)
	if climbAdminRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 when cancelling CLIMBING booking as admin, got %d", climbAdminRec.Code)
	}

	// Admin CAN cancel a CONFIRMED booking and restore quota.
	code2 := createBooking()
	adminCancelRec := postForm(h, "/bookings/"+code2+"/cancel", url.Values{}, adminCookie)
	if adminCancelRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on admin cancel, got %d", adminCancelRec.Code)
	}
	if err := conn.QueryRow(`
		SELECT dq.remaining_quota
		FROM daily_quotas dq
		JOIN trails t ON t.id = dq.trail_id
		WHERE t.slug = 'cibodas' AND dq.quota_date = '2026-12-24'`,
	).Scan(&rem); err != nil {
		t.Fatalf("query restored quota after admin cancel: %v", err)
	}
	if rem != 60 {
		t.Fatalf("expected remaining_quota restored to 60 after admin cancel, got %d", rem)
	}
}
