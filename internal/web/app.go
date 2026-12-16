package web

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/devinoctavian/gunungku/internal/auth"
	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

//go:embed all:templates
var templatesFS embed.FS

type contextKey string

const claimsContextKey contextKey = "gunungku_claims"

// Config configures the GunungKu web application.
type Config struct {
	DB        *sql.DB
	NodeName  string
	JWTSecret string
	Now       func() time.Time
}

// App serves GunungKu HTTP routes and HTML views.
type App struct {
	db        *sql.DB
	nodeName  string
	jwtSecret string
	now       func() time.Time
	templates map[string]*template.Template
}

type nodeTelemetry struct {
	NodeName    string
	DBHealthy   bool
	DBLatencyMS float64
}

type baseViewData struct {
	nodeTelemetry
	Title            string
	User             *auth.Claims
	CurrentPath      string
	IsOperateSurface bool
}

type trailSummary struct {
	Name             string
	Slug             string
	ElevationM       int
	DailyTariffIDR   int
	Status           string
	WeatherCondition string
	WeatherNote      string
}

// New constructs a configured App instance.
func New(cfg Config) (*App, error) {
	if cfg.DB == nil {
		return nil, fmt.Errorf("web.New requires non-nil DB")
	}
	nodeName := cfg.NodeName
	if nodeName == "" {
		if host, err := os.Hostname(); err == nil && host != "" {
			nodeName = host
		} else {
			nodeName = "Web-Local"
		}
	}
	jwtSecret := cfg.JWTSecret
	if jwtSecret == "" {
		jwtSecret = "dev-gunungku-shared-secret-change-in-prod"
	}
	nowFn := cfg.Now
	if nowFn == nil {
		loc := config.WIBLocation()
		nowFn = func() time.Time { return time.Now().In(loc) }
	}

	funcs := template.FuncMap{
		"formatIDR": formatIDR,
		"hasRole": func(u *auth.Claims, roles ...string) bool {
			if u == nil {
				return false
			}
			for _, role := range roles {
				if u.Role == role {
					return true
				}
			}
			return false
		},
	}

	pageFiles := map[string][]string{
		"home.html":               {"templates/layouts/base.html", "templates/partials/quota_board.html", "templates/pages/public/home.html"},
		"simaksi.html":            {"templates/layouts/base.html", "templates/pages/public/simaksi.html"},
		"booking_new.html":        {"templates/layouts/base.html", "templates/pages/hiker/booking_new.html"},
		"hiker_dashboard.html":    {"templates/layouts/base.html", "templates/pages/hiker/dashboard.html"},
		"ranger_dashboard.html":   {"templates/layouts/base.html", "templates/pages/ranger/dashboard.html"},
		"sar_page.html":           {"templates/layouts/base.html", "templates/partials/sar_board.html", "templates/pages/ranger/sar.html"},
		"admin_dashboard.html":    {"templates/layouts/base.html", "templates/pages/admin/dashboard.html"},
		"admin_reports.html":      {"templates/layouts/base.html", "templates/pages/admin/reports.html"},
		"admin_health.html":       {"templates/layouts/base.html", "templates/partials/admin_health_panel.html", "templates/pages/admin/health.html"},
		"login.html":              {"templates/layouts/base.html", "templates/pages/auth/login.html"},
		"register.html":           {"templates/layouts/base.html", "templates/pages/auth/register.html"},
		"error.html":              {"templates/layouts/base.html", "templates/pages/error.html"},
		"quota_board.html":        {"templates/partials/quota_board.html"},
		"sar_board.html":          {"templates/partials/sar_board.html"},
		"admin_health_panel.html": {"templates/partials/admin_health_panel.html"},
	}

	parsed := make(map[string]*template.Template, len(pageFiles))
	for name, files := range pageFiles {
		rootName := "layout"
		switch name {
		case "quota_board.html":
			rootName = "quota_board"
		case "sar_board.html":
			rootName = "sar_board"
		case "admin_health_panel.html":
			rootName = "admin_health_panel"
		}
		tmpl, err := template.New(rootName).Funcs(funcs).ParseFS(templatesFS, files...)
		if err != nil {
			return nil, fmt.Errorf("parse template %s: %w", name, err)
		}
		parsed[name] = tmpl
	}

	return &App{
		db:        cfg.DB,
		nodeName:  nodeName,
		jwtSecret: jwtSecret,
		now:       nowFn,
		templates: parsed,
	}, nil
}

