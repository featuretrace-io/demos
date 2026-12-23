package main

import (
	"context"
	"fmt"
	"os/exec"
	"sync"
	"time"
)

// A scene is one thing that happens in the shop while people buy books, and
// where it shows in FeatureTrace.
type scene struct {
	title   string
	what    string
	look    string
	page    string
	lasts   time.Duration
	least   time.Duration // whatever the pace
	happen  func() error
	undo    func() error
	skipped string // why not, when it cannot happen here
}

func runTour(ctx context.Context, args []string) error {
	fs := newFlags("tour", "[flags]", `Shoppers all along, and one thing after another going wrong: an outage, slow
answers, a crash nobody sees, two bad releases and their repairs, a queue that
hangs. Each step says what happens and which page of FeatureTrace shows it.
Keep the dashboard open next to it. At the end it proposes dashboards and
checks every capability, when .env has a read key. Everything it breaks is
repaired, also when you stop it.`)
	base := fs.String("base", env("BASE", "http://localhost:"+env("DEMO_SHOP_PORT", "8080")), "the shop's address")
	visitors := fs.Float64("visitors", 360, "visitors per minute. With fewer, FeatureTrace may put the crashes of 2.5.0 down to chance")
	pace := fs.Float64("pace", 1, "how long the steps last: 0.5 is twice as fast. Releases always get the minute FeatureTrace needs to judge one")
	deploys := fs.Bool("deploys", true, "ship the bad releases too (needs docker compose)")
	if err := onlyFlags(fs, args); err != nil {
		return err
	}
	if *pace <= 0 {
		return fmt.Errorf("pace is over 0")
	}

	s := openShop(*base)
	known, err := s.incidents()
	if err != nil {
		return err
	}
	if err := s.repair(); err != nil {
		return err
	}
	noDeploys := ""
	switch _, err := exec.LookPath("docker"); {
	case !*deploys:
		noDeploys = "deploys are off"
	case err != nil || repository() == "":
		noDeploys = "deploys need docker and the repository"
	}
	if noDeploys == "" {
		// From the start, also when an earlier tour left its repairs running.
		for _, service := range []string{"payments-api", "catalog-api"} {
			if _, err := firstRelease(service).ship(ctx, true); err != nil {
				return err
			}
		}
	}

	incidentScene := func(id string, lasts time.Duration) scene {
		one, err := find(known, id)
		if err != nil {
			return scene{title: id, skipped: err.Error()}
		}
		return scene{title: one.Title, what: one.What, look: one.Look, page: one.Page, lasts: lasts,
			happen: func() error { return s.breakIt(one.Service, one.Fault) },
			undo:   func() error { return s.breakIt(one.Service, fault{Mode: "off", Share: 1}) }}
	}
	// A version of its own for every tour: FeatureTrace dates a deploy by the
	// first time it sees the version, and would show the last tour's.
	again := time.Now().Format("-0102.1504")
	deployScene := func(service, version, title, look string, lasts, least time.Duration) scene {
		r := releaseOf(service, version+again)
		return scene{title: title, what: r.about + ".", look: look, page: "/services/" + service + "/deploys/" + r.version,
			lasts: lasts, least: least, skipped: noDeploys,
			happen: func() error { _, err := r.ship(ctx, true); return err }}
	}
	scenes := []scene{
		{title: "An ordinary morning", what: "People look, search and buy. Some cards are declined, some books are sold out.",
			look: "The feature tree: checkout and its parts, catalog, cart, account.", page: "/features", lasts: 75 * time.Second, least: 60 * time.Second},
		// Releases first: FeatureTrace compares each one with the minutes before
		// it, and an outage in those would hide what the release did.
		deployScene("payments-api", "2.5.0", "payments-api 2.5.0 goes out",
			"After a minute, the deploy says errors are up. Under it is the crash that came with it, which leads to the line.", 100*time.Second, 90*time.Second),
		deployScene("payments-api", "2.5.1", "payments-api 2.5.1 repairs it",
			"The same page the other way around, and the signature stops.", 75*time.Second, 75*time.Second),
		deployScene("catalog-api", "1.5.0", "catalog-api 1.5.0 goes out",
			"No error at all, and p95 is up. In a trace of a search: a query per book, one after the other.", 90*time.Second, 75*time.Second),
		deployScene("catalog-api", "1.5.1", "catalog-api 1.5.1 repairs it",
			"p95 is back.", 75*time.Second, 75*time.Second),
		incidentScene("payment-outage", 40*time.Second),
		incidentScene("slow-search", 35*time.Second),
		incidentScene("broken-recommendations", 35*time.Second),
		incidentScene("carrier-down", 40*time.Second),
		incidentScene("stuck-queue", 45*time.Second),
		{title: "The queue drains", what: "Everything works again, and the late parcels leave.",
			look: "How long parcels waited: fulfilment.lead_time.", page: "/metrics?metric=fulfilment.lead_time&agg=p95", lasts: 40 * time.Second},
	}

	total := time.Duration(0)
	for _, one := range scenes {
		if one.skipped == "" {
			total += one.length(*pace)
		}
	}
	dashboard := s.dashboard()
	fmt.Printf("%.0f visitors a minute → %s, for about %s\nFeatureTrace: %s\n", *visitors, s.base, total.Round(time.Minute), dashboard)

	c := &crowd{shop: s, perMinute: *visitors, report: newReport()}
	open, close_ := context.WithCancel(ctx)
	defer close_()
	var shopping sync.WaitGroup
	shopping.Add(1)
	go func() {
		defer shopping.Done()
		if err := c.run(open); err != nil {
			fmt.Println(err)
		}
	}()

	start := time.Now()
	for i, one := range scenes {
		if ctx.Err() != nil {
			break
		}
		fmt.Printf("\n%d/%d  %s  %s\n", i+1, len(scenes), time.Now().Format("15:04:05"), one.title)
		if one.skipped != "" {
			fmt.Println("     skipped:", one.skipped)
			continue
		}
		fmt.Printf("     %s\n     → %s\n       %s\n", one.what, one.look, dashboard+one.page)
		if err := one.play(ctx, one.length(*pace)); err != nil {
			return err
		}
		fmt.Println("    " + c.report.line(time.Since(start)))
	}
	close_()
	shopping.Wait()
	c.report.print(dashboard)
	if ctx.Err() != nil {
		return nil
	}

	if p, err := openPlatform(); err == nil {
		fmt.Println("\nDashboards, proposed over MCP:")
		if err := p.propose(ctx); err != nil {
			fmt.Println(err)
		}
		fmt.Println()
	}
	if err := verifyIfPossible(ctx, s); err != nil {
		return err
	}
	if noDeploys == "" {
		fmt.Println("\npayments-api 2.5.1 and catalog-api 1.5.1 are left running. docker compose up -d goes back to the first releases.")
	}
	return nil
}

func (one scene) length(pace float64) time.Duration {
	return max(one.least, time.Duration(float64(one.lasts)*pace))
}

// play makes the scene happen for a while, and always undoes it.
func (one scene) play(ctx context.Context, lasts time.Duration) (err error) {
	if one.undo != nil {
		defer func() {
			if undone := one.undo(); err == nil {
				err = undone
			}
		}()
	}
	if one.happen != nil {
		if err := one.happen(); err != nil {
			if ctx.Err() != nil {
				return nil // stopped in the middle of it
			}
			return err
		}
	}
	pause(ctx, lasts)
	return nil
}

func firstRelease(service string) release {
	for _, r := range releases {
		if r.service == service {
			return r
		}
	}
	return release{service: service}
}
