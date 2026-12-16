package db

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"golang.org/x/crypto/bcrypt"
)

type seedUser struct {
	Email    string
	Password string
	FullName string
	Phone    string
	Role     string
}

type seedCheckpoint struct {
	Name       string
	Order      int
	ElevationM int
	IsBasecamp bool
}

type seedTrail struct {
	Slug        string
	Name        string
	ElevationM  int
	TariffIDR   int
	Weather     string
	WeatherNote string
	Description string
	MaxQuota    int
	Checkpoints []seedCheckpoint
}

type seedMember struct {
	FullName       string
	IdentityNumber string
	Phone          string
	IsLeader       bool
}

// Seed populates idempotent demo users, trails, checkpoints, 14-day quotas,
// and two active CLIMBING bookings (one normal, one intentionally Overdue).
func Seed(ctx context.Context, conn *sql.DB, now time.Time) error {
	loc := config.WIBLocation()
	wibNow := now.In(loc)
	today := time.Date(wibNow.Year(), wibNow.Month(), wibNow.Day(), 0, 0, 0, 0, loc)

	userIDs, err := seedUsers(ctx, conn)
	if err != nil {
		return err
	}

	trailIDs, checkpointIDs, err := seedTrailsAndQuotas(ctx, conn, today)
	if err != nil {
		return err
	}

	return seedDemoBookings(ctx, conn, wibNow, today, loc, userIDs, trailIDs, checkpointIDs)
}

func seedUsers(ctx context.Context, conn *sql.DB) (map[string]int64, error) {
	users := []seedUser{
		{Email: "admin@gunungku.id", Password: "gunungku-admin", FullName: "Admin Balai Taman Nasional", Phone: "0811000001", Role: "ADMIN"},
		{Email: "ranger@gunungku.id", Password: "gunungku-ranger", FullName: "Ranger Posko Cibodas", Phone: "0811000002", Role: "RANGER"},
		{Email: "pendaki@gunungku.id", Password: "gunungku-hiker", FullName: "Raka Pratama", Phone: "081234567890", Role: "HIKER"},
	}

	ids := make(map[string]int64, len(users))
	for _, u := range users {
		var existingID int64
		err := conn.QueryRowContext(ctx, "SELECT id FROM users WHERE email = ?", u.Email).Scan(&existingID)
		if err == nil {
			ids[u.Email] = existingID
			continue
		}
		if err != sql.ErrNoRows {
			return nil, fmt.Errorf("lookup user %s: %w", u.Email, err)
		}

		hash, err := bcrypt.GenerateFromPassword([]byte(u.Password), bcrypt.MinCost)
		if err != nil {
			return nil, fmt.Errorf("hash password %s: %w", u.Email, err)
		}
		if _, err := conn.ExecContext(ctx,
			`INSERT IGNORE INTO users (email, password_hash, full_name, phone, role) VALUES (?, ?, ?, ?, ?)`,
			u.Email, string(hash), u.FullName, u.Phone, u.Role,
		); err != nil {
			return nil, fmt.Errorf("insert user %s: %w", u.Email, err)
		}
		if err := conn.QueryRowContext(ctx, "SELECT id FROM users WHERE email = ?", u.Email).Scan(&existingID); err != nil {
			return nil, fmt.Errorf("reload user %s: %w", u.Email, err)
		}
		ids[u.Email] = existingID
	}
	return ids, nil
}

