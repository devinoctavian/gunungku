package web

import (
	"database/sql"
	"net/http"
	"net/mail"
	"strings"

	"github.com/devinoctavian/gunungku/internal/auth"
	"golang.org/x/crypto/bcrypt"
)

type loginViewData struct {
	baseViewData
	Email string
	Next  string
	Error string
}

type registerViewData struct {
	baseViewData
	FullName string
	Email    string
	Phone    string
	Error    string
}

type roleShellViewData struct {
	baseViewData
	RoleHeading string
	RoleSummary string
	PrimaryCTA  string
	PrimaryHref string
}

func (a *App) handleLoginForm(w http.ResponseWriter, r *http.Request) {
	if claims := claimsFromContext(r.Context()); claims != nil {
		http.Redirect(w, r, auth.DefaultRedirectForRole(claims.Role), http.StatusSeeOther)
		return
	}
	a.render(w, http.StatusOK, "login.html", loginViewData{
		baseViewData: a.newBaseViewData(r, "Masuk Akun"),
		Next:         sanitizeNext(r.URL.Query().Get("next")),
	})
}

func (a *App) handleLoginSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.render(w, http.StatusBadRequest, "login.html", loginViewData{
			baseViewData: a.newBaseViewData(r, "Masuk Akun"),
			Error:        "Data formulir tidak dapat dibaca. Muat ulang halaman lalu coba lagi.",
		})
		return
	}

	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	password := r.FormValue("password")
	nextPath := sanitizeNext(r.FormValue("next"))

	renderAuthErr := func(status int, msg string) {
		a.render(w, status, "login.html", loginViewData{
			baseViewData: a.newBaseViewData(r, "Masuk Akun"),
			Email:        email,
			Next:         nextPath,
			Error:        msg,
		})
	}

	if email == "" || password == "" {
		renderAuthErr(http.StatusUnauthorized, "Email dan kata sandi wajib diisi.")
		return
	}

	var id int64
	var fullName, role, passwordHash string
	err := a.db.QueryRowContext(r.Context(),
		"SELECT id, full_name, role, password_hash FROM users WHERE email = ?",
		email,
	).Scan(&id, &fullName, &role, &passwordHash)
	if err == sql.ErrNoRows {
		renderAuthErr(http.StatusUnauthorized, "Email atau kata sandi tidak cocok.")
		return
	}
	if err != nil {
		renderAuthErr(http.StatusInternalServerError, "Terjadi gangguan sistem saat memverifikasi akun.")
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(passwordHash), []byte(password)); err != nil {
		renderAuthErr(http.StatusUnauthorized, "Email atau kata sandi tidak cocok.")
		return
	}

	token, err := auth.Sign(a.jwtSecret, auth.Claims{
		UserID:   id,
		Email:    email,
		FullName: fullName,
		Role:     role,
	}, a.now())
	if err != nil {
		renderAuthErr(http.StatusInternalServerError, "Gagal menerbitkan sesi akun.")
		return
	}

	auth.SetSessionCookie(w, token, isHTTPSRequest(r))
	target := nextPath
	if target == "" {
		target = auth.DefaultRedirectForRole(role)
	}
	http.Redirect(w, r, target, http.StatusSeeOther)
}

func (a *App) handleRegisterForm(w http.ResponseWriter, r *http.Request) {
	if claims := claimsFromContext(r.Context()); claims != nil {
		http.Redirect(w, r, auth.DefaultRedirectForRole(claims.Role), http.StatusSeeOther)
		return
	}
	a.render(w, http.StatusOK, "register.html", registerViewData{
		baseViewData: a.newBaseViewData(r, "Daftar Akun Pendaki"),
	})
}

