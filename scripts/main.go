// Command scripts drives the Northline Books demo: shoppers, incidents,
// deploys, and a check of what FeatureTrace made of them. ../demo runs it.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
)

var commands = []struct {
	name, about string
	run         func(context.Context, []string) error
}{
	{"tour", "the whole story by itself, in about eleven minutes", runTour},
	{"traffic", "shoppers, for a minute or for good", runTraffic},
	{"incident", "break one thing while they shop, then repair it", runIncident},
	{"deploy", "ship another version of a service, good or bad", runDeploy},
	{"verify", "check every capability of FeatureTrace against the shop", runVerify},
	{"dashboards", "propose dashboards of the shop, over MCP", runDashboards},
	{"stats", "what the agent keeps and drops, live", runStats},
}

func main() {
	loadSettings()
	if len(os.Args) > 1 {
		for _, c := range commands {
			if c.name != os.Args[1] {
				continue
			}
			// The first Ctrl-C ends the command in order (the fault is
			// repaired, the numbers are printed), the second one at once.
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			context.AfterFunc(ctx, stop)
			if err := c.run(ctx, os.Args[2:]); err != nil {
				fmt.Fprintln(os.Stderr, err)
				os.Exit(1)
			}
			return
		}
	}
	fmt.Fprint(os.Stderr, "usage: ./demo <command> [flags]\n\n")
	for _, c := range commands {
		fmt.Fprintf(os.Stderr, "  %-12s%s\n", c.name, c.about)
	}
	fmt.Fprint(os.Stderr, "\n./demo <command> -h lists its flags.\n")
	if len(os.Args) < 2 || (os.Args[1] != "help" && os.Args[1] != "-h" && os.Args[1] != "--help") {
		os.Exit(2)
	}
}

func newFlags(name, takes, about string) *flag.FlagSet {
	fs := flag.NewFlagSet(name, flag.ExitOnError)
	fs.Usage = func() {
		fmt.Fprintf(os.Stderr, "usage: ./demo %s %s\n\n%s\n\n", name, takes, about)
		fs.PrintDefaults()
	}
	return fs
}

// parse takes flags before the words or after them: Go's flag package stops
// at the first word, so it is asked again from past it.
func parse(fs *flag.FlagSet, args []string) (words []string, err error) {
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		if fs.NArg() == 0 {
			return words, nil
		}
		words, args = append(words, fs.Arg(0)), fs.Args()[1:]
	}
}

func onlyFlags(fs *flag.FlagSet, args []string) error {
	words, err := parse(fs, args)
	if err == nil && len(words) > 0 {
		fs.Usage()
		return fmt.Errorf("%q is not a flag", words[0])
	}
	return err
}
