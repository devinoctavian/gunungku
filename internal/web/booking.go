package web

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/go-chi/chi/v5"
)

type bookingMemberInput struct {
	FullName       string
	IdentityNumber string
	Phone          string
}

type bookingNewViewData struct {
	baseViewData
	Trails            []trailSummary
	SelectedTrailSlug string
	ClimbDate         string
	ExitDate          string
	EmergencyName     string
	EmergencyPhone    string
	LeaderIndex       int
	Members           []bookingMemberInput
	Error             string
}

type hikerBookingRow struct {
	BookingCode      string
	TrailName        string
	ClimbDate        string
	ExitDate         string
	MemberCount      int
	RetributionTotal int
	RetributionState string
	Status           string
	IsOverdue        bool
	CanCancel        bool
}

type hikerDashboardViewData struct {
	baseViewData
	Bookings []hikerBookingRow
}

func (a *App) handleBookingNewForm(w http.ResponseWriter, r *http.Request) {
	trails := a.loadAllTrails(r)
	loc := config.WIBLocation()
	today := a.now().In(loc).Format("2006-01-02")

	selectedTrail := strings.TrimSpace(r.URL.Query().Get("trail"))
	if selectedTrail == "" && len(trails) > 0 {
		for _, t := range trails {
			if t.Status == "OPEN" {
				selectedTrail = t.Slug
				break
			}
		}
		if selectedTrail == "" {
			selectedTrail = trails[0].Slug
		}
	}

	climbDate := strings.TrimSpace(r.URL.Query().Get("date"))
	if _, err := time.ParseInLocation("2006-01-02", climbDate, loc); err != nil {
		climbDate = today
	}

	claims := claimsFromContext(r.Context())
	initialMember := bookingMemberInput{}
	if claims != nil {
		initialMember.FullName = claims.FullName
	}

	a.render(w, http.StatusOK, "booking_new.html", bookingNewViewData{
		baseViewData:      a.newBaseViewData(r, "Daftar Pendakian"),
		Trails:            trails,
		SelectedTrailSlug: selectedTrail,
		ClimbDate:         climbDate,
		ExitDate:          climbDate,
		Members:           []bookingMemberInput{initialMember},
	})
}

