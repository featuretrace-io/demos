package shopkit

import (
	"math/rand/v2"
	"net/http"
	"slices"
	"strings"
	"sync"

	"featuretrace.io/sdk"
)

// Off is the mode of a healthy service.
const Off = "off"

// Faults is what is wrong with a service right now. The storefront's buttons
// and the load script set it, so everyone meets the same incident, the way a
// downstream outage behaves.
type Faults struct {
	modes []string

	mu      sync.Mutex
	current Fault
}

// Fault is one incident: how it fails, for which share of the requests, and
// (for a service that knows several kinds) for which kind only.
type Fault struct {
	Mode  string  `json:"mode"`
	Share float64 `json:"share"`
	Only  string  `json:"only,omitempty"`
}

// NewFaults knows the ways a service can fail, besides Off.
func NewFaults(modes ...string) *Faults {
	return &Faults{modes: modes, current: Fault{Mode: Off, Share: 1}}
}

// Strikes is the mode that hits this request, or Off. kind is what Only is
// compared with, such as a card brand.
func (f *Faults) Strikes(kind string) string {
	f.mu.Lock()
	now := f.current
	f.mu.Unlock()
	if now.Mode == Off || (now.Only != "" && now.Only != kind) || rand.Float64() >= now.Share {
		return Off
	}
	return now.Mode
}

// Routes adds GET and POST /chaos to mux.
func (f *Faults) Routes(mux *http.ServeMux, logger *sdk.Logger) {
	mux.Handle("GET /chaos", sdk.Feature("ops", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		f.mu.Lock()
		defer f.mu.Unlock()
		WriteJSON(w, http.StatusOK, f.current)
	})))
	mux.Handle("POST /chaos", sdk.Feature("ops", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next := Fault{Share: 1}
		if err := Read(r, &next); err != nil || (next.Mode != Off && !slices.Contains(f.modes, next.Mode)) {
			Refuse(w, http.StatusBadRequest, "mode is one of off, "+strings.Join(f.modes, ", "))
			return
		}
		if next.Share <= 0 || next.Share > 1 {
			Refuse(w, http.StatusBadRequest, "share is over 0 and at most 1")
			return
		}
		f.mu.Lock()
		f.current = next
		f.mu.Unlock()
		logger.Info(r.Context(), "fault set", map[string]any{"mode": next.Mode, "share": next.Share, "only": next.Only})
		WriteJSON(w, http.StatusOK, next)
	})))
}
