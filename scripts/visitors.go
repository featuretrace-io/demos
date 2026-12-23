package main

import (
	"context"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"time"
)

// visitor is one person in the shop, from the door to leaving: one session
// id, one cart, a pace of their own.
type visitor struct {
	ctx     context.Context // done: leave after the request in hand
	shop    *shop
	report  *report
	catalog []book

	session, cart, token string
	email                string
	gold                 bool
	basket               []line
	reached              [steps]bool
}

type line struct {
	SKU string `json:"sku"`
	Qty int    `json:"qty"`
}

type card struct {
	Brand string `json:"brand"`
	Last4 string `json:"last4"`
}

type order struct {
	ID         string `json:"id"`
	Status     string `json:"status"`
	TotalCents int    `json:"totalCents"`
}

// habits is who comes in, and how often. Most look and leave, which is what
// makes tail sampling worth it: their traces are all alike.
var habits = []struct {
	name   string
	weight int
	visit  func(*visitor)
}{
	{"browses", 45, (*visitor).browse},
	{"searches", 24, (*visitor).searchAround},
	{"buys as a guest", 12, (*visitor).buyAsGuest},
	{"buys as a member", 14, (*visitor).buyAsMember},
	{"wants the limited edition", 3, (*visitor).huntLimited},
	{"follows dead links", 2, (*visitor).followDeadLinks},
}

func newVisitor(ctx context.Context, s *shop, r *report, catalog []book) *visitor {
	id := fmt.Sprintf("%012x", rand.Uint64()>>16)
	return &visitor{ctx: ctx, shop: s, report: r, catalog: catalog, session: "sess-" + id, cart: "cart-" + id}
}

// comeIn picks a habit and lives it.
func (v *visitor) comeIn() {
	total := 0
	for _, h := range habits {
		total += h.weight
	}
	at := rand.IntN(total)
	for _, h := range habits {
		if at -= h.weight; at < 0 {
			v.report.arrived()
			defer v.report.left()
			h.visit(v)
			return
		}
	}
}

// ── Habits ──────────────────────────────────────────────────────────

func (v *visitor) browse() {
	v.look()
	for range 1 + rand.IntN(4) {
		if !v.think(0.8, 4) {
			return
		}
		v.open(v.anyBook())
	}
}

func (v *visitor) searchAround() {
	found := v.catalog
	for range 1 + rand.IntN(3) {
		if hits := v.search(); len(hits) > 0 {
			found = hits
		}
		if !v.think(0.6, 2.5) {
			return
		}
	}
	chosen := pick(found)
	v.open(chosen)
	// Into the cart, and then nothing: the abandoned cart of every shop.
	if chance(0.35) && v.think(1, 3) {
		v.add(chosen, 1)
	}
}

func (v *visitor) buyAsGuest() {
	v.email = fmt.Sprintf("guest%d@mail.example", rand.IntN(5000))
	if !v.fill(1 + rand.IntN(2)) {
		return
	}
	v.pay()
}

func (v *visitor) buyAsMember() {
	if !v.signIn() || !v.fill(1+rand.IntN(3)) {
		return
	}
	bought, ok := v.pay()
	if !ok {
		return
	}
	// The parcel takes a few seconds; the reader looks for it.
	for range 3 {
		if !v.think(2, 5) {
			return
		}
		if status := v.track(bought.ID); status == "shipped" || status == "delayed" {
			break
		}
	}
	switch {
	case chance(0.12):
		v.do("orders.refund", http.MethodPost, "/api/orders/"+bought.ID+"/refund", nil, nil)
	case chance(0.35):
		v.review(v.basket[0].SKU)
	}
	if chance(0.4) && v.think(0.5, 2) {
		v.do("account.sign-out", http.MethodDelete, "/api/sessions/current", nil, nil)
	}
}

// huntLimited wants a small print run, two at a time: it sells out until the
// restock job comes by.
func (v *visitor) huntLimited() {
	v.email = fmt.Sprintf("collector%d@mail.example", rand.IntN(200))
	for _, b := range v.catalog {
		if b.Limited {
			v.open(b)
			if v.think(0.5, 1.5) && v.add(b, 2) && v.think(0.5, 1.5) {
				v.pay()
			}
			return
		}
	}
}

// followDeadLinks is a crawler with an old list: fast, and mostly 404.
func (v *visitor) followDeadLinks() {
	for range 3 + rand.IntN(4) {
		sku := v.anyBook().SKU
		if chance(0.7) {
			sku = fmt.Sprintf("NL-%03d", 300+rand.IntN(500))
		}
		v.do("catalog.book", http.MethodGet, "/api/books/"+sku, nil, nil)
		if !v.think(0.05, 0.2) {
			return
		}
	}
}

// ── What a visitor does ─────────────────────────────────────────────

// do sends one request as this visitor and counts it.
func (v *visitor) do(action, method, path string, body, out any) answer {
	got := v.shop.send(method, path, map[string]string{
		"x-session-id": v.session, "x-cart-id": v.cart, "x-session-token": v.token,
	}, body, out)
	v.report.add(action, got)
	return got
}

// reach counts this visitor at a step of the funnel, once.
func (v *visitor) reach(step int) {
	if !v.reached[step] {
		v.reached[step] = true
		v.report.step(step)
	}
}