func (a *App) handleRegisterSubmit(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		a.render(w, http.StatusBadRequest, "register.html", registerViewData{
			baseViewData: a.newBaseViewData(r, "Daftar Akun Pendaki"),
			Error:        "Data formulir tidak valid. Muat ulang halaman lalu coba lagi.",
		})
		return
	}

	fullName := strings.TrimSpace(r.FormValue("full_name"))
	email := strings.ToLower(strings.TrimSpace(r.FormValue("email")))
	phone := strings.TrimSpace(r.FormValue("phone"))
	password := r.FormValue("password")

	renderRegErr := func(status int, msg string) {
		a.render(w, status, "register.html", registerViewData{
			baseViewData: a.newBaseViewData(r, "Daftar Akun Pendaki"),
			FullName:     fullName,
			Email:        email,
			Phone:        phone,
			Error:        msg,
		})
	}

	if fullName == "" || email == "" || phone == "" {
		renderRegErr(http.StatusUnprocessableEntity, "Nama lengkap, email, dan nomor telepon wajib diisi.")
		return
	}
	if _, err := mail.ParseAddress(email); err != nil {
		renderRegErr(http.StatusUnprocessableEntity, "Format alamat email tidak valid.")
		return
	}
	if len(password) < 8 {
		renderRegErr(http.StatusUnprocessableEntity, "Kata sandi minimal terdiri dari 8 karakter.")
		return
	}

	var existingID int64
	if err := a.db.QueryRowContext(r.Context(), "SELECT id FROM users WHERE email = ?", email).Scan(&existingID); err == nil {
		renderRegErr(http.StatusUnprocessableEntity, "Email tersebut sudah terdaftar. Silakan masuk menggunakan akun yang ada.")
		return
	} else if err != sql.ErrNoRows {
		renderRegErr(http.StatusInternalServerError, "Gagal memeriksa ketersediaan email.")
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		renderRegErr(http.StatusInternalServerError, "Gagal memproses kata sandi.")
		return
	}

	res, err := a.db.ExecContext(r.Context(),
		`INSERT INTO users (email, password_hash, full_name, phone, role) VALUES (?, ?, ?, ?, 'HIKER')`,
		email, string(hash), fullName, phone,
	)
	if err != nil {
		renderRegErr(http.StatusUnprocessableEntity, "Pendaftaran gagal. Pastikan email belum digunakan.")
		return
	}
	userID, err := res.LastInsertId()
	if err != nil {
		renderRegErr(http.StatusInternalServerError, "Gagal membaca ID akun baru.")
		return
	}

	token, err := auth.Sign(a.jwtSecret, auth.Claims{
		UserID:   userID,
		Email:    email,
		FullName: fullName,
		Role:     "HIKER",
	}, a.now())
	if err != nil {
		renderRegErr(http.StatusInternalServerError, "Gagal membuat sesi akun baru.")
		return
	}

	auth.SetSessionCookie(w, token, isHTTPSRequest(r))
	http.Redirect(w, r, "/hiker", http.StatusSeeOther)
}

func (a *App) handleLogout(w http.ResponseWriter, r *http.Request) {
	auth.ClearSessionCookie(w)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) handleHikerDashboard(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "role_shell.html", roleShellViewData{
		baseViewData: a.newBaseViewData(r, "Portal Hiker"),
		RoleHeading:  "Portal Pendaki (Hiker)",
		RoleSummary:  "Kelola rencana pendakian, daftar Booking Member, dan akses e-Simaksi Anda.",
		PrimaryCTA:   "Lihat Kuota Jalur",
		PrimaryHref:  "/",
	})
}

func (a *App) handleRangerDashboard(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "role_shell.html", roleShellViewData{
		baseViewData: a.newBaseViewData(r, "Posko Ranger"),
		RoleHeading:  "Posko Lapangan Ranger",
		RoleSummary:  "Verifikasi e-Simaksi, catat Check-In, Checkpoint Log, Check-Out, dan pantau SAR Board.",
		PrimaryCTA:   "Lihat Status Jalur",
		PrimaryHref:  "/",
	})
}

func (a *App) handleAdminDashboard(w http.ResponseWriter, r *http.Request) {
	a.render(w, http.StatusOK, "role_shell.html", roleShellViewData{
		baseViewData: a.newBaseViewData(r, "Konsol Admin Balai"),
		RoleHeading:  "Konsol Admin Balai Taman Nasional",
		RoleSummary:  "Kelola master Trail, Daily Quota, penutupan darurat, laporan PNBP, dan kesehatan node.",
		PrimaryCTA:   "Lihat Status Jalur",
		PrimaryHref:  "/",
	})
}

func sanitizeNext(raw string) string {
	next := strings.TrimSpace(raw)
	if next == "" || !strings.HasPrefix(next, "/") || strings.HasPrefix(next, "//") {
		return ""
	}
	return next
}

func isHTTPSRequest(r *http.Request) bool {
	if r.TLS != nil {
		return true
	}
	return strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}