func seedTrailsAndQuotas(ctx context.Context, conn *sql.DB, today time.Time) (map[string]int64, map[string]int64, error) {
	trails := []seedTrail{
		{
			Slug:        "cibodas",
			Name:        "Jalur Cibodas",
			ElevationM:  2958,
			TariffIDR:   29000,
			Weather:     "CERAH",
			WeatherNote: "Jalur kering dan jarak pandang puncak terbuka sejak pukul 06:00 WIB.",
			Description: "Jalur klasik bertangga batu melalui Telaga Biru, Rawa Gayonggong, dan Kandang Badak.",
			MaxQuota:    60,
			Checkpoints: []seedCheckpoint{
				{Name: "Basecamp Cibodas", Order: 1, ElevationM: 1320, IsBasecamp: true},
				{Name: "Pos 1 Telaga Biru", Order: 2, ElevationM: 1575, IsBasecamp: false},
				{Name: "Pos 2 Air Panas", Order: 3, ElevationM: 2150, IsBasecamp: false},
				{Name: "Pos 3 Kandang Badak", Order: 4, ElevationM: 2410, IsBasecamp: false},
				{Name: "Puncak Gede", Order: 5, ElevationM: 2958, IsBasecamp: false},
			},
		},
		{
			Slug:        "gunung-putri",
			Name:        "Jalur Gunung Putri",
			ElevationM:  2958,
			TariffIDR:   29000,
			Weather:     "BERKABUT",
			WeatherNote: "Kabut tipis di sekitar Alun-alun Suryakencana, angin 15 km/jam.",
			Description: "Jalur menanjak langsung menuju padang edelweiss Alun-alun Suryakencana.",
			MaxQuota:    50,
			Checkpoints: []seedCheckpoint{
				{Name: "Basecamp Gunung Putri", Order: 1, ElevationM: 1450, IsBasecamp: true},
				{Name: "Pos 1 Tanah Merah", Order: 2, ElevationM: 1890, IsBasecamp: false},
				{Name: "Pos 2 Lawang Seketeng", Order: 3, ElevationM: 2320, IsBasecamp: false},
				{Name: "Pos 3 Simpang Maleber", Order: 4, ElevationM: 2620, IsBasecamp: false},
				{Name: "Alun-alun Suryakencana", Order: 5, ElevationM: 2750, IsBasecamp: false},
			},
		},
		{
			Slug:        "selabintana",
			Name:        "Jalur Selabintana",
			ElevationM:  2958,
			TariffIDR:   32000,
			Weather:     "HUJAN",
			WeatherNote: "Hujan ringan di hutan bawah; wajib jas hujan dan pelindung tas.",
			Description: "Jalur hutan tropis lebat dari sisi selatan Sukabumi dengan trek lebih panjang.",
			MaxQuota:    35,
			Checkpoints: []seedCheckpoint{
				{Name: "Basecamp Selabintana", Order: 1, ElevationM: 1180, IsBasecamp: true},
				{Name: "Pos 1 Cileutik", Order: 2, ElevationM: 1620, IsBasecamp: false},
				{Name: "Pos 2 Batu Kukus", Order: 3, ElevationM: 2140, IsBasecamp: false},
				{Name: "Pos 3 Suryakencana Barat", Order: 4, ElevationM: 2680, IsBasecamp: false},
			},
		},
	}

	trailIDs := make(map[string]int64, len(trails))
	checkpointIDs := make(map[string]int64)

	for _, tr := range trails {
		if _, err := conn.ExecContext(ctx,
			`INSERT IGNORE INTO trails (slug, name, elevation_m, daily_tariff_idr, status, weather_condition, weather_note, description)
			 VALUES (?, ?, ?, ?, 'OPEN', ?, ?, ?)`,
			tr.Slug, tr.Name, tr.ElevationM, tr.TariffIDR, tr.Weather, tr.WeatherNote, tr.Description,
		); err != nil {
			return nil, nil, fmt.Errorf("insert trail %s: %w", tr.Slug, err)
		}
		var trailID int64
		if err := conn.QueryRowContext(ctx, "SELECT id FROM trails WHERE slug = ?", tr.Slug).Scan(&trailID); err != nil {
			return nil, nil, fmt.Errorf("lookup trail %s: %w", tr.Slug, err)
		}
		trailIDs[tr.Slug] = trailID

		for _, cp := range tr.Checkpoints {
			if _, err := conn.ExecContext(ctx,
				`INSERT IGNORE INTO checkpoints (trail_id, name, sequence_order, elevation_m, is_basecamp)
				 VALUES (?, ?, ?, ?, ?)`,
				trailID, cp.Name, cp.Order, cp.ElevationM, cp.IsBasecamp,
			); err != nil {
				return nil, nil, fmt.Errorf("insert checkpoint %s/%s: %w", tr.Slug, cp.Name, err)
			}
			var cpID int64
			if err := conn.QueryRowContext(ctx,
				"SELECT id FROM checkpoints WHERE trail_id = ? AND sequence_order = ?",
				trailID, cp.Order,
			).Scan(&cpID); err != nil {
				return nil, nil, fmt.Errorf("lookup checkpoint %s/%d: %w", tr.Slug, cp.Order, err)
			}
			checkpointIDs[fmt.Sprintf("%s:%d", tr.Slug, cp.Order)] = cpID
		}

		for d := 0; d < 14; d++ {
			qDate := today.AddDate(0, 0, d).Format("2006-01-02")
			if _, err := conn.ExecContext(ctx,
				`INSERT IGNORE INTO daily_quotas (trail_id, quota_date, max_quota, remaining_quota)
				 VALUES (?, ?, ?, ?)`,
				trailID, qDate, tr.MaxQuota, tr.MaxQuota,
			); err != nil {
				return nil, nil, fmt.Errorf("insert daily quota %s %s: %w", tr.Slug, qDate, err)
			}
		}
	}

	return trailIDs, checkpointIDs, nil
}