// think waits between two clicks, and says whether to go on.
func (v *visitor) think(least, most float64) bool {
	select {
	case <-v.ctx.Done():
		return false
	case <-time.After(time.Duration((least + rand.Float64()*(most-least)) * float64(time.Second))):
		return true
	}
}

// anyBook favours the front of the catalog, as readers do, so that some
// shelves empty and others never do.
func (v *visitor) anyBook() book {
	at := int(math.Pow(rand.Float64(), 1.7) * float64(len(v.catalog)))
	return v.catalog[min(at, len(v.catalog)-1)]
}

func (v *visitor) look() { v.do("catalog", http.MethodGet, "/api/books", nil, nil) }

func (v *visitor) open(b book) {
	if v.do("catalog.book", http.MethodGet, "/api/books/"+b.SKU+"/details", nil, nil).ok() {
		v.reach(sawABook)
	}
}

var terms = []string{"le guin", "circe", "woolf", "sea", "winter", "kindred", "the", "magic", "rome", "woods",
	"cookbook", "tolkien", "left hand", "name of"}

func (v *visitor) search() []book {
	var hits []book
	v.do("catalog.search", http.MethodGet, "/api/books/search?q="+url.QueryEscape(pick(terms)), nil, &hits)
	return hits
}

func (v *visitor) add(b book, qty int) bool {
	if !v.do("cart.add", http.MethodPost, "/api/cart/items", line{b.SKU, qty}, nil).ok() {
		return false
	}
	v.reach(filledACart)
	v.basket = append(v.basket, line{b.SKU, qty})
	return true
}

// fill looks around and puts that many different books in the cart.
func (v *visitor) fill(books int) bool {
	if chance(0.5) {
		v.look()
	} else {
		v.search()
	}
	chosen := map[string]bool{}
	for tries := 0; len(chosen) < books && tries < 10; tries++ {
		b := v.anyBook()
		if chosen[b.SKU] || b.Limited {
			continue
		}
		chosen[b.SKU] = true
		if !v.think(0.5, 2) {
			return false
		}
		v.open(b)
		qty := 1
		if chance(0.15) {
			qty = 2
		}
		v.add(b, qty)
	}
	if len(v.basket) == 0 || !v.think(0.4, 1.5) {
		return false
	}
	return v.do("cart", http.MethodGet, "/api/cart", nil, nil).ok() && v.think(0.5, 2)
}

// Members of Northline. The first three are gold, whose every trace is kept.
var members = []string{"ada", "grace", "katherine", "alan", "barbara", "carol", "dennis", "edith", "frances",
	"hedy", "ida", "joan", "karen", "lise", "margaret", "niklaus", "olga", "peter", "radia", "sophie", "tim", "vera"}

func (v *visitor) signIn() bool {
	name := pick(members)
	if chance(0.2) {
		name = pick(members[:3])
	}
	v.email = name + "@northline.example"
	var opened struct{ Token, Tier string }
	password := map[string]string{"email": v.email, "password": "northline"}
	if chance(0.08) {
		v.do("account.sign-in", http.MethodPost, "/api/sessions", map[string]string{"email": v.email, "password": "nortline"}, nil)
		if !v.think(1, 3) {
			return false
		}
	}
	if !v.do("account.sign-in", http.MethodPost, "/api/sessions", password, &opened).ok() {
		return false
	}
	v.token, v.gold = opened.Token, opened.Tier == "gold"
	return true
}

// pay checks out what is in the cart, with whatever card and promo code the
// visitor happens to have. Some are no good: that is ordinary business.
func (v *visitor) pay() (order, bool) {
	body := map[string]any{"items": v.basket, "card": anyCard()}
	if v.token == "" {
		body["email"] = v.email
	}
	switch {
	case v.gold && chance(0.5):
		body["promo"] = "GOLD20"
	case chance(0.45):
		body["promo"] = "WELCOME10"
	case chance(0.03):
		body["promo"] = "SUMMER25"
	}
	v.reach(triedToPay)
	var bought order
	got := v.do("checkout", http.MethodPost, "/api/orders", body, &bought)
	v.report.ended(got, bought.TotalCents)
	if got.ok() {
		v.reach(paid)
	}
	return bought, got.ok()
}

func (v *visitor) track(id string) string {
	var now order
	v.do("orders.track", http.MethodGet, "/api/orders/"+id, nil, &now)
	return now.Status
}

var opinions = []string{"Read it in one sitting.", "Slow start, then I could not stop.", "A gift for my sister, who loved it.",
	"The ending stays with you.", "Better the second time."}

func (v *visitor) review(sku string) {
	v.do("catalog.review", http.MethodPost, "/api/books/"+sku+"/reviews",
		map[string]any{"reader": "A reader", "stars": 3 + rand.IntN(3), "text": pick(opinions)}, nil)
}

// Cards the acquirer refuses, as test cards do, and how often one turns up.
var badCards = []struct {
	last4 string
	share float64
}{{"0002", 0.03}, {"9995", 0.02}, {"0069", 0.01}, {"6666", 0.01}}

func anyCard() card {
	brand := "visa"
	switch at := rand.Float64(); {
	case at < 0.18:
		brand = "amex"
	case at < 0.48:
		brand = "mastercard"
	}
	at := rand.Float64()
	for _, bad := range badCards {
		if at -= bad.share; at < 0 {
			return card{brand, bad.last4}
		}
	}
	return card{brand, fmt.Sprintf("%04d", 1000+rand.IntN(5000))}
}