func (a *App) handleBookingCreate(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		http.Redirect(w, r, "/login?next=/bookings/new", http.StatusSeeOther)
		return
	}

	if err := r.ParseForm(); err != nil {
		a.respondBookingError(w, r, http.StatusBadRequest, bookingNewViewData{
			baseViewData: a.newBaseViewData(r, "Daftar Pendakian"),
			Trails:       a.loadAllTrails(r),
			Members:      []bookingMemberInput{{}},
			Error:        "Data formulir tidak valid. Muat ulang halaman lalu coba lagi.",
		})
		return
	}

	trailSlug := strings.TrimSpace(r.FormValue("trail_slug"))
	climbDateStr := strings.TrimSpace(r.FormValue("climb_date"))
	exitDateStr := strings.TrimSpace(r.FormValue("exit_date"))
	emergencyName := strings.TrimSpace(r.FormValue("emergency_contact_name"))
	emergencyPhone := strings.TrimSpace(r.FormValue("emergency_contact_phone"))

	names := r.Form["member_name"]
	identities := r.Form["member_identity"]
	phones := r.Form["member_phone"]

	leaderIdx := 0
	if rawLeader := strings.TrimSpace(r.FormValue("leader_index")); rawLeader != "" {
		if parsedIdx, parseErr := strconv.Atoi(rawLeader); parseErr == nil && parsedIdx >= 0 && parsedIdx < len(names) {
			leaderIdx = parsedIdx
		}
	}

	members := make([]bookingMemberInput, 0, len(names))
	for i := range names {
		var idNum, phone string
		if i < len(identities) {
			idNum = strings.TrimSpace(identities[i])
		}
		if i < len(phones) {
			phone = strings.TrimSpace(phones[i])
		}
		members = append(members, bookingMemberInput{
			FullName:       strings.TrimSpace(names[i]),
			IdentityNumber: idNum,
			Phone:          phone,
		})
	}

	viewBase := bookingNewViewData{
		baseViewData:      a.newBaseViewData(r, "Daftar Pendakian"),
		Trails:            a.loadAllTrails(r),
		SelectedTrailSlug: trailSlug,
		ClimbDate:         climbDateStr,
		ExitDate:          exitDateStr,
		EmergencyName:     emergencyName,
		EmergencyPhone:    emergencyPhone,
		LeaderIndex:       leaderIdx,
		Members:           members,
	}
	if len(viewBase.Members) == 0 {
		viewBase.Members = []bookingMemberInput{{}}
	}

	fail := func(status int, msg string) {
		viewBase.Error = msg
		a.respondBookingError(w, r, status, viewBase)
	}

	if trailSlug == "" || emergencyName == "" || emergencyPhone == "" {
		fail(http.StatusUnprocessableEntity, "Jalur, kontak darurat, dan nomor telepon darurat wajib diisi.")
		return
	}

	loc := config.WIBLocation()
	wibNow := a.now().In(loc)
	today := time.Date(wibNow.Year(), wibNow.Month(), wibNow.Day(), 0, 0, 0, 0, loc)

	climbDate, err := time.ParseInLocation("2006-01-02", climbDateStr, loc)
	if err != nil {
		fail(http.StatusUnprocessableEntity, "Format tanggal naik tidak valid (gunakan YYYY-MM-DD).")
		return
	}
	exitDate, err := time.ParseInLocation("2006-01-02", exitDateStr, loc)
	if err != nil {
		fail(http.StatusUnprocessableEntity, "Format tanggal turun tidak valid (gunakan YYYY-MM-DD).")
		return
	}
	if climbDate.Before(today) {
		fail(http.StatusUnprocessableEntity, "Tanggal naik tidak boleh berada di masa lalu.")
		return
	}
	if exitDate.Before(climbDate) {
		fail(http.StatusUnprocessableEntity, "Tanggal turun tidak boleh lebih awal dari tanggal naik.")
		return
	}
	durationDays := int(exitDate.Sub(climbDate).Hours()/24) + 1
	if durationDays < 1 || durationDays > 5 {
		fail(http.StatusUnprocessableEntity, "Durasi pendakian harus antara 1 sampai 5 hari.")
		return
	}

	if len(members) < 1 || len(members) > 10 || len(names) != len(identities) || len(names) != len(phones) {
		fail(http.StatusUnprocessableEntity, "Jumlah anggota rombongan harus antara 1 hingga 10 orang dengan data lengkap.")
		return
	}
	seenIDs := make(map[string]struct{}, len(members))
	for i, m := range members {
		if m.FullName == "" || m.IdentityNumber == "" || m.Phone == "" {
			fail(http.StatusUnprocessableEntity, fmt.Sprintf("Data pendaki ke-%d (nama, NIK/identitas, dan telepon) wajib lengkap.", i+1))
			return
		}
		normID := strings.ToUpper(m.IdentityNumber)
		if _, dup := seenIDs[normID]; dup {
			fail(http.StatusUnprocessableEntity, "Nomor identitas (NIK/KTP/Kartu Pelajar) tidak boleh duplikat dalam satu rombongan.")
			return
		}
		seenIDs[normID] = struct{}{}
	}

	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal memulai transaksi pendaftaran.")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var trailID int64
	var trailStatus string
	var dailyTariffIDR int
	err = tx.QueryRowContext(r.Context(),
		"SELECT id, status, daily_tariff_idr FROM trails WHERE slug = ?",
		trailSlug,
	).Scan(&trailID, &trailStatus, &dailyTariffIDR)
	if err == sql.ErrNoRows {
		fail(http.StatusUnprocessableEntity, "Jalur pendakian yang dipilih tidak ditemukan.")
		return
	}
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal memeriksa informasi jalur.")
		return
	}
	if trailStatus != "OPEN" {
		fail(http.StatusConflict, "Jalur sedang ditutup (CLOSED) dan tidak menerima booking baru.")
		return
	}

	var quotaID int64
	var remainingQuota int
	err = tx.QueryRowContext(r.Context(),
		"SELECT id, remaining_quota FROM daily_quotas WHERE trail_id = ? AND quota_date = ? FOR UPDATE",
		trailID, climbDateStr,
	).Scan(&quotaID, &remainingQuota)
	if err == sql.ErrNoRows || remainingQuota < len(members) {
		fail(http.StatusConflict, "Kuota harian pada tanggal naik yang dipilih sudah habis atau tidak mencukupi.")
		return
	}
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal mengunci kuota harian.")
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		"UPDATE daily_quotas SET remaining_quota = remaining_quota - ? WHERE id = ?",
		len(members), quotaID,
	); err != nil {
		fail(http.StatusInternalServerError, "Gagal memotong kuota harian.")
		return
	}

	retributionTotal := dailyTariffIDR * len(members) * durationDays
	expectedReturnAt := time.Date(exitDate.Year(), exitDate.Month(), exitDate.Day(), 18, 0, 0, 0, loc)
	bookingCode, err := generateBookingCode(climbDate)
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal membuat kode booking.")
		return
	}

	res, err := tx.ExecContext(r.Context(),
		`INSERT INTO bookings (
			booking_code, user_id, trail_id, climb_date, exit_date, member_count,
			retribution_total_idr, retribution_status, status,
			emergency_contact_name, emergency_contact_phone, expected_return_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, 'UNPAID', 'CONFIRMED', ?, ?, ?)`,
		bookingCode, claims.UserID, trailID, climbDateStr, exitDateStr, len(members),
		retributionTotal, emergencyName, emergencyPhone, expectedReturnAt,
	)
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal menyimpan pendaftaran booking.")
		return
	}
	bookingID, err := res.LastInsertId()
	if err != nil {
		fail(http.StatusInternalServerError, "Gagal membaca ID booking baru.")
		return
	}

	for i, m := range members {
		if _, err := tx.ExecContext(r.Context(),
			`INSERT INTO booking_members (booking_id, full_name, identity_number, phone, is_leader)
			 VALUES (?, ?, ?, ?, ?)`,
			bookingID, m.FullName, m.IdentityNumber, m.Phone, i == leaderIdx,
		); err != nil {
			fail(http.StatusInternalServerError, "Gagal menyimpan data anggota rombongan.")
			return
		}
	}

	if err := tx.Commit(); err != nil {
		fail(http.StatusInternalServerError, "Gagal mengonfirmasi transaksi kuota.")
		return
	}

	if wantsJSON(r) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusCreated)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"booking_code":          bookingCode,
			"status":                "CONFIRMED",
			"retribution_total_idr": retributionTotal,
		})
		return
	}
	http.Redirect(w, r, "/simaksi/"+bookingCode, http.StatusSeeOther)
}