func seedDemoBookings(
	ctx context.Context,
	conn *sql.DB,
	wibNow time.Time,
	today time.Time,
	loc *time.Location,
	userIDs map[string]int64,
	trailIDs map[string]int64,
	checkpointIDs map[string]int64,
) error {
	hikerID := userIDs["pendaki@gunungku.id"]
	rangerID := userIDs["ranger@gunungku.id"]

	tomorrow := today.AddDate(0, 0, 1)
	yesterday := today.AddDate(0, 0, -1)
	twoDaysAgo := today.AddDate(0, 0, -2)

	type demoBookingSpec struct {
		Code             string
		TrailSlug        string
		ClimbDate        time.Time
		ExitDate         time.Time
		ExpectedReturnAt time.Time
		CheckedInAt      time.Time
		Tariff           int
		EmergencyName    string
		EmergencyPhone   string
		CheckpointOrder  int
		CheckpointNote   string
		Members          []seedMember
	}

	specs := []demoBookingSpec{
		{
			Code:             "GNK-DEMO-ACTIVE01",
			TrailSlug:        "cibodas",
			ClimbDate:        today,
			ExitDate:         tomorrow,
			ExpectedReturnAt: time.Date(tomorrow.Year(), tomorrow.Month(), tomorrow.Day(), 18, 0, 0, 0, loc),
			CheckedInAt:      wibNow.Add(-4 * time.Hour),
			Tariff:           29000,
			EmergencyName:    "Ibu Sari Pratama",
			EmergencyPhone:   "081399887766",
			CheckpointOrder:  4,
			CheckpointNote:   "Tim lengkap dan sehat tiba di Pos 3 Kandang Badak.",
			Members: []seedMember{
				{FullName: "Raka Pratama", IdentityNumber: "3273011001990001", Phone: "081234567890", IsLeader: true},
				{FullName: "Nadia Kusuma", IdentityNumber: "3273011001990002", Phone: "081234567891", IsLeader: false},
				{FullName: "Bagas Wijaya", IdentityNumber: "3273011001990003", Phone: "081234567892", IsLeader: false},
			},
		},
		{
			Code:             "GNK-DEMO-OVERDUE1",
			TrailSlug:        "gunung-putri",
			ClimbDate:        twoDaysAgo,
			ExitDate:         yesterday,
			ExpectedReturnAt: time.Date(yesterday.Year(), yesterday.Month(), yesterday.Day(), 18, 0, 0, 0, loc),
			CheckedInAt:      twoDaysAgo.Add(7 * time.Hour),
			Tariff:           29000,
			EmergencyName:    "Pak Hendra Gunawan",
			EmergencyPhone:   "081511223344",
			CheckpointOrder:  5,
			CheckpointNote:   "Terakhir terpantau mendirikan tenda di Alun-alun Suryakencana.",
			Members: []seedMember{
				{FullName: "Dimas Saputra", IdentityNumber: "3203011505980011", Phone: "081511223301", IsLeader: true},
				{FullName: "Fajar Nugroho", IdentityNumber: "3203011505980012", Phone: "081511223302", IsLeader: false},
			},
		},
	}

	for _, s := range specs {
		var existingID int64
		err := conn.QueryRowContext(ctx, "SELECT id FROM bookings WHERE booking_code = ?", s.Code).Scan(&existingID)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return fmt.Errorf("lookup demo booking %s: %w", s.Code, err)
		}

		days := int(s.ExitDate.Sub(s.ClimbDate).Hours()/24) + 1
		if days < 1 {
			days = 1
		}
		retribution := s.Tariff * len(s.Members) * days
		trailID := trailIDs[s.TrailSlug]

		res, err := conn.ExecContext(ctx,
			`INSERT INTO bookings (
				booking_code, user_id, trail_id, climb_date, exit_date, member_count,
				retribution_total_idr, retribution_status, status,
				emergency_contact_name, emergency_contact_phone,
				expected_return_at, checked_in_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, 'PAID', 'CLIMBING', ?, ?, ?, ?)`,
			s.Code, hikerID, trailID,
			s.ClimbDate.Format("2006-01-02"), s.ExitDate.Format("2006-01-02"),
			len(s.Members), retribution,
			s.EmergencyName, s.EmergencyPhone,
			s.ExpectedReturnAt, s.CheckedInAt,
		)
		if err != nil {
			return fmt.Errorf("insert demo booking %s: %w", s.Code, err)
		}
		bookingID, err := res.LastInsertId()
		if err != nil {
			return fmt.Errorf("booking last insert id %s: %w", s.Code, err)
		}

		for _, m := range s.Members {
			if _, err := conn.ExecContext(ctx,
				`INSERT INTO booking_members (booking_id, full_name, identity_number, phone, is_leader)
				 VALUES (?, ?, ?, ?, ?)`,
				bookingID, m.FullName, m.IdentityNumber, m.Phone, m.IsLeader,
			); err != nil {
				return fmt.Errorf("insert demo member %s: %w", m.FullName, err)
			}
		}

		cpID := checkpointIDs[fmt.Sprintf("%s:%d", s.TrailSlug, s.CheckpointOrder)]
		if _, err := conn.ExecContext(ctx,
			`INSERT INTO checkpoint_logs (booking_id, checkpoint_id, recorded_by, note, recorded_at)
			 VALUES (?, ?, ?, ?, ?)`,
			bookingID, cpID, rangerID, s.CheckpointNote, s.CheckedInAt.Add(3*time.Hour),
		); err != nil {
			return fmt.Errorf("insert demo checkpoint log %s: %w", s.Code, err)
		}

		// Keep today's remaining_quota consistent with active seeded bookings.
		if _, err := conn.ExecContext(ctx,
			`UPDATE daily_quotas
			 SET remaining_quota = GREATEST(0, remaining_quota - ?)
			 WHERE trail_id = ? AND quota_date = ?`,
			len(s.Members), trailID, s.ClimbDate.Format("2006-01-02"),
		); err != nil {
			return fmt.Errorf("deduct demo quota %s: %w", s.Code, err)
		}
	}

	return nil
}
