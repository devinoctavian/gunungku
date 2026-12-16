package web

import (
	"context"
	"database/sql"
	"html/template"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/qr"
	"github.com/go-chi/chi/v5"
)

type quotaDateHeader struct {
	ISODate    string
	ShortLabel string
}

type quotaCell struct {
	DateISO   string
	Remaining int
	Max       int
	HasRow    bool
}

type trailQuotaRow struct {
	trailSummary
	NextAvailableDate string
	TotalRemaining    int
	Cells             []quotaCell
}

type quotaBoardViewData struct {
	SelectedTrail string
	SelectedDays  int
	AllTrails     []trailSummary
	Dates         []quotaDateHeader
	Rows          []trailQuotaRow
}

type homePublicViewData struct {
	baseViewData
	NowFormatted string
	LookupError  string
	Board        quotaBoardViewData
}

type simaksiMemberView struct {
	FullName       string
	IdentityNumber string
	Phone          string
	IsLeader       bool
}

type simaksiCheckpointView struct {
	CheckpointName string
	RecordedAt     string
	Note           string
}

type checkpointOption struct {
	ID        int64
	TrailName string
	Name      string
}

type simaksiViewData struct {
	baseViewData
	BookingCode         string
	Status              string
	RetributionTotal    int
	RetributionState    string
	TrailName           string
	TrailSlug           string
	TrailStatus         string
	ExitTrailName       string
	ClimbDate           string
	ClimbDateISO        string
	TodayWIBISO         string
	ExitDate            string
	ExpectedReturnAt    string
	IsOverdue           bool
	EvacuationAlert     bool
	CheckInDateMismatch bool
	MemberCount         int
	EmergencyName       string
	EmergencyPhone      string
	CanViewFullPII      bool
	CanCancel           bool
	IsRangerView        bool
	QRSVG               template.HTML
	Members             []simaksiMemberView
	LatestCheckpoint    *simaksiCheckpointView
	CheckpointLogs      []simaksiCheckpointView
	Checkpoints         []checkpointOption
	AllTrails           []trailSummary
}

func (a *App) handleHome(w http.ResponseWriter, r *http.Request) {
	base := a.newBaseViewData(r, "Status Jalur & Kuota Harian")
	trailFilter := strings.TrimSpace(r.URL.Query().Get("trail"))
	days := parseQuotaDays(r.URL.Query().Get("days"))

	board, err := a.loadQuotaBoardData(r.Context(), trailFilter, days)
	if err != nil {
		board = quotaBoardViewData{SelectedTrail: trailFilter, SelectedDays: days}
	}

	var lookupErr string
	if r.URL.Query().Get("lookup_error") == "empty" {
		lookupErr = "Masukkan kode booking e-Simaksi terlebih dahulu (contoh: GNK-DEMO-ACTIVE01)."
	}

	a.render(w, http.StatusOK, "home.html", homePublicViewData{
		baseViewData: base,
		NowFormatted: a.now().In(config.WIBLocation()).Format("02 Jan 2006 15:04 WIB"),
		LookupError:  lookupErr,
		Board:        board,
	})
}

func (a *App) handleQuotasPartial(w http.ResponseWriter, r *http.Request) {
	trailFilter := strings.TrimSpace(r.URL.Query().Get("trail"))
	days := parseQuotaDays(r.URL.Query().Get("days"))

	board, err := a.loadQuotaBoardData(r.Context(), trailFilter, days)
	if err != nil {
		http.Error(w, "gagal memuat kuota harian", http.StatusInternalServerError)
		return
	}

	pushURL := "/"
	if r.URL.RawQuery != "" {
		pushURL = "/?" + r.URL.RawQuery
	}
	w.Header().Set("HX-Push-Url", pushURL)
	a.renderPartial(w, "quota_board.html", "quota_board", board)
}

