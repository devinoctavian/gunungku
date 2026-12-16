package web

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/go-chi/chi/v5"
)

type rangerPendingBooking struct {
	BookingCode      string
	TrailName        string
	ClimbDate        string
	MemberCount      int
	RetributionTotal int
	TrailStatus      string
	DateMismatch     bool
}

type rangerDashboardViewData struct {
	baseViewData
	TodayISO        string
	ActiveClimbing  int
	PendingBookings []rangerPendingBooking
	Trails          []trailSummary
	WeatherSaved    string
}

func (a *App) handleRangerDashboard(w http.ResponseWriter, r *http.Request) {
	loc := config.WIBLocation()
	todayISO := a.now().In(loc).Format("2006-01-02")

	var activeClimbing int
	_ = a.db.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM bookings WHERE status = 'CLIMBING'").Scan(&activeClimbing)

	rows, err := a.db.QueryContext(r.Context(), `
		SELECT b.booking_code, t.name, DATE_FORMAT(b.climb_date, '%Y-%m-%d'), b.member_count,
		       b.retribution_total_idr, t.status
		FROM bookings b
		JOIN trails t ON t.id = b.trail_id
		WHERE b.status = 'CONFIRMED'
		ORDER BY b.climb_date ASC, b.id ASC
		LIMIT 25`,
	)
	var pending []rangerPendingBooking
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var p rangerPendingBooking
			if scanErr := rows.Scan(&p.BookingCode, &p.TrailName, &p.ClimbDate, &p.MemberCount, &p.RetributionTotal, &p.TrailStatus); scanErr == nil {
				p.DateMismatch = p.ClimbDate != todayISO
				pending = append(pending, p)
			}
		}
	}

	a.render(w, http.StatusOK, "ranger_dashboard.html", rangerDashboardViewData{
		baseViewData:    a.newBaseViewData(r, "Posko Ranger"),
		TodayISO:        todayISO,
		ActiveClimbing:  activeClimbing,
		PendingBookings: pending,
		Trails:          a.loadAllTrails(r),
		WeatherSaved:    r.URL.Query().Get("weather_saved"),
	})
}

func (a *App) handleRangerCheckIn(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memulai transaksi Check-In.")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var (
		bookingID   int64
		trailID     int64
		status      string
		trailStatus string
	)
	err = tx.QueryRowContext(r.Context(), `
		SELECT b.id, b.trail_id, b.status, t.status
		FROM bookings b
		JOIN trails t ON t.id = b.trail_id
		WHERE b.booking_code = ?
		FOR UPDATE`,
		code,
	).Scan(&bookingID, &trailID, &status, &trailStatus)
	if err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "e-Simaksi Tidak Ditemukan", "Kode booking "+code+" tidak terdaftar.")
		return
	}
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal membaca data booking.")
		return
	}

	if status != "CONFIRMED" {
		a.renderError(w, r, http.StatusConflict, "Check-In Ditolak", "Hanya booking berstatus CONFIRMED yang dapat melakukan Check-In (status saat ini: "+status+").")
		return
	}
	if trailStatus != "OPEN" {
		a.renderError(w, r, http.StatusConflict, "Jalur Ditutup", "Check-In ditolak karena jalur pendakian sedang berstatus CLOSED.")
		return
	}

	nowWIB := a.now().In(config.WIBLocation())
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE bookings
		 SET status = 'CLIMBING', retribution_status = 'PAID', checked_in_at = ?
		 WHERE id = ?`,
		nowWIB, bookingID,
	); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal menyimpan status Check-In.")
		return
	}

	var basecampID int64
	if cpErr := tx.QueryRowContext(r.Context(),
		"SELECT id FROM checkpoints WHERE trail_id = ? ORDER BY is_basecamp DESC, sequence_order ASC LIMIT 1",
		trailID,
	).Scan(&basecampID); cpErr == nil {
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO checkpoint_logs (booking_id, checkpoint_id, recorded_by, note, recorded_at)
			 VALUES (?, ?, ?, ?, ?)`,
			bookingID, basecampID, claims.UserID, "Check-In basecamp & verifikasi retribusi (PAID).", nowWIB,
		); err != nil {
			a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal mencatat log basecamp awal.")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal mengonfirmasi Check-In.")
		return
	}

	redirectAfterRangerAction(w, r, code)
}