func (a *App) handleBookingCancel(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	if claims == nil {
		http.Redirect(w, r, "/login", http.StatusSeeOther)
		return
	}

	code := strings.ToUpper(strings.TrimSpace(chi.URLParam(r, "code")))
	if code == "" {
		a.renderError(w, r, http.StatusNotFound, "Booking Tidak Ditemukan", "Kode booking tidak valid.")
		return
	}

	tx, err := a.db.BeginTx(r.Context(), &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memulai pembatalan booking.")
		return
	}
	defer func() { _ = tx.Rollback() }()

	var (
		bookingID   int64
		ownerID     int64
		trailID     int64
		climbDate   string
		memberCount int
		status      string
	)
	err = tx.QueryRowContext(r.Context(),
		`SELECT id, user_id, trail_id, DATE_FORMAT(climb_date, '%Y-%m-%d'), member_count, status
		 FROM bookings
		 WHERE booking_code = ?
		 FOR UPDATE`,
		code,
	).Scan(&bookingID, &ownerID, &trailID, &climbDate, &memberCount, &status)
	if err == sql.ErrNoRows {
		a.renderError(w, r, http.StatusNotFound, "Booking Tidak Ditemukan", "Kode booking "+code+" tidak terdaftar.")
		return
	}
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal membaca data booking.")
		return
	}

	if claims.Role != "ADMIN" && claims.UserID != ownerID {
		a.renderError(w, r, http.StatusForbidden, "Akses Ditolak", "Anda tidak memiliki izin untuk membatalkan booking ini.")
		return
	}
	if status != "CONFIRMED" {
		a.renderError(w, r, http.StatusConflict, "Tidak Dapat Dibatalkan", "Hanya booking berstatus CONFIRMED yang dapat dibatalkan (status saat ini: "+status+").")
		return
	}

	var quotaID int64
	qErr := tx.QueryRowContext(r.Context(),
		"SELECT id FROM daily_quotas WHERE trail_id = ? AND quota_date = ? FOR UPDATE",
		trailID, climbDate,
	).Scan(&quotaID)
	if qErr == nil {
		if _, err := tx.ExecContext(r.Context(),
			"UPDATE daily_quotas SET remaining_quota = LEAST(max_quota, remaining_quota + ?) WHERE id = ?",
			memberCount, quotaID,
		); err != nil {
			a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal mengembalikan kuota harian.")
			return
		}
	} else if qErr != sql.ErrNoRows {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal mengunci kuota untuk pengembalian.")
		return
	}

	if _, err := tx.ExecContext(r.Context(),
		"UPDATE bookings SET status = 'CANCELLED' WHERE id = ?",
		bookingID,
	); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memperbarui status pembatalan.")
		return
	}

	if err := tx.Commit(); err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal menyelesaikan pembatalan booking.")
		return
	}

	if returnTo := sanitizeNext(r.FormValue("return_to")); returnTo != "" {
		http.Redirect(w, r, returnTo, http.StatusSeeOther)
		return
	}
	http.Redirect(w, r, "/simaksi/"+code, http.StatusSeeOther)
}

