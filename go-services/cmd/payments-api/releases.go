package main

import (
	"fmt"
	"strings"

	"featuretrace.io/demo/shop/shopkit"
)

// Releases of payments-api, for the deploy part of the demo
// (./demo deploy). One image holds them all; the version it is
// started with chooses.
//
//	2.4.0  what runs at first
//	2.5.0  prints the discount on the card statement, line by line, and
//	       breaks on some orders
//	2.5.1  2.5.0, repaired
//
// What follows a dash is not looked at: 2.5.0-2 is 2.5.0, shipped again.
var release, _, _ = strings.Cut(shopkit.Version(), "-")

// statementOf is what the cardholder reads next to the charge.
func statementOf(in charge) string {
	switch release {
	case "2.5.0":
		return statementV250(in)
	case "2.5.1":
		return statementV251(in)
	}
	return "NORTHLINE BOOKS"
}

// The bug: the discount is shared over the lines after the first, and an
// order of one line has none. Tests had orders of two.
func statementV250(in charge) string {
	if in.DiscountCents == 0 {
		return "NORTHLINE BOOKS"
	}
	perLine := in.DiscountCents / (in.Lines - 1)
	return fmt.Sprintf("NORTHLINE BOOKS -%d.%02d/LINE", perLine/100, perLine%100)
}

func statementV251(in charge) string {
	if in.DiscountCents == 0 || in.Lines < 1 {
		return "NORTHLINE BOOKS"
	}
	perLine := in.DiscountCents / in.Lines
	return fmt.Sprintf("NORTHLINE BOOKS -%d.%02d/LINE", perLine/100, perLine%100)
}
