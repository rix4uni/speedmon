package main

import (
	"context"
	"encoding/csv"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"sort"
	"strings"
	"time"

	"github.com/showwin/speedtest-go/speedtest"
)

// ANSI color codes
const (
	colorReset  = "\033[0m"
	colorRed    = "\033[31m"
	colorGreen  = "\033[32m"
	colorYellow = "\033[33m"
	colorCyan   = "\033[36m"
	colorBold   = "\033[1m"
	colorDim    = "\033[2m"
)

// TestResult holds the data from a single speed test
type TestResult struct {
	Timestamp    time.Time
	DownloadMbps float64
	UploadMbps   float64
	LatencyMs    float64
	JitterMs     float64
	ServerName   string
	Status       string // "OK" or "SLOW"
}

var (
	expectedSpeed float64
	intervalMin   int
	csvFile       = "speed_results.csv"
	results       []TestResult
	startTime     time.Time
)

func main() {
	flag.Float64Var(&expectedSpeed, "speed", 200, "Expected plan speed in Mbps")
	flag.IntVar(&intervalMin, "interval", 10, "Interval between tests in minutes")
	flag.StringVar(&csvFile, "output", "speed_results.csv", "Output CSV file path")
	flag.Parse()

	startTime = time.Now()

	// Load existing results from CSV if the file exists
	loadExistingResults()

	fmt.Printf("\n%s%s=========================================================%s\n", colorBold, colorCyan, colorReset)
	fmt.Printf("%s  WiFi Speed Monitor (speedmon)%s\n", colorBold, colorReset)
	fmt.Printf("  Plan Speed : %s%.0f Mbps%s\n", colorYellow, expectedSpeed, colorReset)
	fmt.Printf("  Interval   : %s%d minutes%s\n", colorYellow, intervalMin, colorReset)
	fmt.Printf("  CSV Output : %s%s%s\n", colorYellow, csvFile, colorReset)
	fmt.Printf("  Started    : %s%s%s\n", colorYellow, startTime.Format("2006-01-02 15:04:05"), colorReset)
	fmt.Printf("%s%s=========================================================%s\n\n", colorBold, colorCyan, colorReset)

	// Fetch ISP info once at startup
	printISPInfo()

	// Handle Ctrl+C gracefully
	ctx, cancel := context.WithCancel(context.Background())
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	go func() {
		<-sigCh
		fmt.Printf("\n\n%s%sReceived interrupt, printing final summary...%s\n\n", colorBold, colorYellow, colorReset)
		printSummary()
		cancel()
	}()

	// Run first test immediately
	runSpeedTest()
	displayTable()

	// Then run on interval
	ticker := time.NewTicker(time.Duration(intervalMin) * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Printf("%sMonitoring stopped. Results saved to %s%s\n", colorCyan, csvFile, colorReset)
			return
		case <-ticker.C:
			runSpeedTest()
			displayTable()
		}
	}
}

func printISPInfo() {
	fmt.Printf("%sFetching ISP info...%s\n", colorDim, colorReset)
	client := speedtest.New()
	user, err := client.FetchUserInfo()
	if err != nil {
		fmt.Printf("%sWarning: Could not fetch ISP info: %v%s\n", colorYellow, err, colorReset)
		return
	}
	fmt.Printf("  ISP : %s%s%s\n", colorCyan, user.Isp, colorReset)
	fmt.Printf("  IP  : %s%s%s\n", colorCyan, user.IP, colorReset)
	fmt.Println()
}

