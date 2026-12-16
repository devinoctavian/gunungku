package loadtest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

// Config configures a concurrent "war kuota" HTTP load test against a GunungKu server or ALB.
type Config struct {
	BaseURL           string
	Email             string
	Password          string
	TrailSlug         string
	ClimbDate         string
	ExitDate          string
	Concurrency       int
	MembersPerBooking int
}

// Result summarizes outcomes, node routing distribution, and latency from a load test run.
type Result struct {
	TotalRequests    int
	CreatedCount     int
	ConflictCount    int
	OtherCount       int
	BookingCodes     []string
	NodeDistribution map[string]int
	Duration         time.Duration
	MinLatencyMS     float64
	AvgLatencyMS     float64
	MaxLatencyMS     float64
}

// Run logs in once to obtain a stateless JWT session cookie, then fires Concurrency
// simultaneous booking requests released behind a start barrier.
func Run(ctx context.Context, cfg Config) (*Result, error) {
	baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	if baseURL == "" {
		return nil, fmt.Errorf("BaseURL is required")
	}
	if cfg.Concurrency < 1 {
		return nil, fmt.Errorf("Concurrency must be >= 1")
	}
	if cfg.MembersPerBooking < 1 || cfg.MembersPerBooking > 10 {
		return nil, fmt.Errorf("MembersPerBooking must be between 1 and 10")
	}
	exitDate := cfg.ExitDate
	if exitDate == "" {
		exitDate = cfg.ClimbDate
	}

	client := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	sessionCookie, err := loginCookie(ctx, client, baseURL, cfg.Email, cfg.Password)
	if err != nil {
		return nil, err
	}

	startGate := make(chan struct{})
	var wg sync.WaitGroup
	var mu sync.Mutex

	res := &Result{
		TotalRequests:    cfg.Concurrency,
		NodeDistribution: make(map[string]int),
	}
	var latencies []float64

	startedAt := time.Now()
	for i := 0; i < cfg.Concurrency; i++ {
		wg.Add(1)
		go func(workerIdx int) {
			defer wg.Done()
			form := url.Values{
				"trail_slug":              {cfg.TrailSlug},
				"climb_date":              {cfg.ClimbDate},
				"exit_date":               {exitDate},
				"emergency_contact_name":  {"Kontak Darurat Loadtest"},
				"emergency_contact_phone": {"081200009999"},
			}
			for m := 0; m < cfg.MembersPerBooking; m++ {
				form.Add("member_name", fmt.Sprintf("Pendaki LT %02d-%02d", workerIdx+1, m+1))
				form.Add("member_identity", fmt.Sprintf("320101%04d%06d", workerIdx+1, m+1))
				form.Add("member_phone", fmt.Sprintf("0812%04d%04d", workerIdx+1, m+1))
			}

			req, reqErr := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/bookings", strings.NewReader(form.Encode()))
			if reqErr != nil {
				mu.Lock()
				res.OtherCount++
				mu.Unlock()
				return
			}
			req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			req.Header.Set("Accept", "application/json")
			req.AddCookie(sessionCookie)

			<-startGate
			reqStart := time.Now()
			resp, doErr := client.Do(req)
			elapsedMS := float64(time.Since(reqStart).Microseconds()) / 1000.0
			if doErr != nil {
				mu.Lock()
				res.OtherCount++
				latencies = append(latencies, elapsedMS)
				mu.Unlock()
				return
			}
			defer resp.Body.Close()

			node := resp.Header.Get("X-GunungKu-Node")
			if node == "" {
				node = "unknown"
			}

			var payload struct {
				BookingCode string `json:"booking_code"`
			}
			_ = json.NewDecoder(resp.Body).Decode(&payload)

			mu.Lock()
			latencies = append(latencies, elapsedMS)
			res.NodeDistribution[node]++
			switch resp.StatusCode {
			case http.StatusCreated:
				res.CreatedCount++
				if payload.BookingCode != "" {
					res.BookingCodes = append(res.BookingCodes, payload.BookingCode)
				}
			case http.StatusConflict:
				res.ConflictCount++
			default:
				res.OtherCount++
			}
			mu.Unlock()
		}(i)
	}

	close(startGate)
	wg.Wait()
	res.Duration = time.Since(startedAt)

	sort.Strings(res.BookingCodes)
	if len(latencies) > 0 {
		minL, maxL, sumL := latencies[0], latencies[0], 0.0
		for _, l := range latencies {
			if l < minL {
				minL = l
			}
			if l > maxL {
				maxL = l
			}
			sumL += l
		}
		res.MinLatencyMS = minL
		res.MaxLatencyMS = maxL
		res.AvgLatencyMS = sumL / float64(len(latencies))
	}

	return res, nil
}

func loginCookie(ctx context.Context, client *http.Client, baseURL, email, password string) (*http.Cookie, error) {
	form := url.Values{
		"email":    {email},
		"password": {password},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/login", strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("build login request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()

	for _, c := range resp.Cookies() {
		if c.Name == "gunungku_session" && c.Value != "" {
			return c, nil
		}
	}
	return nil, fmt.Errorf("login did not return gunungku_session cookie (status %d)", resp.StatusCode)
}