func (a *App) handleHikerDashboard(w http.ResponseWriter, r *http.Request) {
	claims := claimsFromContext(r.Context())
	rows, err := a.db.QueryContext(r.Context(), `
		SELECT b.booking_code, t.name, b.climb_date, b.exit_date, b.member_count,
		       b.retribution_total_idr, b.retribution_status, b.status, b.expected_return_at
		FROM bookings b
		JOIN trails t ON t.id = b.trail_id
		WHERE b.user_id = ?
		ORDER BY b.created_at DESC, b.id DESC`,
		claims.UserID,
	)

	loc := config.WIBLocation()
	wibNow := a.now().In(loc)
	var bookings []hikerBookingRow
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var (
				item           hikerBookingRow
				climbD, exitD  time.Time
				expectedReturn time.Time
			)
			if scanErr := rows.Scan(
				&item.BookingCode, &item.TrailName, &climbD, &exitD, &item.MemberCount,
				&item.RetributionTotal, &item.RetributionState, &item.Status, &expectedReturn,
			); scanErr == nil {
				item.ClimbDate = climbD.Format("02 Jan 2006")
				item.ExitDate = exitD.Format("02 Jan 2006")
				item.IsOverdue = item.Status == "CLIMBING" && expectedReturn.In(loc).Before(wibNow)
				item.CanCancel = item.Status == "CONFIRMED"
				bookings = append(bookings, item)
			}
		}
	}

	a.render(w, http.StatusOK, "hiker_dashboard.html", hikerDashboardViewData{
		baseViewData: a.newBaseViewData(r, "Portal Hiker"),
		Bookings:     bookings,
	})
}

func (a *App) loadAllTrails(r *http.Request) []trailSummary {
	rows, err := a.db.QueryContext(r.Context(),
		`SELECT name, slug, elevation_m, daily_tariff_idr, status, weather_condition, weather_note
		 FROM trails
		 ORDER BY id ASC`,
	)
	if err != nil {
		return nil
	}
	defer rows.Close()
	var trails []trailSummary
	for rows.Next() {
		var t trailSummary
		if scanErr := rows.Scan(&t.Name, &t.Slug, &t.ElevationM, &t.DailyTariffIDR, &t.Status, &t.WeatherCondition, &t.WeatherNote); scanErr == nil {
			trails = append(trails, t)
		}
	}
	return trails
}

func (a *App) respondBookingError(w http.ResponseWriter, r *http.Request, status int, data bookingNewViewData) {
	if wantsJSON(r) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]any{"error": data.Error})
		return
	}
	a.render(w, status, "booking_new.html", data)
}

func wantsJSON(r *http.Request) bool {
	return strings.Contains(r.Header.Get("Accept"), "application/json")
}

func generateBookingCode(climbDate time.Time) (string, error) {
	var raw [3]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", err
	}
	return fmt.Sprintf("GNK-%s-%s", climbDate.Format("20060102"), strings.ToUpper(hex.EncodeToString(raw[:]))), nil
}
