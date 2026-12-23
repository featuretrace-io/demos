package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"time"
)

// patience is how long a check waits for its data. Metrics come every 15
// seconds, and the restock job runs every 45.
const patience = 75 * time.Second

func runVerify(ctx context.Context, args []string) error {
	fs := newFlags("verify", "[flags]", `Use the shop in ways that touch each capability of FeatureTrace, then ask
FeatureTrace (its query API and its MCP server) what it made of them. It sets
three faults for a second each. Takes about a minute; ends with status 1 when
something is missing.`)
	base := fs.String("base", env("BASE", "http://localhost:"+env("DEMO_SHOP_PORT", "8080")), "the shop's address")
	if err := onlyFlags(fs, args); err != nil {
		return err
	}
	p, err := openPlatform()
	if err != nil {
		return err
	}
	return verify(ctx, openShop(*base), p)
}

func verify(ctx context.Context, s *shop, p *platform) error {
	v := &verifier{ctx: ctx, shop: s, platform: p, dashboard: s.dashboard(), since: time.Now().Add(-2 * time.Second)}
	fmt.Println("shopping, and breaking three things for a second each ...")
	if err := v.shopAround(); err != nil {
		return err
	}
	v.checkAll()
	fmt.Printf("\n%d checks passed, %d failed, %d not set up\n", v.passed, v.failed, v.open)
	if ctx.Err() != nil {
		return errors.New("stopped")
	}
	if v.failed > 0 {
		return fmt.Errorf("something is missing in FeatureTrace: see ✗ above")
	}
	return nil
}

type verifier struct {
	ctx       context.Context
	shop      *shop
	platform  *platform
	dashboard string
	since     time.Time

	// The traces of what it did, by their id.
	signIn, checkout, outage, slow, crash string
	browsed                               map[string]bool
	reportSeen                            string // before the report was done
	reportErr                             error

	passed, failed, open int
}

// ── Using the shop ──────────────────────────────────────────────────

func (v *verifier) shopAround() error {
	catalog, err := v.shop.books()
	if err != nil {
		return err
	}
	var books []book
	for _, b := range catalog {
		if !b.Limited {
			books = append(books, b)
		}
	}

	var together sync.WaitGroup
	defer together.Wait()
	together.Add(2)
	go func() { defer together.Done(); v.watchReport() }()
	go func() { defer together.Done(); v.browse(60) }()

	// A gold reader buys two books.
	r := newReport()
	reader := newVisitor(v.ctx, v.shop, r, books)
	var opened struct{ Token string }
	in := reader.do("", http.MethodPost, "/api/sessions", map[string]string{"email": "ada@northline.example", "password": "northline"}, &opened)
	if !in.ok() {
		return fmt.Errorf("ada cannot sign in: %s", in.why())
	}
	v.signIn, reader.token = in.trace, opened.Token
	var bought answer
	for range 4 {
		one, other := pick(books), pick(books)
		if one.SKU == other.SKU {
			continue
		}
		reader.add(one, 1)
		reader.add(other, 1)
		bought = reader.do("", http.MethodPost, "/api/orders", map[string]any{
			"items": []line{{one.SKU, 1}, {other.SKU, 1}}, "promo": "GOLD20", "card": card{"visa", "4242"}}, nil)
		if bought.ok() {
			break
		}
	}
	if !bought.ok() {
		return fmt.Errorf("ada cannot buy two books: %s", bought.why())
	}
	v.checkout = bought.trace

	// Three things break, each for one request.
	guest := newVisitor(v.ctx, v.shop, r, books)
	type trouble struct {
		service string
		fault   fault
		meet    func() answer
		into    *string
		fails   bool
	}
	for _, t := range []trouble{
		{"payments", fault{Mode: "outage", Share: 1, Only: "amex"}, func() answer {
			return guest.do("", http.MethodPost, "/api/orders", map[string]any{
				"email": "guest@mail.example", "items": []line{{pick(books).SKU, 1}}, "card": card{"amex", "3005"}}, nil)
		}, &v.outage, true},
		{"catalog", fault{Mode: "slow", Share: 1}, func() answer {
			return guest.do("", http.MethodGet, "/api/books/search?q=woolf", nil, nil)
		}, &v.slow, false},
		{"recommendations", fault{Mode: "broken", Share: 1}, func() answer {
			return guest.do("", http.MethodGet, "/api/books/"+books[0].SKU+"/details", nil, nil)
		}, &v.crash, false},
	} {
		if err := v.shop.breakIt(t.service, t.fault); err != nil {
			return err
		}
		met := t.meet()
		if err := v.shop.breakIt(t.service, fault{Mode: "off", Share: 1}); err != nil {
			return err
		}
		if failed := met.status == 0 || met.status >= 500; failed != t.fails {
			return fmt.Errorf("with %s on %s, the shop %s", t.fault.Mode, t.service, met.why())
		}
		*t.into = met.trace
	}
	return nil
}

