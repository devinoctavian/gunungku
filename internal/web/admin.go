package web

import (
	"database/sql"
	"encoding/json"
	"html/template"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/go-chi/chi/v5"
)

var trailSlugPattern = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)

type adminCheckpointView struct {
	ID            int64
	Name          string
	SequenceOrder int
	ElevationM    int
	IsBasecamp    bool
}

type adminTrailView struct {
	ID int64
	trailSummary
	Description string
	Checkpoints []adminCheckpointView
}

type adminBookingRow struct {
	BookingCode      string
	TrailName        string
	ClimbDate        string
	MemberCount      int
	RetributionTotal int
	RetributionState string
}

type adminDashboardViewData struct {
	baseViewData
	TodayISO          string
	SavedBanner       string
	Trails            []adminTrailView
	ConfirmedBookings []adminBookingRow
}

type adminReportTrailRow struct {
	TrailName    string
	BookingCount int
	HikerCount   int
	PaidIDR      int
	UnpaidIDR    int
}

type adminReportsViewData struct {
	baseViewData
	TotalBookings  int
	TotalHikers    int
	TotalPaidIDR   int
	TotalUnpaidIDR int
	Rows           []adminReportTrailRow
	ChartDataJSON  template.JS
}

type adminHealthData struct {
	nodeTelemetry
	DBVersion      string
	CheckedAtWIB   string
	MaxOpenConns   int
	OpenConns      int
	InUse          int
	Idle           int
	WaitCount      int64
	WaitDurationMS int64
	MaxIdleClosed  int64
	MaxLifeClosed  int64
}

type adminHealthPageData struct {
	baseViewData
	Health adminHealthData
}