func runSpeedTest() {
	testNum := len(results) + 1
	fmt.Printf("%s[Test #%d]%s Running speed test at %s ...\n",
		colorBold, testNum, colorReset, time.Now().Format("15:04:05"))

	client := speedtest.New()

	// Fetch server list (sorted by distance)
	fmt.Printf("  Finding best server...")
	serverList, err := client.FetchServers()
	if err != nil {
		fmt.Printf("\n  %sError fetching servers: %v%s\n", colorRed, err, colorReset)
		return
	}
	if len(serverList) == 0 {
		fmt.Printf("\n  %sNo servers available%s\n", colorRed, colorReset)
		return
	}

	// Pick the closest server
	server := serverList[0]
	fmt.Printf(" %s%s%s\n", colorCyan, server.Name+" - "+server.Sponsor, colorReset)

	// Ping test
	fmt.Printf("  Testing latency...")
	err = server.PingTestContext(ctx(), func(latency time.Duration) {})
	if err != nil {
		fmt.Printf(" %sfailed: %v%s\n", colorRed, err, colorReset)
	} else {
		fmt.Printf(" %s%.2f ms%s\n", colorGreen, float64(server.Latency.Microseconds())/1000.0, colorReset)
	}

	// Download test
	fmt.Printf("  Testing download...")
	err = server.DownloadTestContext(ctx())
	if err != nil {
		fmt.Printf(" %sfailed: %v%s\n", colorRed, err, colorReset)
	} else {
		fmt.Printf(" %s%.2f Mbps%s\n", colorGreen, server.DLSpeed.Mbps(), colorReset)
	}

	// Upload test
	fmt.Printf("  Testing upload...")
	err = server.UploadTestContext(ctx())
	if err != nil {
		fmt.Printf(" %sfailed: %v%s\n", colorRed, err, colorReset)
	} else {
		fmt.Printf(" %s%.2f Mbps%s\n", colorGreen, server.ULSpeed.Mbps(), colorReset)
	}

	// Determine jitter from latency (use Jitter field if available, else 0)
	jitterMs := float64(server.Jitter.Microseconds()) / 1000.0

	// Build result
	dlSpeed := server.DLSpeed.Mbps()
	ulSpeed := server.ULSpeed.Mbps()
	latencyMs := float64(server.Latency.Microseconds()) / 1000.0

	status := "OK"
	if dlSpeed < expectedSpeed {
		status = "SLOW"
	}

	result := TestResult{
		Timestamp:    time.Now(),
		DownloadMbps: dlSpeed,
		UploadMbps:   ulSpeed,
		LatencyMs:    latencyMs,
		JitterMs:     jitterMs,
		ServerName:   server.Name + " - " + server.Sponsor,
		Status:       status,
	}

	results = append(results, result)
	appendToCSV(result)

	fmt.Println()
}

func ctx() context.Context {
	c, _ := context.WithTimeout(context.Background(), 60*time.Second)
	return c
}

func displayTable() {
	// Sort results by download speed ascending (slowest first)
	sorted := make([]TestResult, len(results))
	copy(sorted, results)
	sort.Slice(sorted, func(i, j int) bool {
		return sorted[i].DownloadMbps < sorted[j].DownloadMbps
	})

	// Clear screen
	fmt.Print("\033[2J\033[H")

	// Header
	fmt.Printf("%s%s=============================================================================%s\n", colorBold, colorCyan, colorReset)
	fmt.Printf("%s  WiFi Speed Monitor%s | Plan: %s%.0f Mbps%s | Interval: %s%d min%s\n",
		colorBold, colorReset, colorYellow, expectedSpeed, colorReset, colorYellow, intervalMin, colorReset)
	fmt.Printf("  Started: %s%s%s | Tests: %s%d%s\n",
		colorDim, startTime.Format("2006-01-02 15:04:05"), colorReset, colorYellow, len(results), colorReset)
	fmt.Printf("%s%s=============================================================================%s\n", colorBold, colorCyan, colorReset)

	// Table header
	fmt.Printf("%s%-4s | %-19s | %11s | %11s | %9s | %9s | %s%s\n",
		colorBold, "#", "Time", "Download", "Upload", "Ping", "Jitter", "Status", colorReset)
	fmt.Printf("%s%s%s\n", colorDim, strings.Repeat("-", 85), colorReset)

	// Table rows
	for i, r := range sorted {
		statusColor := colorGreen
		statusText := "  OK  "
		if r.Status == "SLOW" {
			statusColor = colorRed
			statusText = " SLOW "
		}

		rowColor := ""
		if r.Status == "SLOW" {
			rowColor = colorRed
		}

		fmt.Printf("%s%-4d%s | %-19s | %8.2f Mbps | %8.2f Mbps | %6.1f ms | %6.1f ms | %s%s%s%s\n",
			rowColor, i+1, colorReset,
			r.Timestamp.Format("2006-01-02 15:04:05"),
			r.DownloadMbps,
			r.UploadMbps,
			r.LatencyMs,
			r.JitterMs,
			statusColor, statusText, colorReset,
			"",
		)
	}

	fmt.Printf("%s%s%s\n", colorDim, strings.Repeat("-", 85), colorReset)

	// Summary
	printSummary()

	// Next test info
	nextTest := time.Now().Add(time.Duration(intervalMin) * time.Minute)
	fmt.Printf("\n%sNext test at: %s (press Ctrl+C to stop)%s\n",
		colorDim, nextTest.Format("15:04:05"), colorReset)
}

