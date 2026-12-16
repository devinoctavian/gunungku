package web_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestPublicHomeShowsTrailsWeatherAnd14DayDailyQuotasWithFilters(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "public-secret")
	h := app.Handler()

	// Unauthenticated GET / shows all 3 seeded trails, weather, tariffs, and 14-day quotas.
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for GET /, got %d", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"Jalur Cibodas",
		"Jalur Gunung Putri",
		"Jalur Selabintana",
		"CERAH",
		"BERKABUT",
		"HUJAN",
		"Rp 29.000",
		"Rp 32.000",
		"57/60",
		"60/60",
		"50/50",
		"35/35",
		"2026-12-16",
		"2026-12-29",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected GET / body to contain %q", want)
		}
	}

	// HTMX partial filter by trail=cibodas and days=7 pushes full URL (never /partials/...).
	freq := httptest.NewRequest(http.MethodGet, "/partials/quotas?trail=cibodas&days=7", nil)
	frec := httptest.NewRecorder()
	h.ServeHTTP(frec, freq)

	if frec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /partials/quotas, got %d", frec.Code)
	}
	if push := frec.Header().Get("HX-Push-Url"); push != "/?trail=cibodas&days=7" {
		t.Fatalf("expected HX-Push-Url=/?trail=cibodas&days=7, got %q", push)
	}
	fbody := frec.Body.String()
	if !strings.Contains(fbody, "Jalur Cibodas") {
		t.Fatal("expected filtered partial to contain Jalur Cibodas")
	}
	if strings.Contains(fbody, "Jalur Gunung Putri") || strings.Contains(fbody, "Jalur Selabintana") {
		t.Fatal("expected filtered partial to exclude non-selected trails")
	}
	if !strings.Contains(fbody, "2026-12-22") || strings.Contains(fbody, "2026-12-23") {
		t.Fatal("expected days=7 filter to include 2026-12-22 and exclude 2026-12-23")
	}
}

func TestPublicSimaksiLookupRendersSVGQRAndHandles404(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-2", "simaksi-secret")
	h := app.Handler()

	// Lookup form redirects to /simaksi/{code}.
	lreq := httptest.NewRequest(http.MethodGet, "/simaksi/lookup?code=gnk-demo-active01", nil)
	lrec := httptest.NewRecorder()
	h.ServeHTTP(lrec, lreq)
	if lrec.Code != http.StatusSeeOther || lrec.Header().Get("Location") != "/simaksi/GNK-DEMO-ACTIVE01" {
		t.Fatalf("expected 303 redirect to /simaksi/GNK-DEMO-ACTIVE01, got %d (%q)", lrec.Code, lrec.Header().Get("Location"))
	}

	// Anonymous lookup masks NIK & emergency phone while showing SVG QR and permit status.
	req := httptest.NewRequest(http.MethodGet, "/simaksi/GNK-DEMO-ACTIVE01", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 OK for /simaksi/GNK-DEMO-ACTIVE01, got %d: %s", rec.Code, rec.Body.String())
	}
	body := rec.Body.String()
	for _, want := range []string{
		"GNK-DEMO-ACTIVE01",
		"<svg",
		`role="img"`,
		"Jalur Cibodas",
		"CLIMBING",
		"PAID",
		"Pos 3 Kandang Badak",
		"Raka Pratama",
		"••••0001",
	} {
		if !strings.Contains(body, want) {
			t.Fatalf("expected public e-Simaksi HTML to contain %q", want)
		}
	}
	if strings.Contains(body, "3273011001990001") {
		t.Fatal("anonymous public e-Simaksi lookup must not leak full unmasked NIK")
	}

	// Authenticated Ranger sees full unmasked NIK & emergency contact phone.
	loginRec := postForm(h, "/login", url.Values{
		"email":    {"ranger@gunungku.id"},
		"password": {"gunungku-ranger"},
	})
	rangerCookie := findSessionCookie(loginRec)
	if rangerCookie == nil {
		t.Fatal("failed to log in ranger")
	}
	rreq := httptest.NewRequest(http.MethodGet, "/simaksi/GNK-DEMO-ACTIVE01", nil)
	rreq.AddCookie(rangerCookie)
	rrec := httptest.NewRecorder()
	h.ServeHTTP(rrec, rreq)
	if rrec.Code != http.StatusOK || !strings.Contains(rrec.Body.String(), "3273011001990001") || !strings.Contains(rrec.Body.String(), "081399887766") {
		t.Fatalf("expected Ranger view to reveal full NIK and emergency phone, got %d", rrec.Code)
	}

	// Overdue booking shows OVERDUE alert badge with injected Clock.
	oreq := httptest.NewRequest(http.MethodGet, "/simaksi/GNK-DEMO-OVERDUE1", nil)
	orec := httptest.NewRecorder()
	h.ServeHTTP(orec, oreq)
	if orec.Code != http.StatusOK || !strings.Contains(orec.Body.String(), "OVERDUE") {
		t.Fatalf("expected 200 and OVERDUE badge on GNK-DEMO-OVERDUE1, got %d", orec.Code)
	}

	// Unknown code returns 404.
	nreq := httptest.NewRequest(http.MethodGet, "/simaksi/GNK-TIDAK-ADA", nil)
	nrec := httptest.NewRecorder()
	h.ServeHTTP(nrec, nreq)
	if nrec.Code != http.StatusNotFound {
		t.Fatalf("expected 404 for unknown booking code, got %d", nrec.Code)
	}
}
