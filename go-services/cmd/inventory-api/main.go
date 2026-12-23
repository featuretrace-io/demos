// Command inventory-api holds the shop's stock in memory and reserves it for
// a checkout. It learns the books from catalog-api at startup. Shelves run
// low as orders come in; the fulfilment worker has them filled up again.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"os"
	"sync"
	"time"

	"featuretrace.io/demo/shop/shopkit"
	"featuretrace.io/sdk"
)

const (
	slowDelay   = 1200 * time.Millisecond
	fullShelf   = 120
	limitedRun  = 6 // copies of a limited edition: it sells out between refills
	keepFor     = 10 * time.Minute
	catalogWait = 60 * time.Second
)

// Counted for every reservation, whatever the agent keeps of its traces. The
// sku is not a label: a catalog has too many, and each would be a series.
// Its genre is: there are six.
var (
	reservations = sdk.NewCounter("inventory.reservations", sdk.Unit("{reservation}"),
		sdk.Description("Reservations asked for, by outcome: reserved, short (not enough stock), locked or failed."))
	restocked = sdk.NewCounter("inventory.restocked", sdk.Unit("{book}"),
		sdk.Description("Books put back on the shelves by a refill, by genre."))
	stockLevel = sdk.NewGauge("inventory.stock", sdk.Unit("{book}"),
		sdk.Description("Books on the shelves, by genre."))
)

type shelf struct {
	genre string
	full  int
	left  int
}

type reservation struct {
	sku string
	qty int
	at  time.Time
}

type server struct {
	log    *sdk.Logger
	faults *shopkit.Faults

	mu           sync.Mutex
	shelves      map[string]*shelf
	reservations map[string]reservation
}

func main() {
	logger := sdk.NewLogger("inventory-api")
	shelves, err := loadShelves(shopkit.Env("CATALOG_API_URL", "http://catalog-api:3000"))
	if err != nil {
		logger.Error(context.Background(), err.Error(), nil)
		os.Exit(1)
	}
	logger.Info(context.Background(), "shelves filled from the catalog", map[string]any{"books": len(shelves)})
	s := &server{
		log:          logger,
		faults:       shopkit.NewFaults("contention", "slow", "outage"),
		shelves:      shelves,
		reservations: map[string]reservation{},
	}
	go s.measure()

	mux := http.NewServeMux()
	s.faults.Routes(mux, logger)
	mux.Handle("GET /stock/{sku}", sdk.Feature("catalog.stock", http.HandlerFunc(s.stock)))
	mux.Handle("POST /reservations", sdk.Feature("checkout.stock", http.HandlerFunc(s.reserve)))
	mux.Handle("POST /reservations/{id}/release", sdk.Feature("checkout.stock", http.HandlerFunc(s.release)))
	// No sdk.Feature: a job calls it, and nothing in its trace names a
	// feature. A rule in the agent's configuration does.
	mux.HandleFunc("POST /stock/restock", s.restock)
	shopkit.Serve(logger, mux)
}

func (s *server) reserve(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		SKU string `json:"sku"`
		Qty int    `json:"qty"`
	}
	if err := shopkit.Read(r, &in); err != nil || in.SKU == "" || in.Qty < 1 || in.Qty > 20 {
		s.log.Warn(ctx, "invalid reservation", map[string]any{"sku": in.SKU, "qty": in.Qty})
		shopkit.Refuse(w, http.StatusBadRequest, "sku and a quantity from 1 to 20 are required")
		return
	}
	about := map[string]any{"sku": in.SKU, "qty": in.Qty}
	outcome := func(name string) { reservations.Add(ctx, 1, sdk.Labels{"outcome": name}) }

	switch s.faults.Strikes("") {
	case "outage":
		about["exception.type"] = "WarehouseError"
		about["exception.message"] = "warehouse unavailable"
		s.log.Error(ctx, "warehouse unavailable", about)
		outcome("failed")
		shopkit.Refuse(w, http.StatusInternalServerError, "warehouse unavailable")
		return
	case "contention":
		s.log.Warn(ctx, "could not lock stock", about)
		outcome("locked")
		shopkit.Refuse(w, http.StatusConflict, "could not lock stock")
		return
	case "slow":
		s.log.Warn(ctx, "warehouse lock is slow", map[string]any{"delay_ms": slowDelay.Milliseconds(), "sku": in.SKU})
		time.Sleep(slowDelay)
	}
	time.Sleep(time.Duration(2+rand.IntN(8)) * time.Millisecond)

	s.mu.Lock()
	defer s.mu.Unlock()
	on, ok := s.shelves[in.SKU]
	if !ok {
		s.log.Warn(ctx, "unknown sku", about)
		shopkit.Refuse(w, http.StatusNotFound, "unknown sku")
		return
	}
	about["left"] = on.left
	if on.left < in.Qty {
		s.log.Warn(ctx, "not enough stock", about)
		outcome("short")
		shopkit.Refuse(w, http.StatusConflict, "sold out")
		return
	}
	on.left -= in.Qty
	id := "rs_" + shopkit.NewID()
	s.reservations[id] = reservation{sku: in.SKU, qty: in.Qty, at: time.Now()}
	about["reservation_id"], about["left"] = id, on.left
	s.log.Info(ctx, "stock reserved", about)
	outcome("reserved")
	shopkit.WriteJSON(w, http.StatusCreated, map[string]any{"id": id, "sku": in.SKU, "qty": in.Qty})
}