// browse looks at the list of books again and again: the traffic that tail
// sampling is for.
func (v *verifier) browse(times int) {
	v.browsed = map[string]bool{}
	for range times {
		if got := v.shop.send(http.MethodGet, "/api/books", nil, nil, nil); got.ok() {
			v.browsed[got.trace] = true
		}
		if !pause(v.ctx, 40*time.Millisecond) {
			return
		}
	}
}

// watchReport asks for the sales report, which takes nine seconds, and looks
// for its trace in FeatureTrace before the answer is there.
func (v *verifier) watchReport() {
	done := make(chan answer, 1)
	start := time.Now()
	var last error
	go func() { done <- v.shop.send(http.MethodGet, "/api/reports/sales", nil, nil, nil) }()
	for {
		select {
		case got := <-done:
			if !got.ok() {
				v.reportErr = fmt.Errorf("the report %s", got.why())
			} else if v.reportSeen == "" {
				v.reportErr = fmt.Errorf("the report was done in %s, and its trace not seen before (%v)", got.took.Round(100*time.Millisecond), last)
			}
			return
		case <-time.After(400 * time.Millisecond):
			if v.reportSeen != "" {
				continue
			}
			traces, err := v.traces("reports", start.Add(-time.Second))
			if last = err; len(traces) > 0 {
				v.reportSeen = fmt.Sprintf("seen after %s, while it was running", time.Since(start).Round(100*time.Millisecond))
			}
		}
	}
}

// ── What the platform answers ───────────────────────────────────────

type trace struct {
	ID         string   `json:"trace_id"`
	Feature    string   `json:"feature"`
	Features   []string `json:"features"`
	Services   []string `json:"services"`
	DurationMS float64  `json:"duration_ms"`
	Spans      int      `json:"spans"`
	Errors     int      `json:"errors"`
	KeepRules  []string `json:"keep_rules"`
}

type traceDetail struct {
	Trace trace `json:"trace"`
	Spans []struct {
		Name       string            `json:"name"`
		Service    string            `json:"service"`
		Feature    string            `json:"feature"`
		Attributes map[string]string `json:"attributes"`
	} `json:"spans"`
	Logs []struct {
		Service string `json:"service"`
	} `json:"logs"`
}

type health struct {
	Requests int     `json:"requests"`
	Errors   int     `json:"errors"`
	P95      float64 `json:"p95_ms"`
}

type feature struct {
	Name     string   `json:"name"`
	Services []string `json:"services"`
	Health   *health  `json:"health"`
	Rollup   *struct {
		Parts  int    `json:"parts"`
		Health health `json:"health"`
	} `json:"rollup"`
}

func (v *verifier) after(from time.Time) url.Values {
	return url.Values{"from": {from.UTC().Format(time.RFC3339)}}
}

func (v *verifier) traces(feature string, from time.Time) ([]trace, error) {
	q := v.after(from)
	q.Set("feature", feature)
	q.Set("limit", "500")
	var out struct{ Traces []trace }
	err := v.platform.get("/v1/traces", q, &out)
	return out.Traces, err
}

func (v *verifier) trace(id string) (traceDetail, error) {
	var out traceDetail
	err := v.platform.get("/v1/traces/"+id, nil, &out)
	return out, err
}

