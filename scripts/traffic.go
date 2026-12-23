package main

import (
	"context"
	"flag"
	"fmt"
	"math"
	"math/rand/v2"
	"net/http"
	"sync"
	"time"
)

// mostInside caps the shoppers in the shop at once: during an outage they
// wait, and new ones would pile up behind them.
const mostInside = 600

// profiles are visitors per minute. One makes about seven requests.
var profiles = map[string]float64{"quiet": 30, "steady": 120, "stress": 480}

type crowd struct {
	shop      *shop
	perMinute float64
	forever   bool // with busy and quiet hours, each lasting minutes
	report    *report
}

func (c *crowd) rate(after time.Duration) float64 {
	if !c.forever {
		return c.perMinute
	}
	return c.perMinute * (1 + 0.45*math.Sin(2*math.Pi*after.Minutes()/40))
}

// run lets shoppers in until ctx is done, then waits for them to leave.
func (c *crowd) run(ctx context.Context) error {
	catalog, err := c.shop.books()
	if err != nil {
		return err
	}
	var inside sync.WaitGroup
	defer inside.Wait()
	door := make(chan struct{}, mostInside)

	// The back office wants its sales report every minute.
	inside.Add(1)
	go func() {
		defer inside.Done()
		office := newVisitor(ctx, c.shop, c.report, catalog)
		for office.think(8, 12) {
			office.do("reports", http.MethodGet, "/api/reports/sales", nil, nil)
			office.think(45, 50)
		}
	}()

	start := time.Now()
	for {
		// Arrivals nobody arranged: the gaps are exponential.
		gap := time.Duration(rand.ExpFloat64() / c.rate(time.Since(start)) * float64(time.Minute))
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(gap):
		}
		select {
		case door <- struct{}{}:
			inside.Add(1)
			go func() {
				defer inside.Done()
				defer func() { <-door }()
				newVisitor(ctx, c.shop, c.report, catalog).comeIn()
			}()
		default: // full
		}
	}
}

// watch runs the crowd and prints a line now and then.
func (c *crowd) watch(ctx context.Context) error {
	every := 5 * time.Second
	if c.forever {
		every = time.Minute
	}
	start := time.Now()
	done := make(chan error, 1)
	go func() { done <- c.run(ctx) }()
	ticker := time.NewTicker(every)
	defer ticker.Stop()
	for {
		select {
		case err := <-done:
			return err
		case <-ticker.C:
			fmt.Println(c.report.line(time.Since(start)))
		}
	}
}

// crowdFlags are the ones traffic and incident share.
func crowdFlags(fs *flag.FlagSet, seconds float64) func() (*crowd, float64, error) {
	base := fs.String("base", env("BASE", "http://localhost:"+env("DEMO_SHOP_PORT", "8080")), "the shop's address")
	profile := fs.String("profile", "steady", "how busy: quiet, steady or stress")
	visitors := fs.Float64("visitors", 0, "visitors per minute, instead of a profile")
	length := fs.Float64("seconds", seconds, "how long; 0 is until stopped")
	return func() (*crowd, float64, error) {
		perMinute, ok := profiles[*profile]
		if !ok {
			return nil, 0, fmt.Errorf("profile is quiet, steady or stress, not %q", *profile)
		}
		if *visitors > 0 {
			perMinute = *visitors
		}
		return &crowd{shop: openShop(*base), perMinute: perMinute, forever: *length <= 0, report: newReport()}, *length, nil
	}
}

// lasting is ctx for that many seconds, or for as long as it goes.
func lasting(ctx context.Context, seconds float64) (context.Context, context.CancelFunc) {
	if seconds <= 0 {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, time.Duration(seconds*float64(time.Second)))
}

func runTraffic(ctx context.Context, args []string) error {
	fs := newFlags("traffic", "[flags]", `Shoppers walk in, each with a session and a pace of their own. Most look and
leave; some search, sign in, fill a cart, pay with a card that may be refused,
follow their parcel, ask for the money back or write a review. The back office
runs a long report every minute.`)
	open := crowdFlags(fs, 60)
	if err := onlyFlags(fs, args); err != nil {
		return err
	}
	c, seconds, err := open()
	if err != nil {
		return err
	}
	fmt.Printf("%.0f visitors a minute → %s\n", c.perMinute, c.shop.base)
	ctx, stop := lasting(ctx, seconds)
	defer stop()
	if err := c.watch(ctx); err != nil {
		return err
	}
	c.report.print(c.shop.dashboard())
	return nil
}