func (a *App) handleRangerCheckpointLog(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir checkpoint tidak dapat dibaca.")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	cpID, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("checkpoint_id")), 10, 64)
	if err != nil || cpID <= 0 {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Checkpoint Wajib Dipilih", "Pilih pos checkpoint yang valid.")
		return
	}
	note := strings.TrimSpace(r.FormValue("note"))
	if len(note) > 255 {
		note = note[:255]
	}

	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memulai pencatatan checkpoint.")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var cpExists int64
	if err := tx.QueryRowContext(r.Context(), "SELECT id FROM checkpoints WHERE id = ?", cpID).Scan(&cpExists); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Checkpoint Tidak Ditemukan", "Pos checkpoint yang dipilih tidak terdaftar.")
		return
	} else if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memverifikasi checkpoint.")
		return
	}

	var bookingID int64
	var status string
	err = tx.QueryRowContext(r.Context(),
		"SELECT id, status FROM bookings WHERE booking_code = ? FOR UPDATE",
		code,
	).Scan(&bookingID, &status)
	if err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "e-Simaksi Tidak Ditemukan", "Kode booking "+code+" tidak terdaftar.")
		return
	}
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal membaca data booking.")
		return
	}
	if status != "CLIMBING" {
		a.renderError(w, r, http.StatusConflict, "Aksi Ditolak", "Checkpoint Log hanya dapat dicatat untuk rombongan berstatus CLIMBING (status saat ini: "+status+").")
		return
	}

	nowWIB := a.now().In(config.WIBLocation())
	if _, err := tx.ExecContext(r.Context(),
		`INSERT INTO checkpoint_logs (booking_id, checkpoint_id, recorded_by, note, recorded_at)
		 VALUES (?, ?, ?, ?, ?)`,
		bookingID, cpID, claims.UserID, note, nowWIB,
	); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal menyimpan Checkpoint Log.")
		return
	}

	if err := tx.Commit(); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal mengonfirmasi Checkpoint Log.")
		return
	}

	redirectAfterRangerAction(w, r, code)
}

func (a *App) handleRangerCheckOut(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir Check-Out tidak dapat dibaca.")
		return
	}

	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	exitSlug := strings.TrimSpace(r.FormValue("exit_trail_slug"))

	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memulai proses Check-Out.")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var bookingID, entryTrailID int64
	var status string
	err = tx.QueryRowContext(r.Context(),
		"SELECT id, trail_id, status FROM bookings WHERE booking_code = ? FOR UPDATE",
		code,
	).Scan(&bookingID, &entryTrailID, &status)
	if err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "e-Simaksi Tidak Ditemukan", "Kode booking "+code+" tidak terdaftar.")
		return
	}
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal membaca data booking.")
		return
	}
	if status != "CLIMBING" {
		a.renderError(w, r, http.StatusConflict, "Check-Out Ditolak", "Hanya rombongan berstatus CLIMBING yang dapat melakukan Check-Out (status saat ini: "+status+").")
		return
	}

	exitTrailID := entryTrailID
	if exitSlug != "" {
		if err := tx.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", exitSlug).Scan(&exitTrailID); err == sql.ErrNoRows {
			a.renderError(w, r, http.StatusUnprocessableEntity, "Trail Keluar Tidak Ditemukan", "Jalur keluar "+exitSlug+" tidak terdaftar.")
			return
		} else if err != nil {
			a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memverifikasi jalur keluar.")
			return
		}
	}

	nowWIB := a.now().In(config.WIBLocation())
	if _, err := tx.ExecContext(r.Context(),
		`UPDATE bookings
		 SET status = 'COMPLETED', exit_trail_id = ?, checked_out_at = ?
		 WHERE id = ?`,
		exitTrailID, nowWIB, bookingID,
	); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal menyelesaikan Check-Out.")
		return
	}

	if err := tx.Commit(); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal mengonfirmasi Check-Out.")
		return
	}

	redirectAfterRangerAction(w, r, code)
}

func (a *App) handleRangerTrailWeather(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir pembaruan cuaca tidak valid.")
		return
	}

	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	cond := strings.ToUpper(strings.TrimSpace(r.FormValue("weather_condition")))
	note := strings.TrimSpace(r.FormValue("weather_note"))
	if len(note) > 255 {
		note = note[:255]
	}

	switch cond {
	case "CERAH", "BERKABUT", "HUJAN", "BADAI":
	default:
		a.renderError(w, r, http.StatusUnprocessableEntity, "Kondisi Cuaca Tidak Valid", "Pilih salah satu kondisi cuaca: CERAH, BERKABUT, HUJAN, atau BADAI.")
		return
	}

	var trailID int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", slug).Scan(&trailID); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Trail Tidak Ditemukan", "Jalur "+slug+" tidak terdaftar.")
		return
	} else if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal membaca data jalur.")
		return
	}

	if _, err := a.db.ExecContext(r.Context(),
		"UPDATE trails SET weather_condition = ?, weather_note = ?, updated_at = ? WHERE id = ?",
		cond, note, time.Now().In(config.WIBLocation()), trailID,
	); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memperbarui kondisi cuaca jalur.")
		return
	}

	http.Redirect(w, r, "/ranger?weather_saved="+slug, http.StatusSeeOther)
}

func redirectAfterRangerAction(w http.ResponseWriter, r *http.Request, code string) {
	if next := sanitizeNext(r.FormValue("return_to")); next != "" {
		http.Redirect(w, r, next, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/simaksi/"+code, http.StatusSeeOther)
}
