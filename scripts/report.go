package main

import (
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// The steps of the shop's funnel, from looking to paying.
const (
	sawABook = iota
	filledACart
	triedToPay
	paid
	steps
)

const keepFailures = 5

// report is what the shoppers met, counted on their side of the door. The
// same numbers should show up in FeatureTrace, which counts on the other.
type report struct {
	mu       sync.Mutex
	actions  map[string]*tally
	funnel   [steps]int // visitors who got there
	visits   int
	inside   int
	checkout map[string]int
	cents    int
	failures []failure
}

// failure is a request that broke, with its trace.
type failure struct {
	action string
	answer
}

type tally struct {
	ok, refused, failed int
	took                []time.Duration
}

func (t *tally) sent() int { return t.ok + t.refused + t.failed }

func newReport() *report {
	return &report{actions: map[string]*tally{}, checkout: map[string]int{}}
}

func (r *report) arrived() { r.mu.Lock(); r.visits++; r.inside++; r.mu.Unlock() }
func (r *report) left()    { r.mu.Lock(); r.inside--; r.mu.Unlock() }

func (r *report) step(step int) { r.mu.Lock(); r.funnel[step]++; r.mu.Unlock() }

func (r *report) add(action string, got answer) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := r.actions[action]
	if t == nil {
		t = &tally{}
		r.actions[action] = t
	}
	// A run may last for days: the latest answers are enough for a percentile.
	if len(t.took) >= 5000 {
		t.took = t.took[2500:]
	}
	t.took = append(t.took, got.took)
	switch {
	case got.ok():
		t.ok++
	case got.status >= 400 && got.status < 500:
		t.refused++
	default:
		t.failed++
		r.failures = append(r.failures, failure{action, got})
		if len(r.failures) > keepFailures {
			r.failures = r.failures[1:]
		}
	}
}

// ended counts how a checkout ended, in the shop's own words.
func (r *report) ended(got answer, cents int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cents += cents
	if !got.ok() {
		r.checkout[got.why()]++
	}
}

func (r *report) line(after time.Duration) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var all tally
	for _, t := range r.actions {
		all.ok, all.refused, all.failed = all.ok+t.ok, all.refused+t.refused, all.failed+t.failed
	}
	return fmt.Sprintf("%6s  %3d in the shop  %5d requests (%.1f/s)  %3d orders  %3d refused  %3d failed",
		after.Round(time.Second), r.inside, all.sent(), float64(all.sent())/max(after.Seconds(), 1),
		r.funnel[paid], all.refused, all.failed)
}

func (r *report) print(dashboard string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	names := make([]string, 0, len(r.actions))
	for name := range r.actions {
		names = append(names, name)
	}
	sort.Strings(names)
	fmt.Printf("\n%-18s %7s %7s %8s %7s %8s %8s\n", "", "sent", "ok", "refused", "failed", "p50", "p95")
	for _, name := range names {
		t := r.actions[name]
		slices.Sort(t.took)
		fmt.Printf("%-18s %7d %7d %8d %7d %8s %8s\n", name, t.sent(), t.ok, t.refused, t.failed,
			percentile(t.took, 0.50), percentile(t.took, 0.95))
	}

	fmt.Printf("\n%d visits: %d opened a book, %d filled a cart, %d went to pay, %d paid ($%.2f)\n", r.visits,
		r.funnel[sawABook], r.funnel[filledACart], r.funnel[triedToPay], r.funnel[paid], float64(r.cents)/100)
	if len(r.checkout) > 0 {
		reasons := make([]string, 0, len(r.checkout))
		for reason := range r.checkout {
			reasons = append(reasons, reason)
		}
		sort.Slice(reasons, func(i, j int) bool {
			a, b := reasons[i], reasons[j]
			return r.checkout[a] > r.checkout[b] || (r.checkout[a] == r.checkout[b] && a < b)
		})
		fmt.Println("checkouts that did not end in an order:")
		for _, reason := range reasons {
			fmt.Printf("%5d  %s\n", r.checkout[reason], reason)
		}
	}
	if len(r.failures) > 0 {
		fmt.Println("latest failures, each one a kept trace:")
		for _, f := range r.failures {
			fmt.Printf("  %-16s %s\n  %-16s %s\n", f.action, f.why(), "", traceLink(dashboard, f.trace))
		}
	}
}

func percentile(sorted []time.Duration, p float64) string {
	if len(sorted) == 0 {
		return "-"
	}
	at := sorted[min(int(p*float64(len(sorted))), len(sorted)-1)]
	if at < 10*time.Millisecond {
		return at.Round(100 * time.Microsecond).String()
	}
	return at.Round(time.Millisecond).String()
}

func traceLink(dashboard, trace string) string {
	if dashboard == "" || trace == "" {
		return strings.TrimSpace("trace " + trace)
	}
	return dashboard + "/logs?trace_id=" + trace
}