func (a *App) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	loc := config.WIBLocation()
	todayISO := a.now().In(loc).Format("2006-01-02")

	trails := a.loadAdminTrails(r)

	var confirmed []adminBookingRow
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT b.booking_code, t.name, DATE_FORMAT(b.climb_date, '%Y-%m-%d'), b.member_count,
		       b.retribution_total_idr, b.retribution_status
		FROM bookings b
		JOIN trails t ON t.id = b.trail_id
		WHERE b.status = 'CONFIRMED'
		ORDER BY b.climb_date ASC, b.id DESC
		LIMIT 30`,
	)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var b adminBookingRow
			if scanErr := rows.Scan(&b.BookingCode, &b.TrailName, &b.ClimbDate, &b.MemberCount, &b.RetributionTotal, &b.RetributionState); scanErr == nil {
				confirmed = append(confirmed, b)
			}
		}
	}

	savedBanner := ""
	switch r.URL.Query().Get("saved") {
	case "trail":
		savedBanner = "Data master Trail berhasil disimpan."
	case "status":
		savedBanner = "Status operasional Trail (OPEN/CLOSED) berhasil diperbarui."
	case "checkpoint":
		savedBanner = "Checkpoint baru berhasil ditambahkan ke Trail."
	case "quota":
		savedBanner = "Kapasitas Daily Quota berhasil diperbarui dengan mempertahankan kursi terpesan."
	}

	a.render(w, http.StatusOK, "admin_dashboard.html", adminDashboardViewData{
		baseViewData:      a.newBaseViewData(r, "Admin Balai"),
		TodayISO:          todayISO,
		SavedBanner:       savedBanner,
		Trails:            trails,
		ConfirmedBookings: confirmed,
	})
}

func (a *App) handleAdminCreateTrail(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir tambah Trail tidak dapat dibaca.")
		return
	}
	slug := strings.ToLower(strings.TrimSpace(r.FormValue("slug")))
	name := strings.TrimSpace(r.FormValue("name"))
	elev, err1 := strconv.Atoi(strings.TrimSpace(r.FormValue("elevation_m")))
	tariff, err2 := strconv.Atoi(strings.TrimSpace(r.FormValue("daily_tariff_idr")))
	desc := strings.TrimSpace(r.FormValue("description"))

	if !trailSlugPattern.MatchString(slug) || name == "" || err1 != nil || elev <= 0 || err2 != nil || tariff <= 0 {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Data Trail Tidak Valid", "Pastikan slug (huruf kecil/angka/tanda hubung), nama, elevasi, dan tarif harian valid.")
		return
	}

	var existing int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", slug).Scan(&existing); err == nil {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Slug Sudah Terpakai", "Trail dengan slug "+slug+" sudah terdaftar.")
		return
	}

	if _, err := a.db.ExecContext(r.Context(),
		`INSERT INTO trails (slug, name, elevation_m, daily_tariff_idr, status, weather_condition, weather_note, description)
		 VALUES (?, ?, ?, ?, 'OPEN', 'CERAH', 'Jalur baru siap didaki.', ?)`,
		slug, name, elev, tariff, desc,
	); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gagal Menyimpan Trail", "Tidak dapat menambahkan Trail baru.")
		return
	}

	http.Redirect(w, r, "/admin?saved=trail", http.StatusSeeOther)
}

func (a *App) handleAdminUpdateTrail(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir ubah Trail tidak dapat dibaca.")
		return
	}
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	name := strings.TrimSpace(r.FormValue("name"))
	elev, err1 := strconv.Atoi(strings.TrimSpace(r.FormValue("elevation_m")))
	tariff, err2 := strconv.Atoi(strings.TrimSpace(r.FormValue("daily_tariff_idr")))
	desc := strings.TrimSpace(r.FormValue("description"))

	if name == "" || err1 != nil || elev <= 0 || err2 != nil || tariff <= 0 {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Data Trail Tidak Valid", "Nama, elevasi, dan tarif harian wajib bernilai positif.")
		return
	}

	var id int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", slug).Scan(&id); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Trail Tidak Ditemukan", "Trail "+slug+" tidak terdaftar.")
		return
	}

	if _, err := a.db.ExecContext(r.Context(),
		"UPDATE trails SET name = ?, elevation_m = ?, daily_tariff_idr = ?, description = ? WHERE id = ?",
		name, elev, tariff, desc, id,
	); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gagal Memperbarui Trail", "Tidak dapat memperbarui data Trail.")
		return
	}

	http.Redirect(w, r, "/admin?saved=trail", http.StatusSeeOther)
}

func (a *App) handleAdminToggleTrailStatus(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Permintaan ubah status jalur tidak valid.")
		return
	}
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	status := strings.ToUpper(strings.TrimSpace(r.FormValue("status")))
	if status != "OPEN" && status != "CLOSED" {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Status Tidak Valid", "Status Trail harus OPEN atau CLOSED.")
		return
	}

	var id int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", slug).Scan(&id); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Trail Tidak Ditemukan", "Trail "+slug+" tidak terdaftar.")
		return
	}

	if _, err := a.db.ExecContext(r.Context(), "UPDATE trails SET status = ? WHERE id = ?", status, id); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gagal Mengubah Status", "Tidak dapat mengubah status Trail.")
		return
	}
	http.Redirect(w, r, "/admin?saved=status", http.StatusSeeOther)
}

func (a *App) handleAdminAddCheckpoint(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir tambah Checkpoint tidak valid.")
		return
	}
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	name := strings.TrimSpace(r.FormValue("name"))
	seqOrder, err1 := strconv.Atoi(strings.TrimSpace(r.FormValue("sequence_order")))
	elev, err2 := strconv.Atoi(strings.TrimSpace(r.FormValue("elevation_m")))
	bcRaw := strings.ToLower(strings.TrimSpace(r.FormValue("is_basecamp")))
	isBasecamp := bcRaw == "1" || bcRaw == "true" || bcRaw == "on"

	if name == "" || err1 != nil || seqOrder <= 0 || err2 != nil || elev <= 0 {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Data Checkpoint Tidak Valid", "Nama, nomor urut positif, dan elevasi positif wajib diisi.")
		return
	}

	var trailID int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", slug).Scan(&trailID); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Trail Tidak Ditemukan", "Trail "+slug+" tidak terdaftar.")
		return
	}

	if _, err := a.db.ExecContext(r.Context(),
		`INSERT INTO checkpoints (trail_id, name, sequence_order, elevation_m, is_basecamp)
		 VALUES (?, ?, ?, ?, ?)`,
		trailID, name, seqOrder, elev, isBasecamp,
	); err != nil {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Gagal Menambah Checkpoint", "Pastikan nomor urut checkpoint belum digunakan pada jalur ini.")
		return
	}

	http.Redirect(w, r, "/admin?saved=checkpoint", http.StatusSeeOther)
}

func (a *App) handleAdminUpdateCheckpoint(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir ubah Checkpoint tidak valid.")
		return
	}
	slug := strings.TrimSpace(chi.URLParam(r, "slug"))
	cpID, errID := strconv.ParseInt(strings.TrimSpace(chi.URLParam(r, "id")), 10, 64)
	name := strings.TrimSpace(r.FormValue("name"))
	seqOrder, err1 := strconv.Atoi(strings.TrimSpace(r.FormValue("sequence_order")))
	elev, err2 := strconv.Atoi(strings.TrimSpace(r.FormValue("elevation_m")))
	bcRaw := strings.ToLower(strings.TrimSpace(r.FormValue("is_basecamp")))
	isBasecamp := bcRaw == "1" || bcRaw == "true" || bcRaw == "on"

	if errID != nil || cpID <= 0 || name == "" || err1 != nil || seqOrder <= 0 || err2 != nil || elev <= 0 {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Data Checkpoint Tidak Valid", "Nama, nomor urut positif, dan elevasi positif wajib diisi.")
		return
	}

	var trailID int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", slug).Scan(&trailID); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Trail Tidak Ditemukan", "Trail "+slug+" tidak terdaftar.")
		return
	}

	var existingID int64
	if err := a.db.QueryRowContext(r.Context(),
		"SELECT id FROM checkpoints WHERE id = ? AND trail_id = ?",
		cpID, trailID,
	).Scan(&existingID); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Checkpoint Tidak Ditemukan", "Checkpoint tidak ditemukan pada jalur ini.")
		return
	}

	if _, err := a.db.ExecContext(r.Context(),
		`UPDATE checkpoints
		 SET name = ?, sequence_order = ?, elevation_m = ?, is_basecamp = ?
		 WHERE id = ? AND trail_id = ?`,
		name, seqOrder, elev, isBasecamp, cpID, trailID,
	); err != nil {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Gagal Memperbarui Checkpoint", "Pastikan nomor urut tidak bentrok dengan checkpoint lain di jalur ini.")
		return
	}

	http.Redirect(w, r, "/admin?saved=checkpoint", http.StatusSeeOther)
}

func (a *App) handleAdminUpsertQuotas(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.renderError(w, r, http.StatusBadRequest, "Input Tidak Valid", "Formulir kuota harian tidak valid.")
		return
	}

	trailSlug := strings.TrimSpace(r.FormValue("trail_slug"))
	startStr := strings.TrimSpace(r.FormValue("start_date"))
	endStr := strings.TrimSpace(r.FormValue("end_date"))
	maxQuota, errMax := strconv.Atoi(strings.TrimSpace(r.FormValue("max_quota")))

	loc := config.WIBLocation()
	startDate, errS := time.ParseInLocation("2006-01-02", startStr, loc)
	endDate, errE := time.ParseInLocation("2006-01-02", endStr, loc)
	if trailSlug == "" || errS != nil || errE != nil || endDate.Before(startDate) || errMax != nil || maxQuota < 0 {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Parameter Kuota Tidak Valid", "Periksa jalur, rentang tanggal, dan kapasitas maksimal (>= 0).")
		return
	}
	days := int(endDate.Sub(startDate).Hours()/24) + 1
	if days > 60 {
		a.renderError(w, r, http.StatusUnprocessableEntity, "Rentang Terlalu Panjang", "Pembaruan kuota massal dibatasi maksimal 60 hari per proses.")
		return
	}

	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memulai transaksi pembaruan kuota.")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var trailID int64
	if err := tx.QueryRowContext(r.Context(), "SELECT id FROM trails WHERE slug = ?", trailSlug).Scan(&trailID); err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Trail Tidak Ditemukan", "Trail "+trailSlug+" tidak terdaftar.")
		return
	} else if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memeriksa data jalur.")
		return
	}

	for d := 0; d < days; d++ {
		qDate := startDate.AddDate(0, 0, d).Format("2006-01-02")
		var qID int64
		var oldMax, oldRem int
		qErr := tx.QueryRowContext(r.Context(),
			"SELECT id, max_quota, remaining_quota FROM daily_quotas WHERE trail_id = ? AND quota_date = ? FOR UPDATE",
			trailID, qDate,
		).Scan(&qID, &oldMax, &oldRem)
		if qErr == sql.ErrNoRows {
			if _, err := tx.ExecContext(r.Context(),
				"INSERT INTO daily_quotas (trail_id, quota_date, max_quota, remaining_quota) VALUES (?, ?, ?, ?)",
				trailID, qDate, maxQuota, maxQuota,
			); err != nil {
				a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal membuat kuota tanggal "+qDate+".")
				return
			}
			continue
		}
		if qErr != nil {
			a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal mengunci kuota tanggal "+qDate+".")
			return
		}

		booked := oldMax - oldRem
		if booked < 0 {
			booked = 0
		}
		newRem := maxQuota - booked
		if newRem < 0 {
			newRem = 0
		}
		if _, err := tx.ExecContext(r.Context(),
			"UPDATE daily_quotas SET max_quota = ?, remaining_quota = ? WHERE id = ?",
			maxQuota, newRem, qID,
		); err != nil {
			a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memperbarui kuota tanggal "+qDate+".")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal menyimpan perubahan kuota.")
		return
	}

	http.Redirect(w, r, "/admin?saved=quota", http.StatusSeeOther)
}

func (a *App) handleAdminReports(w http.ResponseWriter, r *http.Request) {
	loc := config.WIBLocation()
	wibNow := a.now().In(loc)
	today := time.Date(wibNow.Year(), wibNow.Month(), wibNow.Day(), 0, 0, 0, 0, loc)

	startWindow := today.AddDate(0, 0, -2)
	dates := make([]string, 0, 14)
	dateIdx := make(map[string]int, 14)
	for i := 0; i < 14; i++ {
		iso := startWindow.AddDate(0, 0, i).Format("2006-01-02")
		dateIdx[iso] = i
		dates = append(dates, iso)
	}

	trails := a.loadAdminTrails(r)
	trailNames := make([]string, 0, len(trails))
	trailIdx := make(map[int64]int, len(trails))
	for i, t := range trails {
		trailIdx[t.ID] = i
		trailNames = append(trailNames, t.Name)
	}

	visitSeries := make([][]int, len(trails))
	for i := range trails {
		visitSeries[i] = make([]int, 14)
	}

	vRows, err := a.db.QueryContext(r.Context(), `
		SELECT trail_id, DATE_FORMAT(climb_date, '%Y-%m-%d'), COALESCE(SUM(member_count), 0)
		FROM bookings
		WHERE status IN ('CONFIRMED', 'CLIMBING', 'COMPLETED')
		  AND climb_date BETWEEN ? AND ?
		GROUP BY trail_id, climb_date`,
		dates[0], dates[len(dates)-1],
	)
	if err == nil {
		defer vRows.Close()
		for vRows.Next() {
			var tid int64
			var dISO string
			var cnt int
			if scanErr := vRows.Scan(&tid, &dISO, &cnt); scanErr == nil {
				if ti, okT := trailIdx[tid]; okT {
					if di, okD := dateIdx[dISO]; okD {
						visitSeries[ti][di] = cnt
					}
				}
			}
		}
	}

	summaryRows := make([]adminReportTrailRow, len(trails))
	paidSeries := make([]int, len(trails))
	unpaidSeries := make([]int, len(trails))
	for i, t := range trails {
		summaryRows[i].TrailName = t.Name
	}

	rRows, err := a.db.QueryContext(r.Context(), `
		SELECT trail_id,
		       COUNT(*),
		       COALESCE(SUM(member_count), 0),
		       COALESCE(SUM(CASE WHEN retribution_status = 'PAID' THEN retribution_total_idr ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN retribution_status = 'UNPAID' THEN retribution_total_idr ELSE 0 END), 0)
		FROM bookings
		WHERE status != 'CANCELLED'
		GROUP BY trail_id`,
	)
	var totalBookings, totalHikers, totalPaid, totalUnpaid int
	if err == nil {
		defer rRows.Close()
		for rRows.Next() {
			var tid int64
			var bCnt, hCnt, paid, unpaid int
			if scanErr := rRows.Scan(&tid, &bCnt, &hCnt, &paid, &unpaid); scanErr == nil {
				if ti, ok := trailIdx[tid]; ok {
					summaryRows[ti].BookingCount = bCnt
					summaryRows[ti].HikerCount = hCnt
					summaryRows[ti].PaidIDR = paid
					summaryRows[ti].UnpaidIDR = unpaid
					paidSeries[ti] = paid
					unpaidSeries[ti] = unpaid
				}
				totalBookings += bCnt
				totalHikers += hCnt
				totalPaid += paid
				totalUnpaid += unpaid
			}
		}
	}

	type chartDataset struct {
		Label string `json:"label"`
		Data  []int  `json:"data"`
	}
	visitDatasets := make([]chartDataset, len(trails))
	for i, t := range trails {
		visitDatasets[i] = chartDataset{Label: t.Name, Data: visitSeries[i]}
	}

	payload := map[string]any{
		"dates":         dates,
		"trailNames":    trailNames,
		"visitDatasets": visitDatasets,
		"retribution": map[string]any{
			"paid":   paidSeries,
			"unpaid": unpaidSeries,
		},
	}
	rawJSON, _ := json.Marshal(payload)

	a.render(w, http.StatusOK, "admin_reports.html", adminReportsViewData{
		baseViewData:   a.newBaseViewData(r, "Laporan & PNBP"),
		TotalBookings:  totalBookings,
		TotalHikers:    totalHikers,
		TotalPaidIDR:   totalPaid,
		TotalUnpaidIDR: totalUnpaid,
		Rows:           summaryRows,
		ChartDataJSON:  template.JS(rawJSON),
	})
}

func (a *App) handleAdminHealth(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "admin_health.html", adminHealthPageData{
		baseViewData: a.newBaseViewData(r, "System Health"),
		Health:       a.collectHealthData(r),
	})
}

func (a *App) handleAdminHealthPartial(w http.ResponseWriter, r *http.Request) {
	a.renderPartial(w, "admin_health_panel.html", "admin_health_panel", a.collectHealthData(r))
}

func (a *App) collectHealthData(r *http.Request) adminHealthData {
	tel := a.measureDB(r.Context())
	var dbVersion string
	if tel.DBHealthy {
		_ = a.db.QueryRowContext(r.Context(), "SELECT VERSION()").Scan(&dbVersion)
	}
	if dbVersion == "" {
		dbVersion = "Tidak terhubung"
	}
	stats := a.db.Stats()

	return adminHealthData{
		nodeTelemetry:  tel,
		DBVersion:      dbVersion,
		CheckedAtWIB:   a.now().In(config.WIBLocation()).Format("02 Jan 2006 15:04:05 WIB"),
		MaxOpenConns:   stats.MaxOpenConnections,
		OpenConns:      stats.OpenConnections,
		InUse:          stats.InUse,
		Idle:           stats.Idle,
		WaitCount:      stats.WaitCount,
		WaitDurationMS: stats.WaitDuration.Milliseconds(),
		MaxIdleClosed:  stats.MaxIdleClosed,
		MaxLifeClosed:  stats.MaxLifetimeClosed,
	}
}

func (a *App) loadAdminTrails(r *http.Request) []adminTrailView {
	rows, err := a.db.QueryContext(r.Context(),
		`SELECT id, name, slug, elevation_m, daily_tariff_idr, status, weather_condition, weather_note, description
		 FROM trails
		 ORDER BY id ASC`,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()

	var trails []adminTrailView
	idxByID := make(map[int64]int)
	for rows.Next() {
		var t adminTrailView
		if scanErr := rows.Scan(&t.ID, &t.Name, &t.Slug, &t.ElevationM, &t.DailyTariffIDR, &t.Status, &t.WeatherCondition, &t.WeatherNote, &t.Description); scanErr == nil {
			idxByID[t.ID] = len(trails)
			trails = append(trails, t)
		}
	}

	cpRows, err := a.db.QueryContext(r.Context(),
		`SELECT id, trail_id, name, sequence_order, elevation_m, is_basecamp
		 FROM checkpoints
		 ORDER BY trail_id ASC, sequence_order ASC`,
	)
	if err == nil {
		defer cpRows.Close()
		for cpRows.Next() {
			var tid int64
			var cp adminCheckpointView
			if scanErr := cpRows.Scan(&cp.ID, &tid, &cp.Name, &cp.SequenceOrder, &cp.ElevationM, &cp.IsBasecamp); scanErr == nil {
				if idx, ok := idxByID[tid]; ok {
					trails[idx].Checkpoints = append(trails[idx].Checkpoints, cp)
				}
			}
		}
	}
	return trails
}
