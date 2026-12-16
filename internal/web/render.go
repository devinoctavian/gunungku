package web

import (
	"context"
	"embed"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"strings"

	"github.com/devinoctavian/gunungku/internal/auth"
	"github.com/devinoctavian/gunungku/internal/db"
)

//go:embed all:templates
var templatesFS embed.FS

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

func parseTemplates() (map[string]*template.Template, error) {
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
	return parsed, nil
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