func (a *App) handleSimaksiLookup(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(r.URL.Query().Get("code")))
	if code == "" {
		http.Redirect(w, r, "/?lookup_error=empty#lookup-simaksi", http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/simaksi/"+code, http.StatusSeeOther)
}

func (a *App) handleSimaksiDetail(w http.ResponseWriter, r *http.Request) {
	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	if code == "" {
		a.renderError(w, r, http.StatusNotFound, "e-Simaksi Tidak Ditemukan", "Kode booking e-Simaksi tidak valid.")
		return
	}

	var (
		bookingID        int64
		ownerUserID      int64
		trailID          int64
		climbDate        time.Time
		exitDate         time.Time
		memberCount      int
		retributionTotal int
		retributionState string
		status           string
		emergencyName    string
		emergencyPhone   string
		expectedReturnAt time.Time
		trailName        string
		trailSlug        string
		trailStatus      string
		exitTrailName    sql.NullString
	)

	err := a.db.QueryRowContext(r.Context(), `
		SELECT b.id, b.user_id, b.trail_id, b.climb_date, b.exit_date,
		       b.member_count, b.retribution_total_idr, b.retribution_status, b.status,
		       b.emergency_contact_name, b.emergency_contact_phone, b.expected_return_at,
		       t.name, t.slug, t.status, et.name
		FROM bookings b
		JOIN trails t ON t.id = b.trail_id
		LEFT JOIN trails et ON et.id = b.exit_trail_id
		WHERE b.booking_code = ?`,
		code,
	).Scan(
		&bookingID, &ownerUserID, &trailID, &climbDate, &exitDate,
		&memberCount, &retributionTotal, &retributionState, &status,
		&emergencyName, &emergencyPhone, &expectedReturnAt,
		&trailName, &trailSlug, &trailStatus, &exitTrailName,
	)
	if err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "e-Simaksi Tidak Ditemukan", "Kode booking "+code+" tidak terdaftar di sistem GunungKu.")
		return
	}
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memuat data e-Simaksi.")
		return
	}

	claims := claimsFromContext(r.Context())
	canViewFullPII := claims != nil && (claims.Role == "ADMIN" || claims.Role == "RANGER" || claims.UserID == ownerUserID)
	canCancel := status == "CONFIRMED" && claims != nil && (claims.Role == "ADMIN" || claims.UserID == ownerUserID)
	isRangerView := claims != nil && (claims.Role == "RANGER" || claims.Role == "ADMIN")

	memberRows, err := a.db.QueryContext(r.Context(), `
		SELECT full_name, identity_number, phone, is_leader
		FROM booking_members
		WHERE booking_id = ?
		ORDER BY is_leader DESC, id ASC`,
		bookingID,
	)
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memuat daftar pendaki.")
		return
	}
	defer memberRows.Close()

	var members []simaksiMemberView
	for memberRows.Next() {
		var m simaksiMemberView
		if scanErr := memberRows.Scan(&m.FullName, &m.IdentityNumber, &m.Phone, &m.IsLeader); scanErr == nil {
			if !canViewFullPII {
				m.IdentityNumber = maskTail(m.IdentityNumber)
				m.Phone = maskTail(m.Phone)
			}
			members = append(members, m)
		}
	}

	var latestCP *simaksiCheckpointView
	var cpLogs []simaksiCheckpointView
	cpRows, cpQueryErr := a.db.QueryContext(r.Context(), `
		SELECT c.name, cl.note, cl.recorded_at
		FROM checkpoint_logs cl
		JOIN checkpoints c ON c.id = cl.checkpoint_id
		WHERE cl.booking_id = ?
		ORDER BY cl.recorded_at DESC, cl.id DESC`,
		bookingID,
	)
	if cpQueryErr == nil {
		defer cpRows.Close()
		for cpRows.Next() {
			var cpName, cpNote string
			var cpTime time.Time
			if scanErr := cpRows.Scan(&cpName, &cpNote, &cpTime); scanErr == nil {
				item := simaksiCheckpointView{
					CheckpointName: cpName,
					RecordedAt:     cpTime.In(config.WIBLocation()).Format("02 Jan 2006 15:04 WIB"),
					Note:           cpNote,
				}
				cpLogs = append(cpLogs, item)
			}
		}
		if len(cpLogs) > 0 {
			first := cpLogs[0]
			latestCP = &first
		}
	}

	var cpOptions []checkpointOption
	var allTrails []trailSummary
	if isRangerView {
		allTrails = a.loadAllTrails(r)
		optRows, optErr := a.db.QueryContext(r.Context(), `
			SELECT c.id, t.name, c.name
			FROM checkpoints c
			JOIN trails t ON t.id = c.trail_id
			ORDER BY (t.id = ?) DESC, t.id ASC, c.sequence_order ASC`,
			trailID,
		)
		if optErr == nil {
			defer optRows.Close()
			for optRows.Next() {
				var opt checkpointOption
				if scanErr := optRows.Scan(&opt.ID, &opt.TrailName, &opt.Name); scanErr == nil {
					cpOptions = append(cpOptions, opt)
				}
			}
		}
	}

	scheme := "http"
	if isHTTPSRequest(r) {
		scheme = "https"
	}
	verifyURL := "/simaksi/" + code
	if r.Host != "" {
		verifyURL = scheme + "://" + r.Host + "/simaksi/" + code
	}
	qrSVG, err := qr.RenderSVG(verifyURL, "QR verifikasi e-Simaksi "+code)
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gagal Membuat QR", "Tidak dapat merender kode QR e-Simaksi.")
		return
	}

	if !canViewFullPII {
		emergencyPhone = maskTail(emergencyPhone)
	}

	loc := config.WIBLocation()
	wibNow := a.now().In(loc)
	todayWIBISO := wibNow.Format("2006-01-02")
	climbDateISO := climbDate.Format("2006-01-02")
	expectedWIB := expectedReturnAt.In(loc)
	isOverdue := status == "CLIMBING" && expectedWIB.Before(wibNow)
	evacuationAlert := status == "CLIMBING" && trailStatus == "CLOSED"
	checkInDateMismatch := status == "CONFIRMED" && climbDateISO != todayWIBISO

	resolvedExitTrail := trailName
	if exitTrailName.Valid && exitTrailName.String != "" {
		resolvedExitTrail = exitTrailName.String
	}

	a.render(w, http.StatusOK, "simaksi.html", simaksiViewData{
		baseViewData:        a.newBaseViewData(r, "e-Simaksi "+code),
		BookingCode:         code,
		Status:              status,
		RetributionTotal:    retributionTotal,
		RetributionState:    retributionState,
		TrailName:           trailName,
		TrailSlug:           trailSlug,
		TrailStatus:         trailStatus,
		ExitTrailName:       resolvedExitTrail,
		ClimbDate:           climbDate.Format("02 Jan 2006"),
		ClimbDateISO:        climbDateISO,
		TodayWIBISO:         todayWIBISO,
		ExitDate:            exitDate.Format("02 Jan 2006"),
		ExpectedReturnAt:    expectedWIB.Format("02 Jan 2006 15:04 WIB"),
		IsOverdue:           isOverdue,
		EvacuationAlert:     evacuationAlert,
		CheckInDateMismatch: checkInDateMismatch,
		MemberCount:         memberCount,
		EmergencyName:       emergencyName,
		EmergencyPhone:      emergencyPhone,
		CanViewFullPII:      canViewFullPII,
		CanCancel:           canCancel,
		IsRangerView:        isRangerView,
		QRSVG:               qrSVG,
		Members:             members,
		LatestCheckpoint:    latestCP,
		CheckpointLogs:      cpLogs,
		Checkpoints:         cpOptions,
		AllTrails:           allTrails,
	})
}

