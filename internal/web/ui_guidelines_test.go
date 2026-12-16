package web_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestAllRoutesComplyWithDesignGuideAndAntiSlopFloor(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-UI", "ui-audit-secret")
	h := app.Handler()

	hikerCookie := loginUser(t, h, "pendaki@gunungku.id", "gunungku-hiker")
	rangerCookie := loginUser(t, h, "ranger@gunungku.id", "gunungku-ranger")
	adminCookie := loginUser(t, h, "admin@gunungku.id", "gunungku-admin")

	routes := []struct {
		path   string
		cookie *http.Cookie
	}{
		{"/", nil},
		{"/login", nil},
		{"/register", nil},
		{"/simaksi/GNK-DEMO-ACTIVE01", nil},
		{"/hiker", hikerCookie},
		{"/bookings/new", hikerCookie},
		{"/ranger", rangerCookie},
		{"/ranger/sar", rangerCookie},
		{"/admin", adminCookie},
		{"/admin/reports", adminCookie},
		{"/admin/health", adminCookie},
	}

	bannedTokens := []string{
		"border-l-4",
		"placeholder:text-[#47544D]/70",
		"hx-push-url=\"true\"",
		"🔥",
		"⛰️",
		"🚨",
		"✅",
		"❌",
	}

	for _, rt := range routes {
		req := httptest.NewRequest(http.MethodGet, rt.path, nil)
		if rt.cookie != nil {
			req.AddCookie(rt.cookie)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s expected 200 OK, got %d", rt.path, rec.Code)
		}
		if rec.Header().Get("X-GunungKu-Node") != "Web-UI" {
			t.Fatalf("GET %s missing X-GunungKu-Node=Web-UI", rt.path)
		}

		body := rec.Body.String()
		for _, required := range []string{
			`href="#main-content"`,
			`<main id="main-content"`,
			`<h1`,
			`Plus Jakarta Sans`,
			`JetBrains Mono`,
			`Web-UI`,
		} {
			if !strings.Contains(body, required) {
				t.Fatalf("GET %s missing required landmark/design token %q", rt.path, required)
			}
		}

		for _, banned := range bannedTokens {
			if strings.Contains(body, banned) {
				t.Fatalf("GET %s contains banned AI-slop token %q", rt.path, banned)
			}
		}
	}
}
