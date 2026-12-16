package web_test

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/devinoctavian/gunungku/internal/auth"
	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"github.com/devinoctavian/gunungku/internal/web"
)

func setupSeededApp(t *testing.T, nodeName, jwtSecret string) (*web.App, time.Time) {
	t.Helper()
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
		NodeName:  nodeName,
		JWTSecret: jwtSecret,
		Now:       func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("web.New: %v", err)
	}
	return app, fixedNow
}

func postForm(handler http.Handler, path string, form url.Values, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range cookies {
		req.AddCookie(c)
	}
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func findSessionCookie(rec *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range rec.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	return nil
}

func TestHikerCanRegisterLoginAndLogoutWithHttpOnlyJWTCookie(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "cluster-secret-123")
	h := app.Handler()

	// Register new Hiker.
	regRec := postForm(h, "/register", url.Values{
		"full_name": {"Siti Nurhaliza"},
		"email":     {"siti@gunungku.id"},
		"phone":     {"081298765432"},
		"password":  {"rahasia123"},
	})
	if regRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 redirect after register, got %d: %s", regRec.Code, regRec.Body.String())
	}
	if loc := regRec.Header().Get("Location"); loc != "/hiker" {
		t.Fatalf("expected redirect to /hiker, got %q", loc)
	}
	cookie := findSessionCookie(regRec)
	if cookie == nil || cookie.Value == "" {
		t.Fatal("expected gunungku_session cookie to be set on register")
	}
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteLaxMode {
		t.Fatalf("expected HttpOnly + SameSite=Lax cookie, got HttpOnly=%v SameSite=%v", cookie.HttpOnly, cookie.SameSite)
	}

	// Access /hiker with cookie.
	reqHiker := httptest.NewRequest(http.MethodGet, "/hiker", nil)
	reqHiker.AddCookie(cookie)
	recHiker := httptest.NewRecorder()
	h.ServeHTTP(recHiker, reqHiker)
	if recHiker.Code != http.StatusOK || !strings.Contains(recHiker.Body.String(), "Siti Nurhaliza") {
		t.Fatalf("expected 200 and user name on /hiker, got %d", recHiker.Code)
	}

	// Duplicate email returns 422 with inline error.
	dupRec := postForm(h, "/register", url.Values{
		"full_name": {"Siti Duplikat"},
		"email":     {"siti@gunungku.id"},
		"phone":     {"081200000000"},
		"password":  {"rahasia123"},
	})
	if dupRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on duplicate email, got %d", dupRec.Code)
	}

	// Logout clears cookie.
	outRec := postForm(h, "/logout", url.Values{}, cookie)
	if outRec.Code != http.StatusSeeOther {
		t.Fatalf("expected 303 on logout, got %d", outRec.Code)
	}
	cleared := findSessionCookie(outRec)
	if cleared == nil || cleared.MaxAge >= 0 {
		t.Fatalf("expected cleared cookie with MaxAge < 0, got %+v", cleared)
	}

	// Wrong password fails 401.
	badLogin := postForm(h, "/login", url.Values{
		"email":    {"siti@gunungku.id"},
		"password": {"salah-banget"},
	})
	if badLogin.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on bad password, got %d", badLogin.Code)
	}

	// Valid password succeeds.
	okLogin := postForm(h, "/login", url.Values{
		"email":    {"siti@gunungku.id"},
		"password": {"rahasia123"},
	})
	if okLogin.Code != http.StatusSeeOther || findSessionCookie(okLogin) == nil {
		t.Fatalf("expected 303 + session cookie on valid login, got %d", okLogin.Code)
	}
}