func (a *App) loadQuotaBoardData(ctx context.Context, trailSlug string, days int) (quotaBoardViewData, error) {
	loc := config.WIBLocation()
	wibNow := a.now().In(loc)
	today := time.Date(wibNow.Year(), wibNow.Month(), wibNow.Day(), 0, 0, 0, 0, loc)

	dates := make([]quotaDateHeader, 0, days)
	for i := 0; i < days; i++ {
		d := today.AddDate(0, 0, i)
		dates = append(dates, quotaDateHeader{
			ISODate:    d.Format("2006-01-02"),
			ShortLabel: d.Format("02 Jan"),
		})
	}

	rows, err := a.db.QueryContext(ctx,
		`SELECT id, name, slug, elevation_m, daily_tariff_idr, status, weather_condition, weather_note
		 FROM trails
		 ORDER BY id ASC`,
	)
	if err != nil {
		return quotaBoardViewData{}, err
	}
	defer rows.Close()

	type trailWithID struct {
		id int64
		trailSummary
	}
	var all []trailWithID
	var allSummary []trailSummary
	for rows.Next() {
		var item trailWithID
		if scanErr := rows.Scan(&item.id, &item.Name, &item.Slug, &item.ElevationM, &item.DailyTariffIDR, &item.Status, &item.WeatherCondition, &item.WeatherNote); scanErr == nil {
			all = append(all, item)
			allSummary = append(allSummary, item.trailSummary)
		}
	}

	startDate := dates[0].ISODate
	endDate := dates[len(dates)-1].ISODate
	qRows, err := a.db.QueryContext(ctx,
		`SELECT trail_id, DATE_FORMAT(quota_date, '%Y-%m-%d'), max_quota, remaining_quota
		 FROM daily_quotas
		 WHERE quota_date BETWEEN ? AND ?`,
		startDate, endDate,
	)
	if err != nil {
		return quotaBoardViewData{}, err
	}
	defer qRows.Close()

	type qKey struct {
		trailID int64
		dateISO string
	}
	type qVal struct {
		max       int
		remaining int
	}
	quotaMap := make(map[qKey]qVal)
	for qRows.Next() {
		var tid int64
		var dISO string
		var maxQ, remQ int
		if scanErr := qRows.Scan(&tid, &dISO, &maxQ, &remQ); scanErr == nil {
			quotaMap[qKey{trailID: tid, dateISO: dISO}] = qVal{max: maxQ, remaining: remQ}
		}
	}

	var boardRows []trailQuotaRow
	for _, tr := range all {
		if trailSlug != "" && tr.Slug != trailSlug {
			continue
		}
		cells := make([]quotaCell, 0, len(dates))
		nextDate := ""
		totalRem := 0
		for _, dh := range dates {
			val, exists := quotaMap[qKey{trailID: tr.id, dateISO: dh.ISODate}]
			if tr.Status == "OPEN" && exists && val.remaining > 0 {
				if nextDate == "" {
					nextDate = dh.ISODate
				}
				totalRem += val.remaining
			}
			cells = append(cells, quotaCell{
				DateISO:   dh.ISODate,
				Remaining: val.remaining,
				Max:       val.max,
				HasRow:    exists,
			})
		}
		boardRows = append(boardRows, trailQuotaRow{
			trailSummary:      tr.trailSummary,
			NextAvailableDate: nextDate,
			TotalRemaining:    totalRem,
			Cells:             cells,
		})
	}

	return quotaBoardViewData{
		SelectedTrail: trailSlug,
		SelectedDays:  days,
		AllTrails:     allSummary,
		Dates:         dates,
		Rows:          boardRows,
	}, nil
}

func parseQuotaDays(raw string) int {
	n, err := strconv.Atoi(strings.TrimSpace(raw))
	if err == nil && n == 7 {
		return 7
	}
	return 14
}

func maskTail(val string) string {
	trimmed := strings.TrimSpace(val)
	if len(trimmed) <= 4 {
		return "••••"
	}
	return "••••" + trimmed[len(trimmed)-4:]
}
