package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

// A scenario is a fault applied to every request, the way a downstream outage
// actually behaves. The shop UI writes the same modes.
var scenarios = map[string]struct {
	modes map[string]string
	look  string
}{
	"payment-outage": {
		modes: map[string]string{"payments": "outage", "inventory": "off", "catalog": "off"},
		look:  "FeatureTrace, level=error, feature=checkout. payments-api logs the 500.",
	},
	"card-declines": {
		modes: map[string]string{"payments": "decline", "inventory": "off", "catalog": "off"},
		look:  "feature=checkout. The 402 is a failure mark, so the trace is kept.",
	},
	"slow-acquirer": {
		modes: map[string]string{"payments": "slow", "inventory": "off", "catalog": "off"},
		look:  "feature=checkout. The waterfall's payments bar is the 1.5s wait.",
	},
	"stock-contention": {
		modes: map[string]string{"payments": "off", "inventory": "contention", "catalog": "off"},
		look:  "feature=checkout. inventory-api returns 409 and payments is never called.",
	},
	"warehouse-down": {
		modes: map[string]string{"payments": "off", "inventory": "outage", "catalog": "off"},
		look:  "level=error. The trace stops at inventory-api.",
	},
	"slow-search": {
		modes: map[string]string{"payments": "off", "inventory": "off", "catalog": "slow"},
		look:  "feature=search-books, kept by the slow rule. Healthy searches stay sampled.",
	},
	"clear": {
		modes: map[string]string{"payments": "off", "inventory": "off", "catalog": "off"},
		look:  "faults are off.",
	},
}

func runIncident(args []string) error {
	fs := flag.NewFlagSet("incident", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `usage: go run ./scripts incident <scenario> [flags]

The fault lives in the service, so the browser and this command see the same
outage. It is cleared when the command exits.

scenarios:
  payment-outage     charges return 500
  card-declines      charges return 402
  slow-acquirer      charges sleep 1.5s
  stock-contention   reservations return 409
  warehouse-down     reservations return 500
  slow-search        catalog search sleeps 1.2s
  clear              all faults off

`)
		fs.PrintDefaults()
	}
	base := fs.String("base", env("BASE", "http://localhost:8080"), "shop origin")
	seconds := fs.Float64("seconds", 45, "how long to run traffic")
	browse := fs.Float64("browse", 20, "catalog requests per second")
	search := fs.Float64("search", 6, "search requests per second")
	checkout := fs.Float64("checkout", 2, "checkout requests per second")
	// Flags go before the scenario or after it: Go's flag package stops at
	// the first word that is not one, so parse again from past it.
	var named []string
	for rest := args; ; {
		fs.Parse(rest)
		if fs.NArg() == 0 {
			break
		}
		named, rest = append(named, fs.Arg(0)), fs.Args()[1:]
	}
	if len(named) != 1 {
		fs.Usage()
		return fmt.Errorf("one scenario is required")
	}
	name := named[0]
	scenario, ok := scenarios[name]
	if !ok {
		fs.Usage()
		return fmt.Errorf("unknown scenario %q", name)
	}

	origin := strings.TrimRight(*base, "/")
	fmt.Printf("incident %s: payments=%s inventory=%s catalog=%s\n",
		name, scenario.modes["payments"], scenario.modes["inventory"], scenario.modes["catalog"])
	if name != "clear" {
		defer func() {
			fmt.Println("clearing faults")
			if err := applyChaos(origin, scenarios["clear"].modes); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		}()
	}
	if err := applyChaos(origin, scenario.modes); err != nil {
		return err
	}
	if name == "clear" {
		fmt.Println(scenario.look)
		return nil
	}
	if _, err := runLoad(origin, *seconds, *browse, *search, *checkout); err != nil {
		return err
	}
	fmt.Println("look in", scenario.look)
	fmt.Println("stats:  go run ./scripts stats")
	return nil
}