func printSummary() {
	if len(results) == 0 {
		return
	}

	var totalDL, totalUL, minDL, maxDL float64
	slowCount := 0
	minDL = math.MaxFloat64
	maxDL = 0

	for _, r := range results {
		totalDL += r.DownloadMbps
		totalUL += r.UploadMbps
		if r.DownloadMbps < minDL {
			minDL = r.DownloadMbps
		}
		if r.DownloadMbps > maxDL {
			maxDL = r.DownloadMbps
		}
		if r.Status == "SLOW" {
			slowCount++
		}
	}

	avgDL := totalDL / float64(len(results))
	avgUL := totalUL / float64(len(results))
	slowPct := float64(slowCount) / float64(len(results)) * 100

	fmt.Printf("\n%s%s  SUMMARY%s\n", colorBold, colorCyan, colorReset)
	fmt.Printf("  Avg Download : %s%.2f Mbps%s\n", speedColor(avgDL), avgDL, colorReset)
	fmt.Printf("  Avg Upload   : %.2f Mbps\n", avgUL)
	fmt.Printf("  Min Download : %s%.2f Mbps%s\n", speedColor(minDL), minDL, colorReset)
	fmt.Printf("  Max Download : %s%.2f Mbps%s\n", speedColor(maxDL), maxDL, colorReset)
	fmt.Printf("  Tests Below  : %s%d / %d (%.1f%%)%s\n",
		slowCountColor(slowCount), slowCount, len(results), slowPct, colorReset)
	fmt.Printf("  Total Tests  : %d\n", len(results))
	fmt.Printf("  Duration     : %s\n", time.Since(startTime).Round(time.Second))
}

func speedColor(mbps float64) string {
	if mbps < expectedSpeed {
		return colorRed
	}
	return colorGreen
}

func slowCountColor(count int) string {
	if count > 0 {
		return colorRed
	}
	return colorGreen
}

func appendToCSV(r TestResult) {
	isNew := false
	if _, err := os.Stat(csvFile); os.IsNotExist(err) {
		isNew = true
	}

	f, err := os.OpenFile(csvFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		fmt.Printf("%sWarning: Could not open CSV file: %v%s\n", colorYellow, err, colorReset)
		return
	}
	defer f.Close()

	w := csv.NewWriter(f)
	defer w.Flush()

	if isNew {
		w.Write([]string{
			"Timestamp",
			"Download (Mbps)",
			"Upload (Mbps)",
			"Latency (ms)",
			"Jitter (ms)",
			"Server",
			"Status",
		})
	}

	w.Write([]string{
		r.Timestamp.Format("2006-01-02 15:04:05"),
		fmt.Sprintf("%.2f", r.DownloadMbps),
		fmt.Sprintf("%.2f", r.UploadMbps),
		fmt.Sprintf("%.2f", r.LatencyMs),
		fmt.Sprintf("%.2f", r.JitterMs),
		r.ServerName,
		r.Status,
	})
}

func loadExistingResults() {
	f, err := os.Open(csvFile)
	if err != nil {
		// File doesn't exist yet, that's fine
		return
	}
	defer f.Close()

	reader := csv.NewReader(f)
	records, err := reader.ReadAll()
	if err != nil {
		fmt.Printf("%sWarning: Could not read existing CSV: %v%s\n", colorYellow, err, colorReset)
		return
	}

	// Skip header row
	for i, record := range records {
		if i == 0 {
			continue
		}
		if len(record) < 7 {
			continue
		}

		ts, err := time.Parse("2006-01-02 15:04:05", record[0])
		if err != nil {
			continue
		}

		dl := parseFloat(record[1])
		ul := parseFloat(record[2])
		lat := parseFloat(record[3])
		jit := parseFloat(record[4])

		results = append(results, TestResult{
			Timestamp:    ts,
			DownloadMbps: dl,
			UploadMbps:   ul,
			LatencyMs:    lat,
			JitterMs:     jit,
			ServerName:   record[5],
			Status:       record[6],
		})
	}

	if len(results) > 0 {
		fmt.Printf("  %sLoaded %d previous results from %s%s\n\n", colorCyan, len(results), csvFile, colorReset)
	}
}

func parseFloat(s string) float64 {
	var f float64
	fmt.Sscanf(s, "%f", &f)
	return f
}
