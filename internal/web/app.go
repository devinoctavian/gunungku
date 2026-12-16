package web

import (
	"database/sql"
	"fmt"
	"html/template"
	"net/http"
	"os"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
)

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

	parsed, err := parseTemplates()
	if err != nil {
		return nil, err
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
