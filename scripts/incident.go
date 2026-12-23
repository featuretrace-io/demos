package main

import (
	"context"
	"fmt"
	"time"
)

func runIncident(ctx context.Context, args []string) error {
	fs := newFlags("incident", "<name> [flags]", `Break one thing, keep shoppers coming, and repair it. The fault is in the
service itself, so your browser meets it too. It is repaired when the command
ends, however it ends.

  incident list          every incident, and where it shows
  incident clear         repair everything`)
	open := crowdFlags(fs, 60)
	share := fs.Float64("share", 0, "the share of requests it hits, over 0 up to 1; each incident has its own")
	alone := fs.Bool("alone", false, "send no shoppers: they come from elsewhere, or from your browser")
	named, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(named) != 1 {
		fs.Usage()
		return fmt.Errorf("one incident is required")
	}
	c, seconds, err := open()
	if err != nil {
		return err
	}
	if named[0] == "clear" {
		if err := c.shop.repair(); err != nil {
			return err
		}
		fmt.Println("everything works again")
		return nil
	}
	all, err := c.shop.incidents()
	if err != nil {
		return err
	}
	if named[0] == "list" {
		for _, one := range all {
			fmt.Printf("%-24s%s\n%-24s%s\n\n", one.ID, one.What, "", one.Look)
		}
		return nil
	}
	one, err := find(all, named[0])
	if err != nil {
		return err
	}
	if *share != 0 {
		one.Fault.Share = *share
	}

	dashboard := c.shop.dashboard()
	defer func() {
		if err := c.shop.breakIt(one.Service, fault{Mode: "off", Share: 1}); err != nil {
			fmt.Println(err)
			return
		}
		fmt.Printf("\n%s is repaired.\nLook: %s\n      %s\n", one.Service, one.Look, dashboard+one.Page)
	}()
	if err := c.shop.breakIt(one.Service, one.Fault); err != nil {
		return err
	}
	fmt.Printf("%s: %s\n", one.Title, one.What)
	ctx, stop := lasting(ctx, seconds)
	defer stop()
	if *alone {
		fmt.Printf("until Ctrl-C%s\n", map[bool]string{true: "", false: fmt.Sprintf(", or for %.0f s", seconds)}[seconds <= 0])
		<-ctx.Done()
		return nil
	}
	if err := c.watch(ctx); err != nil {
		return err
	}
	c.report.print(dashboard)
	return nil
}

func find(all []incident, id string) (incident, error) {
	for _, one := range all {
		if one.ID == id {
			return one, nil
		}
	}
	return incident{}, fmt.Errorf("no incident %q: incident list names them", id)
}

func pause(ctx context.Context, length time.Duration) bool {
	select {
	case <-ctx.Done():
		return false
	case <-time.After(length):
		return true
	}
}