func (s *server) release(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	held, ok := s.reservations[id]
	if !ok {
		s.log.Warn(r.Context(), "unknown reservation", map[string]any{"reservation_id": id})
		shopkit.Refuse(w, http.StatusNotFound, "unknown reservation")
		return
	}
	delete(s.reservations, id)
	s.shelves[held.sku].left += held.qty
	s.log.Info(r.Context(), "stock released", map[string]any{"reservation_id": id, "sku": held.sku, "qty": held.qty})
	shopkit.WriteJSON(w, http.StatusOK, map[string]any{"id": id, "sku": held.sku, "qty": held.qty})
}

func (s *server) stock(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	on, ok := s.shelves[r.PathValue("sku")]
	if !ok {
		shopkit.Refuse(w, http.StatusNotFound, "unknown sku")
		return
	}
	shopkit.WriteJSON(w, http.StatusOK, map[string]any{"sku": r.PathValue("sku"), "left": on.left})
}

// restock fills every shelf that is under half, and forgets reservations
// that became orders long ago.
func (s *server) restock(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	byGenre := map[string]int{}
	total := 0
	for _, on := range s.shelves {
		if on.left > on.full/2 {
			continue
		}
		byGenre[on.genre] += on.full - on.left
		total += on.full - on.left
		on.left = on.full
	}
	for id, held := range s.reservations {
		if time.Since(held.at) > keepFor {
			delete(s.reservations, id)
		}
	}
	s.mu.Unlock()

	for genre, books := range byGenre {
		restocked.Add(r.Context(), float64(books), sdk.Labels{"genre": genre})
	}
	s.log.Info(r.Context(), "shelves refilled", map[string]any{"books": total, "genres": len(byGenre)})
	shopkit.WriteJSON(w, http.StatusOK, map[string]int{"books": total})
}

// measure keeps the stock gauge up to date.
func (s *server) measure() {
	for range time.Tick(5 * time.Second) {
		left := map[string]int{}
		s.mu.Lock()
		for _, on := range s.shelves {
			left[on.genre] += on.left
		}
		s.mu.Unlock()
		for genre, books := range left {
			stockLevel.Set(context.Background(), float64(books), sdk.Labels{"genre": genre})
		}
	}
}

// ── Startup ─────────────────────────────────────────────────────────

func loadShelves(catalogURL string) (map[string]*shelf, error) {
	deadline := time.Now().Add(catalogWait)
	for {
		shelves, err := fetchShelves(catalogURL)
		if err == nil {
			return shelves, nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("catalog %s: %w", catalogURL, err)
		}
		time.Sleep(time.Second)
	}
}

func fetchShelves(catalogURL string) (map[string]*shelf, error) {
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
		SKU     string `json:"sku"`
		Genre   string `json:"genre"`
		Limited bool   `json:"limited"`
	}
	if err := json.NewDecoder(res.Body).Decode(&books); err != nil {
		return nil, err
	}
	shelves := make(map[string]*shelf, len(books))
	for _, book := range books {
		full := fullShelf
		if book.Limited {
			full = limitedRun
		}
		shelves[book.SKU] = &shelf{genre: book.Genre, full: full, left: full}
	}
	if len(shelves) == 0 {
		return nil, fmt.Errorf("the catalog is empty")
	}
	return shelves, nil
}
