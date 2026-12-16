package web

import (
	"context"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
)

type sarCheckpointStep struct {
	Name  string
	Order int
	State string // "reached", "current", "pending"
}

type sarTeamRow struct {
	BookingCode          string
	LeaderName           string
	MemberCount          int
	TrailName            string
	TrailSlug            string
	TrailStatus          string
	ExpectedReturnAt     string
	expectedReturnRaw    time.Time
	CheckedInAt          string
	EmergencyName        string
	EmergencyPhone       string
	LatestCheckpointName string
	LatestCheckpointAt   string
	IsOverdue            bool
	OverdueDuration      string
	EvacuationAlert      bool
	Progress             []sarCheckpointStep
}

type sarBoardViewData struct {
	NowFormatted     string
	SelectedTrail    string
	OverdueOnly      bool
	AllTrails        []trailSummary
	TotalActive      int
	OverdueCount     int
	EvacuationCount  int
	EvacuationTrails []string
	Teams            []sarTeamRow
}

type sarPageViewData struct {
	baseViewData
	Board sarBoardViewData
}

func (a *App) handleSARPage(w http.ResponseWriter, r *http.Request) {
	trailFilter := strings.TrimSpace(r.URL.Query().Get("trail"))
	overdueOnly := r.URL.Query().Get("overdue") == "1"

	board, err := a.loadSARBoardData(r.Context(), trailFilter, overdueOnly)
	if err != nil {
		a.renderError(w, r, http.StatusInternalServerError, "Gangguan Sistem", "Gagal memuat data SAR Board.")
		return
	}
	board.AllTrails = a.loadAllTrails(r)

	a.render(w, http.StatusOK, "sar_page.html", sarPageViewData{
		baseViewData: a.newBaseViewData(r, "SAR Board Live"),
		Board:        board,
	})
}