// NewHTTPServer builds an http.Server configured for AWS ALB keep-alive reuse (>= 75s IdleTimeout).
func NewHTTPServer(addr string, handler http.Handler) *http.Server {
	return &http.Server{
		Addr:              addr,
		Handler:           handler,
		IdleTimeout:       75 * time.Second,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
}

// Handler mounts all HTTP routes and middleware.
func (a *App) Handler() http.Handler {
	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(a.nodeHeaderMiddleware)
	r.Use(a.optionalAuthMiddleware)

	r.Get("/health", a.handleHealth)
	r.Get("/", a.handleHome)
	r.Get("/partials/quotas", a.handleQuotasPartial)
	r.Get("/simaksi/lookup", a.handleSimaksiLookup)
	r.Get("/simaksi/{code}", a.handleSimaksiDetail)

	r.Get("/login", a.handleLoginForm)
	r.Post("/login", a.handleLoginSubmit)
	r.Get("/register", a.handleRegisterForm)
	r.Post("/register", a.handleRegisterSubmit)
	r.Post("/logout", a.handleLogout)

	r.Group(func(r chi.Router) {
		r.Use(a.requireRole("HIKER", "RANGER", "ADMIN"))
		r.Get("/hiker", a.handleHikerDashboard)
		r.Get("/bookings/new", a.handleBookingNewForm)
		r.Post("/bookings", a.handleBookingCreate)
		r.Post("/bookings/{code}/cancel", a.handleBookingCancel)
	})
	r.Group(func(r chi.Router) {
		r.Use(a.requireRole("RANGER", "ADMIN"))
		r.Get("/ranger", a.handleRangerDashboard)
		r.Get("/ranger/sar", a.handleSARPage)
		r.Get("/ranger/partials/sar-board", a.handleSARBoardPartial)
		r.Post("/ranger/bookings/{code}/check-in", a.handleRangerCheckIn)
		r.Post("/ranger/bookings/{code}/checkpoint", a.handleRangerCheckpointLog)
		r.Post("/ranger/bookings/{code}/check-out", a.handleRangerCheckOut)
		r.Post("/ranger/trails/{slug}/weather", a.handleRangerTrailWeather)
	})
	r.Group(func(r chi.Router) {
		r.Use(a.requireRole("ADMIN"))
		r.Get("/admin", a.handleAdminDashboard)
		r.Post("/admin/trails", a.handleAdminCreateTrail)
		r.Post("/admin/trails/{slug}", a.handleAdminUpdateTrail)
		r.Post("/admin/trails/{slug}/status", a.handleAdminToggleTrailStatus)
		r.Post("/admin/trails/{slug}/checkpoints", a.handleAdminAddCheckpoint)
		r.Post("/admin/trails/{slug}/checkpoints/{id}", a.handleAdminUpdateCheckpoint)
		r.Post("/admin/quotas", a.handleAdminUpsertQuotas)
		r.Get("/admin/reports", a.handleAdminReports)
		r.Get("/admin/health", a.handleAdminHealth)
		r.Get("/admin/partials/health", a.handleAdminHealthPartial)
	})

	return r
}

func (a *App) nodeHeaderMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-GunungKu-Node", a.nodeName)
		next.ServeHTTP(w, r)
	})
}

