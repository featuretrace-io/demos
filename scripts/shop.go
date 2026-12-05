package main

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"
)

const inflightLimit = 64

var searches = []string{"", "le", "circe", "guin", "news", "kindred", "over"}

// counts is the status mix printed while traffic is running.
type counts struct {
	mu      sync.Mutex
	feature map[string]int
	class   map[string]int
}

func newCounts() *counts {
	return &counts{feature: map[string]int{}, class: map[string]int{}}
}

func (c *counts) add(feature string, status int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.feature[feature]++
	c.class[bucket(status)]++
}

func (c *counts) snapshot() (map[string]int, map[string]int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return copyMap(c.feature), copyMap(c.class)
}

func copyMap(in map[string]int) map[string]int {
	out := make(map[string]int, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func bucket(status int) string {
	switch {
	case status == 0:
		return "err"
	case status >= 200 && status < 300:
		return "2xx"
	case status >= 400 && status < 500:
		return "4xx"
	case status >= 500:
		return "5xx"
	default:
		return fmt.Sprintf("%d", status)
	}
}

func traceID() string {
	var b [16]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// call performs one shop request and returns its HTTP status. A transport
// failure is status 0. The caller supplies the trace, so the dashboard can
// line the services up.
func call(client *http.Client, base, feature, method, path string, body any) (int, []byte, error) {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, base+path, payload)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("x-trace-id", traceID())
	req.Header.Set("x-feature", feature)
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	if err != nil {
		return res.StatusCode, nil, err
	}
	return res.StatusCode, raw, nil
}

func loadSKUs(base string) ([]string, error) {
	client := &http.Client{Timeout: 5 * time.Second}
	status, raw, err := call(client, base, "browse-catalog", http.MethodGet, "/api/books", nil)
	if err != nil {
		return nil, fmt.Errorf("could not load the catalog from %s: %w", base, err)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("could not load the catalog from %s: %d", base, status)
	}
	var books []struct {
		SKU string `json:"sku"`
	}
	if err := json.Unmarshal(raw, &books); err != nil {
		return nil, fmt.Errorf("catalog %s: %w", base, err)
	}
	skus := make([]string, 0, len(books))
	for _, book := range books {
		if book.SKU != "" {
			skus = append(skus, book.SKU)
		}
	}
	if len(skus) == 0 {
		return nil, fmt.Errorf("catalog at %s is empty", base)
	}
	return skus, nil
}

func one(client *http.Client, base, feature string, skus []string, n int) int {
	switch feature {
	case "browse-catalog":
		status, _, _ := call(client, base, feature, http.MethodGet, "/api/books", nil)
		return status
	case "search-books":
		q := url.QueryEscape(searches[n%len(searches)])
		status, _, _ := call(client, base, feature, http.MethodGet, "/api/books/search?q="+q, nil)
		return status
	default:
		body := map[string]any{
			"email": fmt.Sprintf("reader%d@northline.example", n%10000),
			"sku":   skus[n%len(skus)],
			"qty":   1,
		}
		status, _, _ := call(client, base, feature, http.MethodPost, "/api/orders", body)
		return status
	}
}

// runLoad sends the three lanes until seconds elapse. In-flight calls are
// capped, so a slow acquirer lowers the achieved checkout rate: each client waits.
func runLoad(base string, seconds, browse, search, checkout float64) (*counts, error) {
	skus, err := loadSKUs(base)
	if err != nil {
		return nil, err
	}
	client := &http.Client{Timeout: 8 * time.Second}
	stats := newCounts()
	sem := make(chan struct{}, inflightLimit)
	stop := time.Now().Add(time.Duration(seconds * float64(time.Second)))

	fmt.Printf("traffic → %s for %.0fs (browse %g/s, search %g/s, checkout %g/s)\n",
		base, seconds, browse, search, checkout)

	var lanes sync.WaitGroup
	start := time.Now()
	for _, lane := range []struct {
		feature string
		rps     float64
	}{
		{"browse-catalog", browse},
		{"search-books", search},
		{"checkout", checkout},
	} {
		lanes.Add(1)
		go func(feature string, rps float64) {
			defer lanes.Done()
			drive(client, base, feature, rps, stop, skus, stats, sem)
		}(lane.feature, lane.rps)
	}

	done := make(chan struct{})
	go func() {
		lanes.Wait()
		close(done)
	}()

	ticker := time.NewTicker(5 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-done:
			printMix(stats, seconds)
			return stats, nil
		case <-ticker.C:
			elapsed := time.Since(start).Seconds()
			if elapsed > seconds {
				elapsed = seconds
			}
			printMix(stats, elapsed)
		}
	}
}

func drive(client *http.Client, base, feature string, rps float64, stop time.Time, skus []string, stats *counts, sem chan struct{}) {
	if rps <= 0 {
		return
	}
	period := time.Duration(float64(time.Second) / rps)
	next := time.Now()
	var workers sync.WaitGroup
	for n := 1; time.Now().Before(stop); n++ {
		sem <- struct{}{}
		ticket := n
		workers.Add(1)
		go func() {
			defer workers.Done()
			defer func() { <-sem }()
			stats.add(feature, one(client, base, feature, skus, ticket))
		}()
		next = next.Add(period)
		if delay := time.Until(next); delay > 0 {
			time.Sleep(delay)
		} else {
			next = time.Now()
		}
	}
	workers.Wait()
}

func printMix(stats *counts, elapsed float64) {
	features, classes := stats.snapshot()
	sent := 0
	for _, n := range features {
		sent += n
	}
	fmt.Printf("%5.0fs  sent=%d  2xx=%d 4xx=%d 5xx=%d err=%d\n",
		elapsed, sent, classes["2xx"], classes["4xx"], classes["5xx"], classes["err"])
}

func printDone(stats *counts) {
	features, classes := stats.snapshot()
	names := make([]string, 0, len(features))
	for name := range features {
		names = append(names, name)
	}
	sort.Strings(names)
	parts := make([]string, 0, len(names))
	for _, name := range names {
		parts = append(parts, fmt.Sprintf("%s=%d", name, features[name]))
	}
	fmt.Println("done", strings.Join(parts, " "))
	fmt.Printf("      2xx=%d 4xx=%d 5xx=%d err=%d\n",
		classes["2xx"], classes["4xx"], classes["5xx"], classes["err"])
}

func setChaos(base, path, mode string) error {
	client := &http.Client{Timeout: 5 * time.Second}
	status, raw, err := call(client, base, "ops", http.MethodPost, path, map[string]string{"mode": mode})
	if err != nil {
		return fmt.Errorf("POST %s mode=%s failed: %w", path, mode, err)
	}
	if status >= 300 {
		return fmt.Errorf("POST %s mode=%s failed: %d %s", path, mode, status, strings.TrimSpace(string(raw)))
	}
	return nil
}

func applyChaos(base string, modes map[string]string) error {
	if err := setChaos(base, "/api/chaos/payments", modes["payments"]); err != nil {
		return err
	}
	if err := setChaos(base, "/api/chaos/inventory", modes["inventory"]); err != nil {
		return err
	}
	return setChaos(base, "/api/chaos/catalog", modes["catalog"])
}
