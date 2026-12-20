// Command inventory-api holds stock in memory and reserves it for a checkout.
// It learns SKUs from catalog-api at startup. A chaos mode makes every
// reservation fail, lock, or run slowly.
package main

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sync"
	"time"

	"featuretrace.io/sdk"
)

const (
	slowDelay   = 1200 * time.Millisecond
	stockPerSKU = 100000
	catalogWait = 60 * time.Second
)

// Counted for every reservation, whatever the agent keeps of its traces. The
// sku is not a label: a catalog has too many, and each would be a series.
var reservations = sdk.NewCounter("inventory.reservations", sdk.Unit("{reservation}"),
	sdk.Description("Reservations asked for, by outcome: reserved, short (not enough stock), locked or failed."))

func main() {
	addr := ":" + env("PORT", "3000")
	catalogURL := env("CATALOG_API_URL", "http://catalog-api:3000")
	logger := sdk.NewLogger("inventory-api")

	stock, err := loadStock(catalogURL)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("inventory loaded %d skus from catalog", len(stock))

	srv := &server{
		log:          logger,
		chaos:        newChaos("off", "contention", "slow", "outage"),
		stock:        stock,
		reservations: map[string]reservation{},
	}
	sdk.NewGaugeFunc("inventory.stock", srv.inStock, sdk.Unit("{book}"),
		sdk.Description("Books on the shelves, of every sku together."))

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /chaos", srv.getChaos)
	mux.HandleFunc("POST /chaos", srv.setChaos)
	mux.Handle("POST /reservations", sdk.Feature("reserve-stock", http.HandlerFunc(srv.reserve)))
	mux.Handle("POST /reservations/{id}/release", sdk.Feature("reserve-stock", http.HandlerFunc(srv.release)))

	log.Printf("inventory-api listening on %s", addr)
	if err := http.ListenAndServe(addr, logger.Middleware(mux)); err != nil {
		log.Fatal(err)
	}
}

type reservation struct {
	id  string
	sku string
	qty int
}

type server struct {
	log   *sdk.Logger
	chaos *chaos

	mu           sync.Mutex
	stock        map[string]int
	reservations map[string]reservation
}

func (s *server) reserve(w http.ResponseWriter, r *http.Request) {
	var in struct {
		SKU string `json:"sku"`
		Qty int    `json:"qty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.SKU == "" || in.Qty < 1 || in.Qty > 20 {
		s.log.Warn(r.Context(), "invalid reservation", map[string]any{"sku": in.SKU, "qty": in.Qty})
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "sku and a quantity from 1 to 20 are required"})
		return
	}

	switch s.chaos.get() {
	case "outage":
		s.log.Error(r.Context(), "warehouse unavailable", map[string]any{"sku": in.SKU, "qty": in.Qty})
		reservations.Add(r.Context(), 1, sdk.Labels{"outcome": "failed"})
		writeJSON(w, http.StatusInternalServerError, map[string]string{"message": "warehouse unavailable"})
		return
	case "contention":
		s.log.Warn(r.Context(), "could not lock stock", map[string]any{"sku": in.SKU, "qty": in.Qty})
		reservations.Add(r.Context(), 1, sdk.Labels{"outcome": "locked"})
		writeJSON(w, http.StatusConflict, map[string]string{"message": "could not lock stock"})
		return
	case "slow":
		s.log.Warn(r.Context(), "warehouse lock is slow", map[string]any{"delay_ms": slowDelay.Milliseconds(), "sku": in.SKU})
		time.Sleep(slowDelay)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	left, ok := s.stock[in.SKU]
	if !ok {
		s.log.Warn(r.Context(), "unknown sku", map[string]any{"sku": in.SKU})
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "unknown sku"})
		return
	}
	if left < in.Qty {
		s.log.Warn(r.Context(), "not enough stock", map[string]any{"sku": in.SKU, "qty": in.Qty, "left": left})
		reservations.Add(r.Context(), 1, sdk.Labels{"outcome": "short"})
		writeJSON(w, http.StatusConflict, map[string]string{"message": "not enough stock"})
		return
	}
	s.stock[in.SKU] = left - in.Qty
	id := newID()
	s.reservations[id] = reservation{id: id, sku: in.SKU, qty: in.Qty}
	s.log.Info(r.Context(), "stock reserved", map[string]any{"reservation_id": id, "sku": in.SKU, "qty": in.Qty, "left": left - in.Qty})
	reservations.Add(r.Context(), 1, sdk.Labels{"outcome": "reserved"})
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "sku": in.SKU, "qty": in.Qty})
}

// inStock is read at each metrics export.
func (s *server) inStock() float64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	total := 0
	for _, left := range s.stock {
		total += left
	}
	return float64(total)
}

func (s *server) release(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	resv, ok := s.reservations[id]
	if !ok {
		s.log.Warn(r.Context(), "unknown reservation", map[string]any{"reservation_id": id})
		writeJSON(w, http.StatusNotFound, map[string]string{"message": "unknown reservation"})
		return
	}
	delete(s.reservations, id)
	s.stock[resv.sku] += resv.qty
	s.log.Info(r.Context(), "stock released", map[string]any{"reservation_id": id, "sku": resv.sku, "qty": resv.qty})
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "sku": resv.sku, "qty": resv.qty})
}

func (s *server) getChaos(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"mode": s.chaos.get()})
}

func (s *server) setChaos(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Mode string `json:"mode"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || !s.chaos.set(in.Mode) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"message": "mode must be off, contention, slow, or outage"})
		return
	}
	s.log.Info(r.Context(), "chaos mode set", map[string]any{"mode": in.Mode})
	writeJSON(w, http.StatusOK, map[string]string{"mode": in.Mode})
}

func loadStock(catalogURL string) (map[string]int, error) {
	deadline := time.Now().Add(catalogWait)
	var last error
	for {
		stock, err := fetchStock(catalogURL)
		if err == nil {
			return stock, nil
		}
		last = err
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("catalog %s: %w", catalogURL, last)
		}
		time.Sleep(time.Second)
	}
}

func fetchStock(catalogURL string) (map[string]int, error) {
	client := &http.Client{Timeout: 3 * time.Second}
	res, err := client.Get(catalogURL + "/books")
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET /books returned %d", res.StatusCode)
	}
	var books []struct {
		SKU string `json:"sku"`
	}
	if err := json.NewDecoder(res.Body).Decode(&books); err != nil {
		return nil, err
	}
	if len(books) == 0 {
		return nil, fmt.Errorf("catalog is empty")
	}
	stock := make(map[string]int, len(books))
	for _, book := range books {
		if book.SKU == "" {
			continue
		}
		stock[book.SKU] = stockPerSKU
	}
	if len(stock) == 0 {
		return nil, fmt.Errorf("catalog returned no skus")
	}
	return stock, nil
}