func (a *App) optionalAuthMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(auth.CookieName)
		if err == nil && cookie.Value != "" {
			if claims, verifyErr := auth.Verify(a.jwtSecret, cookie.Value, a.now()); verifyErr == nil {
				ctx := context.WithValue(r.Context(), claimsContextKey, claims)
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	})
}

func (a *App) requireRole(allowedRoles ...string) func(http.Handler) http.Handler {
	allowed := make(map[string]struct{}, len(allowedRoles))
	for _, role := range allowedRoles {
		allowed[role] = struct{}{}
	}
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			claims := claimsFromContext(r.Context())
			if claims == nil {
				nextTarget := r.URL.RequestURI()
				http.Redirect(w, r, "/login?next="+url.QueryEscape(nextTarget), http.StatusSeeOther)
				return
			}
			if _, ok := allowed[claims.Role]; !ok {
				a.renderError(w, r, http.StatusForbidden, "Akses Ditolak", "Peran akun Anda tidak memiliki izin untuk membuka halaman ini.")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func claimsFromContext(ctx context.Context) *auth.Claims {
	claims, _ := ctx.Value(claimsContextKey).(*auth.Claims)
	return claims
}

func (a *App) measureDB(ctx context.Context) nodeTelemetry {
	latency, pingErr := db.PingLatency(ctx, a.db)
	ms := math.Round(float64(latency.Microseconds())/10.0) / 100.0
	return nodeTelemetry{
		NodeName:    a.nodeName,
		DBHealthy:   pingErr == nil,
		DBLatencyMS: ms,
	}
}

func (a *App) newBaseViewData(r *http.Request, title string) baseViewData {
	path := r.URL.Path
	isOperate := strings.HasPrefix(path, "/ranger") || strings.HasPrefix(path, "/admin")
	return baseViewData{
		nodeTelemetry:    a.measureDB(r.Context()),
		Title:            title,
		User:             claimsFromContext(r.Context()),
		CurrentPath:      path,
		IsOperateSurface: isOperate,
	}
}

func (a *App) renderPartial(w http.ResponseWriter, tmplName, blockName string, data any) {
	tmpl, ok := a.templates[tmplName]
	if !ok {
		http.Error(w, "template tidak ditemukan", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, blockName, data); err != nil {
		http.Error(w, "gagal merender komponen", http.StatusInternalServerError)
	}
}

func (a *App) render(w http.ResponseWriter, status int, page string, data any) {
	tmpl, ok := a.templates[page]
	if !ok {
		http.Error(w, "template tidak ditemukan", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := tmpl.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "gagal merender halaman", http.StatusInternalServerError)
	}
}

func (a *App) renderError(w http.ResponseWriter, r *http.Request, status int, heading, message string) {
	data := struct {
		baseViewData
		StatusCode int
		Heading    string
		Message    string
	}{
		baseViewData: a.newBaseViewData(r, heading),
		StatusCode:   status,
		Heading:      heading,
		Message:      message,
	}
	a.render(w, status, "error.html", data)
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	tel := a.measureDB(r.Context())
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if !tel.DBHealthy {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "degraded",
			"node":   tel.NodeName,
		})
		return
	}

	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":        "ok",
		"node":          tel.NodeName,
		"db_latency_ms": tel.DBLatencyMS,
	})
}

func formatIDR(amount int) string {
	neg := amount < 0
	if neg {
		amount = -amount
	}
	raw := fmt.Sprintf("%d", amount)
	if len(raw) <= 3 {
		if neg {
			return "-" + raw
		}
		return raw
	}
	var out []byte
	rem := len(raw) % 3
	if rem > 0 {
		out = append(out, raw[:rem]...)
	}
	for i := rem; i < len(raw); i += 3 {
		if len(out) > 0 {
			out = append(out, '.')
		}
		out = append(out, raw[i:i+3]...)
	}
	if neg {
		return "-" + string(out)
	}
	return string(out)
}