func (v *verifier) feature(name string) (feature, error) {
	q := v.after(time.Now().Add(-time.Hour))
	q.Set("rollup", "true")
	var out struct{ Features []feature }
	if err := v.platform.get("/v1/features", q, &out); err != nil {
		return feature{}, err
	}
	for _, f := range out.Features {
		if f.Name == name {
			return f, nil
		}
	}
	return feature{}, fmt.Errorf("no feature %s yet", name)
}

type series struct {
	Labels map[string]string `json:"labels"`
	Value  float64           `json:"value"`
	Points []struct {
		Exemplars []string `json:"exemplars"`
	} `json:"points"`
}

func (v *verifier) metric(name, agg string, by ...string) ([]series, error) {
	var out struct{ Series []series }
	err := v.platform.ask(http.MethodPost, "/v1/metrics/query", m{"metric": name, "agg": agg, "by": by, "limit": 50}, &out)
	if err == nil && len(out.Series) == 0 {
		err = fmt.Errorf("no %s yet", name)
	}
	return out.Series, err
}

func values(all []series, label string) string {
	parts := make([]string, 0, len(all))
	for _, one := range all {
		parts = append(parts, fmt.Sprintf("%s %.4g", one.Labels[label], one.Value))
	}
	return strings.Join(parts, ", ")
}

// ── The checks ──────────────────────────────────────────────────────

// notSetUp is something the workspace may have and does not: no failure.
type notSetUp string

func (n notSetUp) Error() string { return string(n) }

// settled is a failure that waiting does not change.
type settled struct{ error }

// check asks until the answer is there, or patience runs out.
func (v *verifier) check(about string, ask func() (string, error)) {
	deadline := time.Now().Add(patience)
	for {
		found, err := ask()
		var open notSetUp
		var final settled
		switch {
		case err == nil:
			v.passed++
			fmt.Printf("  ✓ %s\n      %s\n", about, found)
			return
		case errors.As(err, &open):
			v.open++
			fmt.Printf("  – %s\n      %s\n", about, open)
			return
		case errors.As(err, &final) || time.Now().After(deadline) || !pause(v.ctx, 1500*time.Millisecond):
			v.failed++
			fmt.Printf("  ✗ %s\n      %v\n", about, err)
			return
		}
	}
}

