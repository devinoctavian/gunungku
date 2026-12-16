package web_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net/http"
	"net/http/httptest"
	"os"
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
		path       string
		cookie     *http.Cookie
		isOperate  bool
		needsLabel bool
	}{
		{"/", nil, false, false},
		{"/login", nil, false, true},
		{"/register", nil, false, true},
		{"/simaksi/GNK-DEMO-ACTIVE01", nil, false, false},
		{"/hiker", hikerCookie, false, false},
		{"/bookings/new", hikerCookie, false, true},
		{"/ranger", rangerCookie, true, true},
		{"/ranger/sar", rangerCookie, true, false},
		{"/admin", adminCookie, true, true},
		{"/admin/reports", adminCookie, true, false},
		{"/admin/health", adminCookie, true, false},
	}

	bannedTokens := []string{
		"border-l-4",
		"placeholder:text-[#47544D]/70",
		"#1B4D3E",
		"#F6F7F4",
		"JetBrains Mono",
		"Waktu server (WIB)",
		"Balai Taman Nasional · Smart Simaksi",
		"hx-push-url=\"true\"",
		"—",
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
			`<svg`,
			`aria-hidden="true"`,
			`Plus Jakarta Sans`,
			`Inter`,
			`#003B95`,
			`cursor: pointer`,
			`id="mobile-nav-toggle"`,
			`id="htmx-error-banner"`,
		} {
			if !strings.Contains(body, required) {
				t.Fatalf("GET %s missing required landmark/design token %q", rt.path, required)
			}
		}

		if rt.isOperate && !strings.Contains(body, "<aside") {
			t.Fatalf("GET %s (Operate surface) expected desktop side-rail <aside>", rt.path)
		}
		if !rt.isOperate && strings.Contains(body, "<aside") {
			t.Fatalf("GET %s (non-Operate surface) unexpected <aside>", rt.path)
		}
		if rt.needsLabel && !strings.Contains(body, "<label") {
			t.Fatalf("GET %s (form surface) expected explicit <label> elements", rt.path)
		}

		for _, banned := range bannedTokens {
			if strings.Contains(body, banned) {
				t.Fatalf("GET %s contains banned AI-slop token %q", rt.path, banned)
			}
		}
	}
}

func TestWebHandlersUseInjectedClock(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read internal/web dir: %v", err)
	}

	fset := token.NewFileSet()
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}

		fileAst, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}

		for _, decl := range fileAst.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			allowTimeNow := name == "app.go" && fn.Name.Name == "New" && fn.Recv == nil
			if allowTimeNow {
				continue
			}

			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				pkg, ok := sel.X.(*ast.Ident)
				if ok && pkg.Name == "time" && sel.Sel.Name == "Now" {
					pos := fset.Position(call.Pos())
					t.Errorf("%s:%d: direct time.Now() call in %s is forbidden; use a.now()", name, pos.Line, fn.Name.Name)
				}
				return true
			})
		}
	}
}
