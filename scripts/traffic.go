package main

import (
	"flag"
	"fmt"
	"os"
	"strings"
)

func runTraffic(args []string) error {
	fs := flag.NewFlagSet("traffic", flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, `usage: go run ./scripts traffic [flags]

Browsing and search dominate. Checkout is rare, which is what makes tail
sampling visible: most traces are dropped, and the checkout feature is kept.

`)
		fs.PrintDefaults()
	}
	base := fs.String("base", env("BASE", "http://localhost:8080"), "shop origin")
	profile := fs.String("profile", "steady", "steady or stress")
	seconds := fs.Float64("seconds", -1, "how long to run; the profile picks the default")
	browse := fs.Float64("browse", -1, "catalog requests per second")
	search := fs.Float64("search", -1, "search requests per second")
	checkout := fs.Float64("checkout", -1, "checkout requests per second")
	fs.Parse(args)

	var defaults [4]float64
	switch *profile {
	case "steady":
		defaults = [4]float64{30, 20, 6, 1}
	case "stress":
		defaults = [4]float64{60, 50, 20, 3}
	default:
		return fmt.Errorf("profile must be steady or stress")
	}
	rates := [4]*float64{seconds, browse, search, checkout}
	for i, value := range rates {
		if *value < 0 {
			*value = defaults[i]
		}
	}

	stats, err := runLoad(strings.TrimRight(*base, "/"), *seconds, *browse, *search, *checkout)
	if err != nil {
		return err
	}
	printDone(stats)
	return nil
}
