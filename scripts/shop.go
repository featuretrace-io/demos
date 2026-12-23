package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand/v2"
	"net"
	"net/http"
	"strings"
	"time"
)

// The sales report takes nine.
const answerWithin = 20 * time.Second

// newClient is an HTTP client that finds *.localhost on this machine, as
// browsers do: a local FeatureTrace serves each workspace on such a name.
func newClient(timeout time.Duration) *http.Client {
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	return &http.Client{Timeout: timeout, Transport: &http.Transport{
		MaxIdleConnsPerHost: 256,
		IdleConnTimeout:     30 * time.Second,
		ForceAttemptHTTP2:   true,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if host, port, err := net.SplitHostPort(addr); err == nil && strings.HasSuffix(host, ".localhost") {
				if _, err := net.DefaultResolver.LookupHost(ctx, host); err != nil {
					addr = net.JoinHostPort("127.0.0.1", port)
				}
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}}
}

// shop is the storefront, as everybody outside sees it. Nothing here names a
// feature or makes a trace id: nginx opens the trace and says which one it is.
type shop struct {
	base string
	http *http.Client
}

func openShop(base string) *shop {
	return &shop{base: strings.TrimRight(base, "/"), http: newClient(answerWithin)}
}

// answer is what came back from one request.
type answer struct {
	status  int // 0: nothing came back
	trace   string
	took    time.Duration
	message string // why not, when refused
}

func (a answer) ok() bool { return a.status >= 200 && a.status < 300 }

// send makes one request and reads the JSON answer into out.
func (s *shop) send(method, path string, header map[string]string, body, out any) answer {
	var payload io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return answer{message: err.Error()}
		}
		payload = bytes.NewReader(raw)
	}
	req, err := http.NewRequest(method, s.base+path, payload)
	if err != nil {
		return answer{message: err.Error()}
	}
	req.Header.Set("user-agent", "northline-shoppers")
	if body != nil {
		req.Header.Set("content-type", "application/json")
	}
	for name, value := range header {
		if value != "" {
			req.Header.Set(name, value)
		}
	}
	start := time.Now()
	res, err := s.http.Do(req)
	if err != nil {
		return answer{took: time.Since(start), message: err.Error()}
	}
	defer res.Body.Close()
	raw, err := io.ReadAll(res.Body)
	got := answer{status: res.StatusCode, trace: res.Header.Get("x-trace-id"), took: time.Since(start)}
	switch {
	case err != nil:
		return answer{trace: got.trace, took: got.took, message: err.Error()}
	case !got.ok():
		// The Go services answer {"error"}, Nest {"message"}, nginx a page.
		var refusal struct{ Error, Message string }
		if json.Unmarshal(raw, &refusal) == nil {
			got.message = refusal.Message
			if got.message == "" {
				got.message = refusal.Error
			}
		}
	case out != nil:
		if err := json.Unmarshal(raw, out); err != nil {
			got.message = "unreadable answer: " + err.Error()
		}
	}
	return got
}

type book struct {
	SKU        string `json:"sku"`
	Title      string `json:"title"`
	Author     string `json:"author"`
	PriceCents int    `json:"priceCents"`
	Limited    bool   `json:"limited"`
}

func (s *shop) books() ([]book, error) {
	var books []book
	got := s.send(http.MethodGet, "/api/books", nil, nil, &books)
	if !got.ok() || len(books) == 0 {
		return nil, fmt.Errorf("no shop at %s: %s. Is it up? (docker compose up -d; -base or BASE for another address)",
			s.base, got.why())
	}
	return books, nil
}

func (a answer) why() string {
	if a.status == 0 {
		return a.message
	}
	if a.message == "" {
		return fmt.Sprintf("answered %d", a.status)
	}
	return fmt.Sprintf("answered %d, %s", a.status, a.message)
}

// dashboard is where this shop's telemetry is looked at, without a last slash.
func (s *shop) dashboard() string {
	var config struct {
		Dashboard string `json:"dashboard"`
	}
	s.send(http.MethodGet, "/config.json", nil, nil, &config)
	return strings.TrimRight(config.Dashboard, "/")
}

// ── What can go wrong ───────────────────────────────────────────────

type fault struct {
	Mode  string  `json:"mode"`
	Share float64 `json:"share"`
	Only  string  `json:"only,omitempty"`
}

// incident is one of the shop's /incidents.json, which its page reads too.
type incident struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Service string `json:"service"`
	Fault   fault  `json:"fault"`
	What    string `json:"what"`
	Look    string `json:"look"`
	Page    string `json:"page"`
}

var faulty = []string{"accounts", "cart", "catalog", "inventory", "payments", "recommendations", "fulfilment"}

func (s *shop) incidents() ([]incident, error) {
	var all []incident
	if got := s.send(http.MethodGet, "/incidents.json", nil, nil, &all); !got.ok() || len(all) == 0 {
		return nil, fmt.Errorf("no incidents at %s: %s", s.base, got.why())
	}
	return all, nil
}

func (s *shop) breakIt(service string, f fault) error {
	if got := s.send(http.MethodPost, "/api/chaos/"+service, nil, f, nil); !got.ok() {
		return fmt.Errorf("could not set %s to %s: %s", service, f.Mode, got.why())
	}
	return nil
}

// repair turns every fault off.
func (s *shop) repair() error {
	var failed []string
	for _, service := range faulty {
		if err := s.breakIt(service, fault{Mode: "off", Share: 1}); err != nil {
			failed = append(failed, err.Error())
		}
	}
	if failed != nil {
		return fmt.Errorf("%s", strings.Join(failed, "\n"))
	}
	return nil
}

func pick[T any](from []T) T { return from[rand.IntN(len(from))] }

func chance(p float64) bool { return rand.Float64() < p }
