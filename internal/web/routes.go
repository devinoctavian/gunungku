package web

import (
	"encoding/json"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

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
