// Command cart-api keeps shopping carts in Valkey. It asks catalog-api for
// the price of what goes in.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"time"

	"featuretrace.io/demo/shop/shopkit"
	"featuretrace.io/sdk"
	"github.com/redis/go-redis/v9"
)

const (
	cartHeader = "x-cart-id"
	cartFor    = 2 * time.Hour
	maxQty     = 5
	slowDelay  = 1100 * time.Millisecond
)

var (
	added = sdk.NewCounter("cart.items.added", sdk.Unit("{book}"),
		sdk.Description("Books put in a cart."))
	size = sdk.NewHistogram("cart.size", sdk.Unit("{book}"), sdk.Buckets(1, 2, 3, 4, 5, 7, 10, 15),
		sdk.Description("Books in a cart after something was added."))
	cartID = regexp.MustCompile(`^[\w-]{8,64}$`)
)

type item struct {
	SKU        string `json:"sku"`
	Title      string `json:"title"`
	PriceCents int    `json:"priceCents"`
	Qty        int    `json:"qty"`
}

type server struct {
	log     *sdk.Logger
	faults  *shopkit.Faults
	cache   *redis.Client
	http    *http.Client
	catalog string
}

func main() {
	logger := sdk.NewLogger("cart-api")
	s := &server{
		log:    logger,
		faults: shopkit.NewFaults("outage", "slow"),
		cache:  shopkit.OpenCache(),
		// A client span per call, and the trace headers on it.
		http:    &http.Client{Transport: sdk.Transport(nil), Timeout: 3 * time.Second},
		catalog: shopkit.Env("CATALOG_API_URL", "http://catalog-api:3000"),
	}

	mux := http.NewServeMux()
	s.faults.Routes(mux, logger)
	mux.Handle("GET /cart", sdk.Feature("cart", s.ofCart(s.show)))
	mux.Handle("POST /cart/items", sdk.Feature("cart.add", s.ofCart(s.add)))
	mux.Handle("DELETE /cart/items/{sku}", sdk.Feature("cart", s.ofCart(s.remove)))
	mux.Handle("DELETE /cart", sdk.Feature("cart", s.ofCart(s.empty)))
	shopkit.Serve(logger, mux)
}

// ofCart checks the cart id and applies the fault that is on.
func (s *server) ofCart(next func(w http.ResponseWriter, r *http.Request, key string) error) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.Header.Get(cartHeader)
		if !cartID.MatchString(id) {
			shopkit.Refuse(w, http.StatusBadRequest, cartHeader+" is required: 8 to 64 letters, digits, - and _")
			return
		}
		err := error(nil)
		switch s.faults.Strikes("") {
		case "outage":
			err = errors.New("dial tcp cache:6379: connect: connection refused")
		case "slow":
			s.log.Warn(r.Context(), "waiting for a connection to the cart store", map[string]any{"delay_ms": slowDelay.Milliseconds()})
			time.Sleep(slowDelay)
		}
		if err == nil {
			err = next(w, r, "cart:"+id)
		}
		if err != nil {
			s.log.Error(r.Context(), "cart store unavailable", map[string]any{
				"exception.type": "CartStoreError", "exception.message": "cart store unavailable", "reason": err.Error(),
			})
			shopkit.Refuse(w, http.StatusServiceUnavailable, "your cart is unavailable right now")
		}
	})
}

func (s *server) show(w http.ResponseWriter, r *http.Request, key string) error {
	items, err := s.items(r.Context(), key)
	if err != nil {
		return err
	}
	answer(w, http.StatusOK, items)
	return nil
}

func (s *server) add(w http.ResponseWriter, r *http.Request, key string) error {
	ctx := r.Context()
	var in struct {
		SKU string `json:"sku"`
		Qty int    `json:"qty"`
	}
	if err := shopkit.Read(r, &in); err != nil || in.SKU == "" || in.Qty < 1 || in.Qty > maxQty {
		shopkit.Refuse(w, http.StatusBadRequest, fmt.Sprintf("sku and a quantity from 1 to %d are required", maxQty))
		return nil
	}
	book, status, err := s.quote(ctx, in.SKU)
	if err != nil {
		s.log.Warn(ctx, "could not price the book", map[string]any{"sku": in.SKU, "status": status, "reason": err.Error()})
		if status != http.StatusNotFound {
			status = http.StatusBadGateway
		}
		shopkit.Refuse(w, status, err.Error())
		return nil
	}

	old, err := s.cache.HGet(ctx, key, in.SKU).Bytes()
	if err != nil && !errors.Is(err, redis.Nil) {
		return err
	}
	line := item{SKU: book.SKU, Title: book.Title, PriceCents: book.PriceCents, Qty: in.Qty}
	var before item
	if json.Unmarshal(old, &before) == nil {
		line.Qty = min(maxQty, before.Qty+in.Qty)
	}
	raw, _ := json.Marshal(line)
	pipe := s.cache.TxPipeline()
	pipe.HSet(ctx, key, in.SKU, raw)
	pipe.Expire(ctx, key, cartFor)
	if _, err := pipe.Exec(ctx); err != nil {
		return err
	}

	items, err := s.items(ctx, key)
	if err != nil {
		return err
	}
	books := 0
	for _, i := range items {
		books += i.Qty
	}
	added.Add(ctx, float64(line.Qty-before.Qty), nil)
	size.Record(ctx, float64(books), nil)
	s.log.Info(ctx, "added to cart", map[string]any{"sku": in.SKU, "qty": in.Qty, "books": books})
	answer(w, http.StatusCreated, items)
	return nil
}

func (s *server) remove(w http.ResponseWriter, r *http.Request, key string) error {
	if err := s.cache.HDel(r.Context(), key, r.PathValue("sku")).Err(); err != nil {
		return err
	}
	return s.show(w, r, key)
}

func (s *server) empty(w http.ResponseWriter, r *http.Request, key string) error {
	if err := s.cache.Del(r.Context(), key).Err(); err != nil {
		return err
	}
	answer(w, http.StatusOK, nil)
	return nil
}

func (s *server) items(ctx context.Context, key string) ([]item, error) {
	lines, err := s.cache.HGetAll(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	items := make([]item, 0, len(lines))
	for _, raw := range lines {
		var i item
		if json.Unmarshal([]byte(raw), &i) == nil {
			items = append(items, i)
		}
	}
	sort.Slice(items, func(a, b int) bool { return items[a].Title < items[b].Title })
	return items, nil
}

func (s *server) quote(ctx context.Context, sku string) (book item, status int, err error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.catalog+"/books/"+url.PathEscape(sku), nil)
	if err != nil {
		return book, 0, err
	}
	res, err := s.http.Do(req)
	if err != nil {
		return book, 0, errors.New("the catalog is unavailable")
	}
	defer res.Body.Close()
	if res.StatusCode == http.StatusNotFound {
		return book, res.StatusCode, errors.New("unknown book " + sku)
	}
	if res.StatusCode != http.StatusOK {
		return book, res.StatusCode, errors.New("the catalog is unavailable")
	}
	return book, res.StatusCode, json.NewDecoder(res.Body).Decode(&book)
}

func answer(w http.ResponseWriter, status int, items []item) {
	total := 0
	for _, i := range items {
		total += i.PriceCents * i.Qty
	}
	if items == nil {
		items = []item{}
	}
	shopkit.WriteJSON(w, status, map[string]any{"items": items, "totalCents": total})
}
