package web

import (
	"database/sql"
	"embed"
	"encoding/json"
	"fmt"
	"html/template"
	"math"
	"net/http"
	"os"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/db"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

//go:embed templates/*.html
var templatesFS embed.FS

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
	homeTmpl  *template.Template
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

type homeViewData struct {
	Title        string
	NodeName     string
	DBHealthy    bool
	DBLatencyMS  float64
	NowFormatted string
	Trails       []trailSummary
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
	nowFn := cfg.Now
	if nowFn == nil {
		loc := config.WIBLocation()
		nowFn = func() time.Time { return time.Now().In(loc) }
	}

	homeTmpl, err := template.New("layout").Funcs(template.FuncMap{
		"formatIDR": formatIDR,
	}).ParseFS(templatesFS, "templates/layout.html", "templates/home.html")
	if err != nil {
		return nil, fmt.Errorf("parse home templates: %w", err)
	}

	return &App{
		db:        cfg.DB,
		nodeName:  nodeName,
		jwtSecret: cfg.JWTSecret,
		now:       nowFn,
		homeTmpl:  homeTmpl,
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

	r.Get("/health", a.handleHealth)
	r.Get("/", a.handleHome)
	return r
}

func (a *App) nodeHeaderMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-GunungKu-Node", a.nodeName)
		next.ServeHTTP(w, r)
	})
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	latency, err := db.PingLatency(r.Context(), a.db)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	if err != nil {
		w.WriteHeader(http.StatusServiceUnavailable)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status": "degraded",
			"node":   a.nodeName,
		})
		return
	}

	ms := math.Round(float64(latency.Microseconds())/10.0) / 100.0
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status":        "ok",
		"node":          a.nodeName,
		"db_latency_ms": ms,
	})
}

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	latency, pingErr := db.PingLatency(r.Context(), a.db)
	ms := math.Round(float64(latency.Microseconds())/10.0) / 100.0

	var trails []trailSummary
	if pingErr == nil {
		rows, err := a.db.QueryContext(r.Context(),
			`SELECT name, slug, elevation_m, daily_tariff_idr, status, weather_condition, weather_note
			 FROM trails
			 ORDER BY id ASC`,
		)
		if err == nil {
			defer rows.Close()
			for rows.Next() {
				var t trailSummary
				if scanErr := rows.Scan(&t.Name, &t.Slug, &t.ElevationM, &t.DailyTariffIDR, &t.Status, &t.WeatherCondition, &t.WeatherNote); scanErr == nil {
					trails = append(trails, t)
				}
			}
		}
	}

	data := homeViewData{
		Title:        "Status Jalur",
		NodeName:     a.nodeName,
		DBHealthy:    pingErr == nil,
		DBLatencyMS:  ms,
		NowFormatted: a.now().In(config.WIBLocation()).Format("02 Jan 2006 15:04 WIB"),
		Trails:       trails,
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := a.homeTmpl.ExecuteTemplate(w, "layout", data); err != nil {
		http.Error(w, "gagal merender halaman", http.StatusInternalServerError)
	}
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