func (v *verifier) kept(id string, enough func(traceDetail) error) func() (string, error) {
	return func() (string, error) {
		t, err := v.trace(id)
		if err != nil {
			return "", fmt.Errorf("trace %s is not there: %w", id, err)
		}
		if enough != nil {
			if err := enough(t); err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("kept by %s, %.0f ms, %s", strings.Join(t.Trace.KeepRules, " and "), t.Trace.DurationMS, traceLink(v.dashboard, id)), nil
	}
}

func section(name string) { fmt.Printf("\n%s\n", name) }

func (v *verifier) checkAll() {
	section("Traces")
	v.check("one checkout is one trace, from the door to the parcel: nginx, Node, Go and Python", func() (string, error) {
		t, err := v.trace(v.checkout)
		if err != nil {
			return "", err
		}
		for _, service := range []string{"storefront", "orders-api", "accounts-api", "catalog-api", "inventory-api", "payments-api", "cart-api", "fulfilment-worker"} {
			if !slices.Contains(t.Trace.Services, service) {
				return "", fmt.Errorf("trace %s has no span of %s: %v", v.checkout, service, t.Trace.Services)
			}
		}
		return fmt.Sprintf("%d spans, %d log lines, %d services, %s", len(t.Spans), len(t.Logs), len(t.Trace.Services), traceLink(v.dashboard, v.checkout)), nil
	})
	v.check("plain OpenTelemetry works without our SDK: nginx and Python", func() (string, error) {
		t, err := v.trace(v.checkout)
		if err != nil {
			return "", err
		}
		count := map[string]int{}
		for _, span := range t.Spans {
			count[span.Service]++
		}
		if count["storefront"] == 0 || count["fulfilment-worker"] < 3 {
			return "", fmt.Errorf("spans by service: %v", count)
		}
		return fmt.Sprintf("%d span of nginx, %d of the Python worker", count["storefront"], count["fulfilment-worker"]), nil
	})

	section("Features")
	v.check("a dot makes a part, and the parts add up", func() (string, error) {
		f, err := v.feature("checkout")
		if err != nil {
			return "", err
		}
		parts := []string{"pricing", "stock", "payment", "fraud"}
		if f.Rollup == nil || f.Rollup.Parts < len(parts) {
			return "", fmt.Errorf("checkout has too few parts: %+v", f.Rollup)
		}
		for _, part := range parts {
			if _, err := v.feature("checkout." + part); err != nil {
				return "", err
			}
		}
		return fmt.Sprintf("checkout has %d parts, with pricing, stock, payment and fraud among them", f.Rollup.Parts), nil
	})
	v.check("nginx names no feature: the trace gives it one", func() (string, error) {
		t, err := v.trace(v.checkout)
		if err != nil {
			return "", err
		}
		for _, span := range t.Spans {
			if span.Service == "storefront" && span.Attributes["featuretrace.feature.source"] == "propagated" {
				return "its span is under " + span.Feature, nil
			}
		}
		return "", fmt.Errorf("no span of nginx with a propagated feature in %s", v.checkout)
	})
	v.check("a resource attribute names one, without code: recommendations", func() (string, error) {
		all, err := v.metric("featuretrace.requests", "sum", "feature", "service")
		if err != nil {
			return "", err
		}
		for _, one := range all {
			if one.Labels["service"] == "recommendations-api" && one.Labels["feature"] == "recommendations" {
				return fmt.Sprintf("%.0f requests of recommendations-api in the last hour", one.Value), nil
			}
		}
		return "", fmt.Errorf("recommendations-api has no request under recommendations")
	})
	v.check("a rule of the agent names one, without touching the service: restock", func() (string, error) {
		f, err := v.feature("restock")
		if err != nil {
			return "", err
		}
		if f.Health == nil {
			return "", fmt.Errorf("no health yet")
		}
		return fmt.Sprintf("the job ran %d times in the last hour", f.Health.Requests), nil
	})

	section("Tail sampling")
	v.check("a failed checkout is kept", v.kept(v.outage, func(t traceDetail) error {
		if t.Trace.Errors == 0 {
			return fmt.Errorf("trace %s has no error", v.outage)
		}
		return nil
	}))
	v.check("a slow search is kept", v.kept(v.slow, nil))
	v.check("a gold reader is kept, whatever they do", v.kept(v.signIn, nil))
	v.check("a long report is there before it is done", func() (string, error) {
		if v.reportErr != nil {
			return "", settled{v.reportErr}
		}
		return v.reportSeen, nil
	})
	v.check("browsing is mostly dropped, and counted all the same", func() (string, error) {
		traces, err := v.traces("catalog", v.since)
		if err != nil {
			return "", err
		}
		kept := 0
		for _, t := range traces {
			if v.browsed[t.ID] {
				kept++
			}
		}
		var out struct{ Points []health }
		// The agent counts in steps of 15 seconds, each under the time it began.
		from := v.since.Add(-15 * time.Second).Truncate(time.Minute)
		if err := v.platform.get("/v1/features/catalog/health", v.after(from), &out); err != nil {
			return "", err
		}
		counted := 0
		for _, point := range out.Points {
			counted += point.Requests
		}
		if counted < len(v.browsed) {
			return "", fmt.Errorf("%d requests sent and %d counted", len(v.browsed), counted)
		}
		if kept > len(v.browsed)/2 {
			return "", fmt.Errorf("%d of %d traces kept: is there a sampling rule?", kept, len(v.browsed))
		}
		return fmt.Sprintf("%d requests sent, %d traces kept, %d requests counted", len(v.browsed), kept, counted), nil
	})

	section("Logs")
	v.check("every line of a request is on its trace, whichever container wrote it", func() (string, error) {
		t, err := v.trace(v.checkout)
		if err != nil {
			return "", err
		}
		from := map[string]int{}
		for _, line := range t.Logs {
			from[line.Service]++
		}
		if len(from) < 6 {
			return "", fmt.Errorf("log lines of %d services only: %v", len(from), from)
		}
		return fmt.Sprintf("%d lines from %d services", len(t.Logs), len(from)), nil
	})
	v.check("they can be searched by their words", func() (string, error) {
		q := v.after(v.since)
		q.Set("search", "card authorized")
		q.Set("trace_id", v.checkout)
		var out struct {
			Records []struct{ Message, Service string }
		}
		if err := v.platform.get("/v1/logs", q, &out); err != nil {
			return "", err
		}
		if len(out.Records) == 0 {
			return "", fmt.Errorf("no line says card authorized on trace %s", v.checkout)
		}
		return fmt.Sprintf("%q by %s", out.Records[0].Message, out.Records[0].Service), nil
	})

	section("Errors")
	v.check("a crash is one signature, with the line it came from", func() (string, error) {
		var out struct {
			Signatures []struct {
				Signature, Title, Frame, State string
				Count                          int
			}
		}
		q := v.after(time.Now().Add(-time.Hour))
		q.Set("service", "recommendations-api")
		if err := v.platform.get("/v1/error-signatures", q, &out); err != nil {
			return "", err
		}
		for _, one := range out.Signatures {
			if strings.Contains(one.Title, "TypeError") && one.Frame != "" {
				return fmt.Sprintf("%s in %s: %d times, %s, %s/errors/%s", one.Title, one.Frame, one.Count, one.State, v.dashboard, one.Signature), nil
			}
		}
		return "", fmt.Errorf("no TypeError with a frame among %d signatures of recommendations-api", len(out.Signatures))
	})
	v.check("the page the crash was behind still answered, and the trace has both", v.kept(v.crash, func(t traceDetail) error {
		if t.Trace.Errors == 0 || !slices.Contains(t.Trace.Services, "recommendations-api") || !slices.Contains(t.Trace.Services, "catalog-api") {
			return fmt.Errorf("trace %s: %d errors, services %v", v.crash, t.Trace.Errors, t.Trace.Services)
		}
		return nil
	}))

	section("Services and deploys")
	v.check("every service is there, with the version it runs", func() (string, error) {
		var out struct {
			Services []struct{ Service, Version string }
		}
		if err := v.platform.get("/v1/services", v.after(time.Now().Add(-time.Hour)), &out); err != nil {
			return "", err
		}
		var found, missing []string
		for _, name := range deployable {
			at := slices.IndexFunc(out.Services, func(s struct{ Service, Version string }) bool { return s.Service == name && s.Version != "" })
			if at < 0 {
				missing = append(missing, name)
			} else {
				found = append(found, name+" "+out.Services[at].Version)
			}
		}
		if missing != nil {
			return "", fmt.Errorf("missing, or without a version: %s", strings.Join(missing, ", "))
		}
		return strings.Join(found, ", "), nil
	})
	v.check("a deploy is compared with what ran before", func() (string, error) {
		var all struct {
			Deploys []struct {
				Service, Version, Source, Commit string
				Initial                          bool
			}
		}
		if err := v.platform.get("/v1/deploys", v.after(time.Now().Add(-24*time.Hour)), &all); err != nil {
			return "", err
		}
		for _, d := range all.Deploys {
			if d.Initial || d.Commit == "" {
				continue
			}
			var out struct {
				Verdict       string
				Before, After health
			}
			if err := v.platform.get("/v1/deploys/"+d.Service+"/"+d.Version, nil, &out); err != nil {
				return "", err
			}
			if out.Verdict == "" {
				return "", fmt.Errorf("no verdict on %s %s", d.Service, d.Version)
			}
			return fmt.Sprintf("%s %s (commit %s): %s, from %d errors in %d requests to %d in %d", d.Service, d.Version, d.Commit,
				out.Verdict, out.Before.Errors, out.Before.Requests, out.After.Errors, out.After.Requests), nil
		}
		return "", notSetUp("nothing was deployed today: ./demo deploy payments-api 2.5.0")
	})

	section("Metrics")
	v.check("counters of the shop, split by a label", func() (string, error) {
		all, err := v.metric("orders.placed", "sum", "tier")
		return "orders in the last hour: " + values(all, "tier"), err
	})
	v.check("percentiles of a histogram, and a trace behind the number", func() (string, error) {
		all, err := v.metric("payments.acquirer.duration", "p95", "brand")
		if err != nil {
			return "", err
		}
		for _, one := range all {
			for _, point := range one.Points {
				if len(point.Exemplars) > 0 {
					return fmt.Sprintf("p95 in seconds: %s; for example %s", values(all, "brand"), traceLink(v.dashboard, point.Exemplars[0])), nil
				}
			}
		}
		return "", fmt.Errorf("no example trace on any point")
	})
	v.check("gauges", func() (string, error) {
		all, err := v.metric("inventory.stock", "avg", "genre")
		return "books on the shelf: " + values(all, "genre"), err
	})
	v.check("Prometheus endpoints, scraped by the agent: Postgres and Valkey", func() (string, error) {
		connections, err := v.metric("pg_stat_database_numbackends", "avg", "datname")
		if err != nil {
			return "", err
		}
		memory, err := v.metric("redis_memory_used_bytes", "max")
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%d databases, Valkey at %.1f MB", len(connections), memory[0].Value/1e6), nil
	})

	section("Targets and alerts")
	v.check("SLOs", func() (string, error) {
		var out struct {
			Slos []struct {
				Feature, Kind, Status string
			}
		}
		if err := v.platform.get("/v1/slos", nil, &out); err != nil {
			return "", err
		}
		if len(out.Slos) == 0 {
			return "", notSetUp("no feature has a target: open one and set it, " + v.dashboard + "/features/checkout")
		}
		found := make([]string, 0, len(out.Slos))
		for _, one := range out.Slos {
			found = append(found, strings.TrimSpace(one.Feature+" "+one.Kind+" "+one.Status))
		}
		return strings.Join(found, ", "), nil
	})
	v.check("alerts", func() (string, error) {
		var out struct {
			Alerts []struct{ Name, State string }
		}
		if err := v.platform.get("/v1/alerts", nil, &out); err != nil {
			return "", err
		}
		if len(out.Alerts) == 0 {
			return "", notSetUp("no rule: " + v.dashboard + "/alerts")
		}
		found := make([]string, 0, len(out.Alerts))
		for _, one := range out.Alerts {
			found = append(found, strings.TrimSpace(one.Name+" "+one.State))
		}
		return strings.Join(found, ", "), nil
	})

	section("For AI clients (MCP)")
	v.check("the tools are there", func() (string, error) {
		var out struct {
			Tools []struct{ Name string }
		}
		if err := v.platform.mcp("tools/list", m{}, &out); err != nil {
			return "", err
		}
		if len(out.Tools) == 0 {
			return "", fmt.Errorf("no tools")
		}
		return fmt.Sprintf("%d tools at %s/mcp", len(out.Tools), v.platform.url), nil
	})
	v.check("explain_trace finds what failed first", func() (string, error) {
		said, err := v.platform.tool("explain_trace", m{"trace_id": v.outage})
		if err != nil {
			return "", err
		}
		if !strings.Contains(said, "payments-api") {
			return "", fmt.Errorf("no word of payments-api: %.300s", said)
		}
		for line := range strings.Lines(said) {
			if strings.Contains(line, "payments-api") {
				return strings.TrimSpace(line), nil
			}
		}
		return "", nil
	})

	section("The agent")
	v.check("it runs, and says so", func() (string, error) {
		var out struct {
			Agents []struct {
				Version, Hostname string
				PolicySource      string `json:"policy_source"`
			}
		}
		if err := v.platform.get("/v1/agents", nil, &out); err != nil {
			return "", err
		}
		if len(out.Agents) == 0 {
			return "", fmt.Errorf("no agent in the last minutes")
		}
		a := out.Agents[0]
		return fmt.Sprintf("version %s on %s, with the rules of its %s", a.Version, a.Hostname, a.PolicySource), nil
	})
}

func verifyIfPossible(ctx context.Context, s *shop) error {
	p, err := openPlatform()
	if err != nil {
		fmt.Fprintln(os.Stderr, "no check at the end:", err)
		return nil
	}
	return verify(ctx, s, p)
}
