package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"
)

// agentStats is what the agent says about itself at /stats.
type agentStats struct {
	TracesReceived int64            `json:"traces_received"`
	TracesKept     int64            `json:"traces_kept"`
	TracesDropped  int64            `json:"traces_dropped"`
	Saved          float64          `json:"bytes_saved_ratio"`
	KeptByReason   map[string]int64 `json:"kept_by_reason"`
	ExportErrors   int64            `json:"export_errors"`
}

func readStats(client *http.Client, base string) (agentStats, error) {
	var stats agentStats
	res, err := client.Get(strings.TrimRight(base, "/") + "/stats")
	if err != nil {
		return stats, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return stats, fmt.Errorf("/stats answered %s", res.Status)
	}
	return stats, json.NewDecoder(res.Body).Decode(&stats)
}

func (s agentStats) String() string {
	by := s.KeptByReason
	names := make([]string, 0, len(by))
	for name := range by {
		names = append(names, name)
	}
	sort.Slice(names, func(i, j int) bool { return by[names[i]] > by[names[j]] })
	reasons := make([]string, 0, len(names))
	for _, name := range names {
		reasons = append(reasons, fmt.Sprintf("%s %d", name, by[name]))
	}
	return fmt.Sprintf("%6d traces  %5d kept  %5d dropped  %4.1f%% of the bytes saved   lines kept: %s",
		s.TracesReceived, s.TracesKept, s.TracesDropped, s.Saved*100, strings.Join(reasons, ", "))
}

func agentAddress() string { return env("STATS", "http://localhost:4318") }

func runStats(ctx context.Context, args []string) error {
	fs := newFlags("stats", "[flags]", "What the FeatureTrace Agent keeps and drops, a line per change, until stopped.")
	base := fs.String("agent", agentAddress(), "the agent's address")
	every := fs.Float64("interval", 2, "seconds between two looks")
	if err := onlyFlags(fs, args); err != nil {
		return err
	}
	client := newClient(3 * time.Second)
	last := ""
	for {
		stats, err := readStats(client, *base)
		now := stats.String()
		if err != nil {
			now = "no answer from the agent: " + err.Error()
		}
		if now != last {
			fmt.Println(now)
			last = now
		}
		if !pause(ctx, time.Duration(*every*float64(time.Second))) {
			return nil
		}
	}
}
