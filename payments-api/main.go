// Command payments-api is the card acquirer. orders-api calls it on the
// checkout trace. A chaos mode fails, declines, or slows every charge, which
// is how the demo shows errors and latency surviving tail sampling.
package main

import (
	"encoding/json"
	"log"
	"net/http"
	"time"

	"featuretrace.io/sdk"
)

const slowDelay = 1500 * time.Millisecond

// Counted for every charge, whatever the agent keeps of its traces.
var charges = sdk.NewCounter("payments.charges", sdk.Unit("{charge}"),
	sdk.Description("Charges asked of the card acquirer, by outcome: authorized, declined or failed."))

func main() {
	addr := ":" + env("PORT", "3000")
	logger := sdk.NewLogger("payments-api")
	srv := &server{log: logger, chaos: newChaos("off", "decline", "slow", "outage")}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /chaos", srv.getChaos)
	mux.HandleFunc("POST /chaos", srv.setChaos)
	mux.Handle("POST /charges", sdk.Feature("charge-card", http.HandlerFunc(srv.charge)))

	log.Printf("payments-api listening on %s", addr)
	if err := http.ListenAndServe(addr, logger.Middleware(mux)); err != nil {
		log.Fatal(err)
	}
}

type server struct {
	log   *sdk.Logger
	chaos *chaos
}

func (s *server) charge(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AmountCents int    `json:"amount_cents"`
		OrderRef    string `json:"order_ref"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.AmountCents <= 0 {
		s.log.Warn(r.Context(), "invalid charge", map[string]any{"amount_cents": in.AmountCents})
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "amount_cents must be positive"})
		return
	}

	switch s.chaos.get() {
	case "outage":
		s.log.Error(r.Context(), "payment processor unavailable", map[string]any{
			"amount_cents": in.AmountCents,
			"order_ref":    in.OrderRef,
		})
		charges.Add(r.Context(), 1, sdk.Labels{"outcome": "failed"})
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "payment processor unavailable"})
		return
	case "decline":
		s.log.Warn(r.Context(), "card declined", map[string]any{
			"amount_cents": in.AmountCents,
			"order_ref":    in.OrderRef,
		})
		charges.Add(r.Context(), 1, sdk.Labels{"outcome": "declined"})
		writeJSON(w, http.StatusPaymentRequired, map[string]string{"message": "card declined"})
		return
	case "slow":
		s.log.Warn(r.Context(), "card acquirer is slow", map[string]any{"delay_ms": slowDelay.Milliseconds()})
		time.Sleep(slowDelay)
	}

	id := newID()
	s.log.Info(r.Context(), "card authorized", map[string]any{
		"charge_id":    id,
		"amount_cents": in.AmountCents,
		"order_ref":    in.OrderRef,
	})
	charges.Add(r.Context(), 1, sdk.Labels{"outcome": "authorized"})
	writeJSON(w, http.StatusCreated, map[string]any{
		"id":           id,
		"amount_cents": in.AmountCents,
		"status":       "authorized",
	})
}

func (s *server) getChaos(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"mode": s.chaos.get()})
}

func (s *server) setChaos(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !s.chaos.set(in.Mode) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "mode must be off, decline, slow, or outage"})
		return
	}
	s.log.Info(r.Context(), "chaos mode set", map[string]any{"mode": in.Mode})
	writeJSON(w, http.StatusOK, map[string]string{"mode": in.Mode})
}
