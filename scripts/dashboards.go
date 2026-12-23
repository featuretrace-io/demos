package main

import (
	"context"
	"fmt"
	"strings"
)

type m = map[string]any

func chart(kind, title, metric, agg string, by ...string) m {
	query := m{"metric": metric, "agg": agg}
	if len(by) > 0 {
		query["by"] = by
	}
	return m{"kind": kind, "title": title, "query": query}
}

func wide(panel m) m { panel["wide"] = true; return panel }

func only(panel m, label string, values ...string) m {
	panel["query"].(m)["where"] = []m{{"label": label, "values": values}}
	return panel
}

// proposals are three dashboards, by who opens them.
var proposals = []m{
	{
		"title": "Shop: orders and money", "description": "For whoever runs the shop. Start with what checkouts die of.",
		"range": m{"last": "1h"},
		"panels": []m{
			chart("stat", "Orders", "orders.placed", "sum"),
			chart("stat", "Taken in", "orders.revenue", "sum"),
			chart("stat", "Taken off by promo codes", "orders.discounts", "sum"),
			chart("line", "Orders, by who buys", "orders.placed", "sum", "tier"),
			chart("line", "Checkouts lost, by step", "checkout.failures", "sum", "step"),
			wide(chart("table", "Charges, by card and outcome", "payments.charges", "sum", "brand", "outcome")),
			{"kind": "health", "title": "The features that sell", "filter": m{"features": []string{"checkout.*", "cart.*", "account.*"}}},
		},
	},
	{
		"title": "Checkout: is it us or the acquirer", "description": "For whoever is on call. A red checkout with a slow acquirer is theirs.",
		"range": m{"last": "1h"},
		"panels": []m{
			{"kind": "health", "title": "Checkout and its parts", "wide": true, "filter": m{"features": []string{"checkout.*"}}},
			chart("line", "What an authorization takes, p95 by card", "payments.acquirer.duration", "p95", "brand"),
			only(chart("line", "Failed charges, by card", "payments.charges", "sum", "brand"), "outcome", "failed"),
			wide(only(chart("line", "Requests of payments-api, by version", "featuretrace.requests", "sum", "version"), "service", "payments-api")),
			{"kind": "errors", "title": "What breaks", "wide": true, "filter": m{"features": []string{"checkout.*"}}},
			{"kind": "slow_traces", "title": "The slowest checkouts", "wide": true, "filter": m{"features": []string{"checkout.*"}}},
		},
	},
	{
		"title": "Warehouse and stores", "description": "Work that no request waits for, and the databases under it.",
		"range": m{"last": "1h"},
		"note":  "Postgres and Valkey come from their Prometheus exporters: nothing in the shop was changed for them.",
		"panels": []m{
			chart("line", "Paid orders that have not left", "fulfilment.backlog", "max"),
			chart("line", "From paid to parcel, p95", "fulfilment.lead_time", "p95"),
			chart("table", "Parcels, by carrier and outcome", "fulfilment.shipments", "sum", "carrier", "outcome"),
			wide(chart("line", "Books on the shelf, by genre", "inventory.stock", "avg", "genre")),
			chart("line", "Postgres connections, by database", "pg_stat_database_numbackends", "avg", "datname"),
			chart("line", "Valkey memory", "redis_memory_used_bytes", "max"),
		},
	},
}

func runDashboards(ctx context.Context, args []string) error {
	fs := newFlags("dashboards", "", `Propose three dashboards of the shop through propose_dashboard, the MCP tool
an AI client uses. FeatureTrace checks every chart against the data and
answers with a link: you see the charts with real numbers, and save them or
not. Nothing is saved before that. Give the shop a minute of traffic first.`)
	if err := onlyFlags(fs, args); err != nil {
		return err
	}
	p, err := openPlatform()
	if err != nil {
		return err
	}
	return p.propose(ctx)
}

func (p *platform) propose(ctx context.Context) error {
	for _, proposal := range proposals {
		if ctx.Err() != nil {
			return nil
		}
		said, err := p.tool("propose_dashboard", proposal)
		if err != nil {
			return err
		}
		link := ""
		for line := range strings.Lines(said) {
			if at, ok := strings.CutPrefix(line, "Open it: "); ok {
				link = strings.TrimSpace(at)
			}
			if strings.Contains(line, "Warning:") {
				fmt.Println("  " + strings.TrimSpace(line))
			}
		}
		fmt.Printf("%-36s %s\n", proposal["title"], link)
	}
	fmt.Println("each waits a week for somebody to save it")
	return nil
}
