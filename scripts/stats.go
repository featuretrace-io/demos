package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strings"
	"time"
)

func runStats(args []string) error {
	fs := flag.NewFlagSet("stats", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: go run ./scripts stats [flags]\n\nPrint FeatureTrace Agent keep/drop counters until interrupted.\n\n")
		fs.PrintDefaults()
	}
	base := fs.String("base", env("STATS", "http://localhost:4318"), "FeatureTrace Agent origin")
	interval := fs.Float64("interval", 2, "seconds between reads")
	fs.Parse(args)

	url := strings.TrimRight(*base, "/") + "/stats"
	client := &http.Client{Timeout: 3 * time.Second}
	wait := time.Duration(*interval * float64(time.Second))
	previous := ""
	for {
		line, err := readStats(client, url)
		if err != nil {
			fmt.Printf("stats unavailable: %s\n", err)
		} else if line != previous {
			fmt.Println(line)
			previous = line
		}
		time.Sleep(wait)
	}
}

func readStats(client *http.Client, url string) (string, error) {
	res, err := client.Get(url)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("%s", res.Status)
	}
	var stats struct {
		LogsKept        int64            `json:"logs_kept"`
		LogsDropped     int64            `json:"logs_dropped"`
		BytesSavedRatio float64          `json:"bytes_saved_ratio"`
		KeptByReason    map[string]int64 `json:"kept_by_reason"`
	}
	if err := json.NewDecoder(res.Body).Decode(&stats); err != nil {
		return "", err
	}
	names := make([]string, 0, len(stats.KeptByReason))
	for name := range stats.KeptByReason {
		names = append(names, name)
	}
	sort.Strings(names)
	reasons := make([]string, 0, len(names))
	for _, name := range names {
		reasons = append(reasons, fmt.Sprintf("%s=%d", name, stats.KeptByReason[name]))
	}
	return fmt.Sprintf("kept=%d dropped=%d saved=%.1f%%  %s",
		stats.LogsKept, stats.LogsDropped, stats.BytesSavedRatio*100, strings.Join(reasons, " ")), nil
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