func TestStatelessJWTCookieSurvivesFailoverAcrossSeparateAppInstances(t *testing.T) {
	appNode1, fixedNow := setupSeededApp(t, "Web-1", "shared-cluster-secret")
	loginRec := postForm(appNode1.Handler(), "/login", url.Values{
		"email":    {"pendaki@gunungku.id"},
		"password": {"gunungku-hiker"},
	})
	if loginRec.Code != http.StatusSeeOther {
		t.Fatalf("login on Web-1 failed: %d", loginRec.Code)
	}
	cookie := findSessionCookie(loginRec)
	if cookie == nil {
		t.Fatal("missing session cookie from Web-1")
	}

	// Independent EC2 node (Web-2) sharing same JWT_SECRET & DB.
	conn2 := openTestDB(t)
	appNode2, err := web.New(web.Config{
		DB:        conn2,
		NodeName:  "Web-2",
		JWTSecret: "shared-cluster-secret",
		Now:       func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("web.New node 2: %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/hiker", nil)
	req.AddCookie(cookie)
	rec := httptest.NewRecorder()
	appNode2.Handler().ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200 on Web-2 failover without re-login, got %d", rec.Code)
	}
	if rec.Header().Get("X-GunungKu-Node") != "Web-2" {
		t.Fatalf("expected X-GunungKu-Node=Web-2, got %q", rec.Header().Get("X-GunungKu-Node"))
	}

	// Different secret rejects cookie.
	appWrong, err := web.New(web.Config{
		DB:        conn2,
		NodeName:  "Web-Rogue",
		JWTSecret: "different-secret",
		Now:       func() time.Time { return fixedNow },
	})
	if err != nil {
		t.Fatalf("web.New rogue: %v", err)
	}
	reqRogue := httptest.NewRequest(http.MethodGet, "/hiker", nil)
	reqRogue.AddCookie(cookie)
	recRogue := httptest.NewRecorder()
	appWrong.Handler().ServeHTTP(recRogue, reqRogue)
	if recRogue.Code != http.StatusSeeOther || !strings.HasPrefix(recRogue.Header().Get("Location"), "/login") {
		t.Fatalf("expected redirect to /login on mismatched JWT_SECRET, got %d (%s)", recRogue.Code, recRogue.Header().Get("Location"))
	}
}

func TestRBACEnforcesRoleBoundariesAcrossHikerRangerAdmin(t *testing.T) {
	app, _ := setupSeededApp(t, "Web-1", "rbac-secret")
	h := app.Handler()

	// Unauthenticated redirects to /login?next=...
	for _, path := range []string{"/hiker", "/ranger", "/admin"} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/login?next="+url.QueryEscape(path) {
			t.Fatalf("unauthenticated GET %s: expected 303 to /login?next=%s, got %d (%q)", path, path, rec.Code, rec.Header().Get("Location"))
		}
	}

	loginAs := func(email, password string) *http.Cookie {
		rec := postForm(h, "/login", url.Values{"email": {email}, "password": {password}})
		if rec.Code != http.StatusSeeOther {
			t.Fatalf("login %s failed: %d", email, rec.Code)
		}
		c := findSessionCookie(rec)
		if c == nil {
			t.Fatalf("missing cookie for %s", email)
		}
		return c
	}

	assertStatus := func(cookie *http.Cookie, path string, want int) {
		t.Helper()
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Fatalf("GET %s expected status %d, got %d", path, want, rec.Code)
		}
	}

	hikerCookie := loginAs("pendaki@gunungku.id", "gunungku-hiker")
	assertStatus(hikerCookie, "/hiker", http.StatusOK)
	assertStatus(hikerCookie, "/ranger", http.StatusForbidden)
	assertStatus(hikerCookie, "/admin", http.StatusForbidden)

	rangerCookie := loginAs("ranger@gunungku.id", "gunungku-ranger")
	assertStatus(rangerCookie, "/ranger", http.StatusOK)
	assertStatus(rangerCookie, "/admin", http.StatusForbidden)

	adminCookie := loginAs("admin@gunungku.id", "gunungku-admin")
	assertStatus(adminCookie, "/admin", http.StatusOK)
	assertStatus(adminCookie, "/ranger", http.StatusOK)
}
