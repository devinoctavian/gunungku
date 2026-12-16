package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"sort"
	"time"

	"github.com/devinoctavian/gunungku/internal/config"
	"github.com/devinoctavian/gunungku/internal/loadtest"
)

func main() {
	tomorrow := time.Now().In(config.WIBLocation()).AddDate(0, 0, 1).Format("2006-01-02")

	baseURL := flag.String("url", "http://127.0.0.1:8080", "Target GunungKu URL or AWS ALB endpoint")
	trail := flag.String("trail", "gunung-putri", "Target trail slug")
	climbDate := flag.String("date", tomorrow, "Climb date (YYYY-MM-DD WIB)")
	exitDate := flag.String("exit", "", "Exit date (YYYY-MM-DD WIB, defaults to -date)")
	concurrency := flag.Int("n", 30, "Number of concurrent booking goroutines")
	members := flag.Int("members", 2, "Members per booking request (1-10)")
	email := flag.String("email", "pendaki@gunungku.id", "Demo hiker email")
	password := flag.String("password", "gunungku-hiker", "Demo hiker password")
	flag.Parse()

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	res, err := loadtest.Run(ctx, loadtest.Config{
		BaseURL:           *baseURL,
		Email:             *email,
		Password:          *password,
		TrailSlug:         *trail,
		ClimbDate:         *climbDate,
		ExitDate:          *exitDate,
		Concurrency:       *concurrency,
		MembersPerBooking: *members,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "loadtest failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Printf("GunungKu War-Kuota Load Test Summary\n")
	fmt.Printf("Target      : %s (trail=%s, date=%s, members=%d)\n", *baseURL, *trail, *climbDate, *members)
	fmt.Printf("Concurrency : %d requests in %s\n", res.TotalRequests, res.Duration.Round(time.Millisecond))
	fmt.Printf("201 Created : %d\n", res.CreatedCount)
	fmt.Printf("409 Conflict: %d\n", res.ConflictCount)
	fmt.Printf("Other/Error : %d\n", res.OtherCount)
	fmt.Printf("Latency (ms): min=%.2f avg=%.2f max=%.2f\n", res.MinLatencyMS, res.AvgLatencyMS, res.MaxLatencyMS)

	if len(res.BookingCodes) > 0 {
		fmt.Printf("Confirmed   : %v\n", res.BookingCodes)
	}

	nodes := make([]string, 0, len(res.NodeDistribution))
	for k := range res.NodeDistribution {
		nodes = append(nodes, k)
	}
	sort.Strings(nodes)
	fmt.Printf("EC2 Nodes   :")
	for _, n := range nodes {
		fmt.Printf(" %s=%d", n, res.NodeDistribution[n])
	}
	fmt.Println()

	if res.OtherCount > 0 {
		os.Exit(1)
	}
}
