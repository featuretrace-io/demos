// Command scripts drives the Northline Books demo: steady traffic, a shop-wide
// incident under that traffic, or a watch on FeatureTrace Agent's keep/drop counters.
//
//	go run ./scripts traffic
//	go run ./scripts incident payment-outage
//	go run ./scripts stats
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	var err error
	switch os.Args[1] {
	case "traffic":
		err = runTraffic(os.Args[2:])
	case "incident":
		err = runIncident(os.Args[2:])
	case "stats":
		err = runStats(os.Args[2:])
	case "-h", "--help", "help":
		usage()
		return
	default:
		usage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func usage() {
	fmt.Fprintf(os.Stderr, `usage: go run ./scripts <command> [flags]

  traffic    browsing, search, and a little checkout
  incident   turn a fault on, run traffic, then clear it
  stats      print FeatureTrace Agent keep/drop counters

Run a command with -h for its flags.
`)
}