func (a *App) handleSARBoardPartial(w http.ResponseWriter, r *http.Request) {
	trailFilter := strings.TrimSpace(r.URL.Query().Get("trail"))
	overdueOnly := r.URL.Query().Get("overdue") == "1"

	board, err := a.loadSARBoardData(r.Context(), trailFilter, overdueOnly)
	if err != nil {
		http.Error(w, "gagal memuat SAR Board", http.StatusInternalServerError)
		return
	}

	tmpl, ok := a.templates["sar_board.html"]
	if !ok {
		http.Error(w, "template tidak ditemukan", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	if err := tmpl.ExecuteTemplate(w, "sar_board", board); err != nil {
		http.Error(w, "gagal merender SAR Board", http.StatusInternalServerError)
	}
}

func (a *App) loadSARBoardData(ctx context.Context, trailFilter string, overdueOnly bool) (sarBoardViewData, error) {
	loc := config.WIBLocation()
	wibNow := a.now().In(loc)

	type cpDef struct {
		id    int64
		name  string
		order int
	}
	cpByTrail := make(map[int64][]cpDef)
	cpRows, err := a.db.QueryContext(ctx,
		`SELECT id, trail_id, name, sequence_order FROM checkpoints ORDER BY trail_id ASC, sequence_order ASC`,
	)
	if err != nil {
		return sarBoardViewData{}, err
	}
	for cpRows.Next() {
		var id, tid int64
		var name string
		var order int
		if scanErr := cpRows.Scan(&id, &tid, &name, &order); scanErr == nil {
			cpByTrail[tid] = append(cpByTrail[tid], cpDef{id: id, name: name, order: order})
		}
	}
	cpRows.Close()

	rows, err := a.db.QueryContext(ctx, `
		SELECT b.id, b.booking_code, b.member_count, b.trail_id, t.name, t.slug, t.status,
		       b.expected_return_at, b.checked_in_at, b.emergency_contact_name, b.emergency_contact_phone
		FROM bookings b
		JOIN trails t ON t.id = b.trail_id
		WHERE b.status = 'CLIMBING'
		ORDER BY b.expected_return_at ASC, b.id ASC`,
	)
	if err != nil {
		return sarBoardViewData{}, err
	}
	defer rows.Close()

	type rawBooking struct {
		id             int64
		code           string
		memberCount    int
		trailID        int64
		trailName      string
		trailSlug      string
		trailStatus    string
		expectedReturn time.Time
		checkedInAt    *time.Time
		emergencyName  string
		emergencyPhone string
	}
	var active []rawBooking
	for rows.Next() {
		var rb rawBooking
		if scanErr := rows.Scan(
			&rb.id, &rb.code, &rb.memberCount, &rb.trailID, &rb.trailName, &rb.trailSlug, &rb.trailStatus,
			&rb.expectedReturn, &rb.checkedInAt, &rb.emergencyName, &rb.emergencyPhone,
		); scanErr == nil {
			if trailFilter != "" && rb.trailSlug != trailFilter {
				continue
			}
			active = append(active, rb)
		}
	}

	var teams []sarTeamRow
	overdueCount := 0
	evacuationCount := 0
	evacTrailSet := make(map[string]struct{})
	var evacTrails []string

	for _, rb := range active {
		var leaderName string
		_ = a.db.QueryRowContext(ctx,
			"SELECT full_name FROM booking_members WHERE booking_id = ? ORDER BY is_leader DESC, id ASC LIMIT 1",
			rb.id,
		).Scan(&leaderName)
		if leaderName == "" {
			leaderName = "Ketua Rombongan"
		}

		var latestCPName string
		var latestCPTime time.Time
		var latestCPTrailID int64
		var latestCPOrder int
		hasLog := false
		if logErr := a.db.QueryRowContext(ctx, `
			SELECT c.name, c.trail_id, c.sequence_order, cl.recorded_at
			FROM checkpoint_logs cl
			JOIN checkpoints c ON c.id = cl.checkpoint_id
			WHERE cl.booking_id = ?
			ORDER BY cl.recorded_at DESC, cl.id DESC
			LIMIT 1`,
			rb.id,
		).Scan(&latestCPName, &latestCPTrailID, &latestCPOrder, &latestCPTime); logErr == nil {
			hasLog = true
		}

		expectedWIB := rb.expectedReturn.In(loc)
		isOverdue := expectedWIB.Before(wibNow)
		evacAlert := rb.trailStatus == "CLOSED"

		if isOverdue {
			overdueCount++
		}
		if evacAlert {
			evacuationCount++
			if _, seen := evacTrailSet[rb.trailName]; !seen {
				evacTrailSet[rb.trailName] = struct{}{}
				evacTrails = append(evacTrails, rb.trailName)
			}
		}

		if overdueOnly && !isOverdue {
			continue
		}

		trailCPs := cpByTrail[rb.trailID]
		progress := make([]sarCheckpointStep, 0, len(trailCPs))
		for _, cp := range trailCPs {
			state := "pending"
			if hasLog && latestCPTrailID == rb.trailID {
				if cp.order < latestCPOrder {
					state = "reached"
				} else if cp.order == latestCPOrder {
					state = "current"
				}
			} else if !hasLog && cp.order == 1 {
				state = "current"
			}
			progress = append(progress, sarCheckpointStep{
				Name:  cp.name,
				Order: cp.order,
				State: state,
			})
		}

		checkedInLabel := "—"
		if rb.checkedInAt != nil {
			checkedInLabel = rb.checkedInAt.In(loc).Format("02 Jan 15:04 WIB")
		}
		latestAtLabel := ""
		if hasLog {
			latestAtLabel = latestCPTime.In(loc).Format("02 Jan 15:04 WIB")
		} else {
			latestCPName = "Basecamp (Check-In)"
		}

		teams = append(teams, sarTeamRow{
			BookingCode:          rb.code,
			LeaderName:           leaderName,
			MemberCount:          rb.memberCount,
			TrailName:            rb.trailName,
			TrailSlug:            rb.trailSlug,
			TrailStatus:          rb.trailStatus,
			ExpectedReturnAt:     expectedWIB.Format("02 Jan 2006 15:04 WIB"),
			expectedReturnRaw:    expectedWIB,
			CheckedInAt:          checkedInLabel,
			EmergencyName:        rb.emergencyName,
			EmergencyPhone:       rb.emergencyPhone,
			LatestCheckpointName: latestCPName,
			LatestCheckpointAt:   latestAtLabel,
			IsOverdue:            isOverdue,
			OverdueDuration:      formatOverdueDuration(wibNow, expectedWIB),
			EvacuationAlert:      evacAlert,
			Progress:             progress,
		})
	}

	sort.SliceStable(teams, func(i, j int) bool {
		pi := sarPriorityRank(teams[i])
		pj := sarPriorityRank(teams[j])
		if pi != pj {
			return pi < pj
		}
		return teams[i].expectedReturnRaw.Before(teams[j].expectedReturnRaw)
	})

	return sarBoardViewData{
		NowFormatted:     wibNow.Format("02 Jan 2006 15:04:05 WIB"),
		SelectedTrail:    trailFilter,
		OverdueOnly:      overdueOnly,
		TotalActive:      len(active),
		OverdueCount:     overdueCount,
		EvacuationCount:  evacuationCount,
		EvacuationTrails: evacTrails,
		Teams:            teams,
	}, nil
}

func sarPriorityRank(row sarTeamRow) int {
	if row.EvacuationAlert && row.IsOverdue {
		return 0
	}
	if row.IsOverdue {
		return 1
	}
	if row.EvacuationAlert {
		return 2
	}
	return 3
}

func formatOverdueDuration(nowWIB, deadlineWIB time.Time) string {
	if !deadlineWIB.Before(nowWIB) {
		return ""
	}
	diff := nowWIB.Sub(deadlineWIB)
	hours := int(diff.Hours())
	mins := int(diff.Minutes()) % 60
	if hours >= 24 {
		days := hours / 24
		remH := hours % 24
		return fmt.Sprintf("+%d hr %d jam", days, remH)
	}
	if hours > 0 {
		return fmt.Sprintf("+%d jam %d mnt", hours, mins)
	}
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("+%d mnt", mins)
}
