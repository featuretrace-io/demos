// Command payments-api charges cards. It scores the risk of a charge, then
// asks the card acquirer, a pretend one inside this process. orders-api calls
// it on the checkout's trace.
package main

import (
	"context"
	"errors"
	"math/rand/v2"
	"net/http"
	"slices"
	"time"

	"featuretrace.io/demo/shop/shopkit"
	"featuretrace.io/sdk"
)

const slowDelay = 1500 * time.Millisecond

// Counted for every charge, whatever the agent keeps of its traces.
var (
	charges = sdk.NewCounter("payments.charges", sdk.Unit("{charge}"),
		sdk.Description("Charges asked of the card acquirer, by card brand and outcome: authorized, declined, refused (by our risk rules) or failed."))
	amounts = sdk.NewHistogram("payments.amount", sdk.Unit("USD"), sdk.Buckets(10, 15, 20, 30, 45, 60, 90, 150, 250),
		sdk.Description("What one authorized charge is worth."))
	acquirerTime = sdk.NewHistogram("payments.acquirer.duration", sdk.Unit("s"), sdk.Buckets(0.05, 0.1, 0.15, 0.2, 0.3, 0.5, 1, 1.5, 2, 3),
		sdk.Description("How long the acquirer took to answer, by card brand."))
	riskScore = sdk.NewHistogram("payments.risk.score", sdk.Buckets(10, 20, 30, 40, 50, 60, 70, 80, 90),
		sdk.Description("The risk score of a charge, 0 to 100. Over 90 it is refused."))
	refunds = sdk.NewCounter("payments.refunds", sdk.Unit("USD"),
		sdk.Description("Money given back."))
)

var brands = []string{"visa", "mastercard", "amex"}

// Cards that always fail, as payment providers have for tests: the last four
// digits choose how.
var declines = map[string]string{
	"0002": "card declined",
	"9995": "insufficient funds",
	"0069": "expired card",
}

const riskyCard = "6666"

type charge struct {
	AmountCents   int    `json:"amount_cents"`
	DiscountCents int    `json:"discount_cents"`
	Lines         int    `json:"lines"`
	OrderRef      string `json:"order_ref"`
	Tier          string `json:"customer_tier"`
	Card          struct {
		Brand string `json:"brand"`
		Last4 string `json:"last4"`
	} `json:"card"`
}

var errAcquirer = errors.New("payment processor unavailable")

type server struct {
	log    *sdk.Logger
	faults *shopkit.Faults
}

func main() {
	logger := sdk.NewLogger("payments-api")
	s := &server{log: logger, faults: shopkit.NewFaults("decline", "slow", "outage")}

	mux := http.NewServeMux()
	s.faults.Routes(mux, logger)
	mux.Handle("POST /charges", sdk.Feature("checkout.payment", http.HandlerFunc(s.charge)))
	mux.Handle("POST /refunds", sdk.Feature("orders.refund", http.HandlerFunc(s.refund)))
	shopkit.Serve(logger, mux)
}

func (s *server) charge(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	in := charge{Lines: 1}
	if err := shopkit.Read(r, &in); err != nil || in.AmountCents <= 0 {
		s.log.Warn(ctx, "invalid charge", map[string]any{"amount_cents": in.AmountCents})
		shopkit.Refuse(w, http.StatusBadRequest, "amount_cents must be positive")
		return
	}
	if !slices.Contains(brands, in.Card.Brand) {
		in.Card.Brand = "visa"
	}
	about := map[string]any{"amount_cents": in.AmountCents, "order_ref": in.OrderRef, "card.brand": in.Card.Brand}
	outcome := func(name string) { charges.Add(ctx, 1, sdk.Labels{"outcome": name, "brand": in.Card.Brand}) }

	if score := s.risk(ctx, in); score > 90 {
		about["risk.score"] = score
		s.log.Warn(ctx, "charge refused by risk rules", about)
		outcome("refused")
		shopkit.Refuse(w, http.StatusForbidden, "payment refused")
		return
	}
	declined, err := s.authorize(ctx, in)
	if err != nil {
		about["exception.type"] = "AcquirerError"
		about["exception.message"] = err.Error()
		about["service.version"] = shopkit.Version()
		s.log.Error(ctx, err.Error(), about)
		outcome("failed")
		shopkit.Refuse(w, http.StatusInternalServerError, err.Error())
		return
	}
	if declined != "" {
		about["decline.reason"] = declined
		s.log.Warn(ctx, declined, about)
		outcome("declined")
		shopkit.Refuse(w, http.StatusPaymentRequired, declined)
		return
	}

	statement := statementOf(in)
	id := "ch_" + shopkit.NewID()
	about["charge_id"] = id
	s.log.Info(ctx, "card authorized", about)
	outcome("authorized")
	amounts.Record(ctx, float64(in.AmountCents)/100, nil)
	shopkit.WriteJSON(w, http.StatusCreated, map[string]any{
		"id": id, "amount_cents": in.AmountCents, "status": "authorized", "statement": statement,
	})
}

// risk scores a charge: a part of checkout with a name of its own.
func (s *server) risk(ctx context.Context, in charge) (score int) {
	_ = shopkit.Step(shopkit.As(ctx, "checkout.fraud"), "score risk", nil, func(ctx context.Context) error {
		pause(4, 15)
		score = 5 + rand.IntN(35) + min(30, in.AmountCents/1000)
		if in.Tier == "gold" {
			score /= 2
		}
		if in.Card.Last4 == riskyCard {
			score = 97
		}
		riskScore.Record(ctx, float64(score), nil)
		if span, ok := sdk.SpanFromContext(ctx); ok {
			span.SetAttr("risk.score", score)
		}
		return nil
	})
	return score
}

// authorize asks the acquirer: why the card was declined, or an error when
// there was no answer.
func (s *server) authorize(ctx context.Context, in charge) (declined string, err error) {
	start := time.Now()
	attrs := map[string]any{"card.brand": in.Card.Brand, "peer.service": "acquirer"}
	err = shopkit.Step(ctx, "authorize "+in.Card.Brand, attrs, func(ctx context.Context) error {
		switch s.faults.Strikes(in.Card.Brand) {
		case "outage":
			pause(20, 60)
			return errAcquirer
		case "decline":
			declined = "card declined"
		case "slow":
			s.log.Warn(ctx, "card acquirer is slow", map[string]any{"delay_ms": slowDelay.Milliseconds(), "card.brand": in.Card.Brand})
			time.Sleep(slowDelay)
		}
		if in.Card.Brand == "amex" {
			pause(90, 220) // another network, always a little slower
		} else {
			pause(40, 130)
		}
		if reason := declines[in.Card.Last4]; reason != "" {
			declined = reason
		}
		return nil
	})
	acquirerTime.Record(ctx, time.Since(start).Seconds(), sdk.Labels{"brand": in.Card.Brand})
	return declined, err
}

func (s *server) refund(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	var in struct {
		ChargeID    string `json:"charge_id"`
		AmountCents int    `json:"amount_cents"`
	}
	if err := shopkit.Read(r, &in); err != nil || in.ChargeID == "" || in.AmountCents <= 0 {
		shopkit.Refuse(w, http.StatusBadRequest, "charge_id and amount_cents are required")
		return
	}
	about := map[string]any{"charge_id": in.ChargeID, "amount_cents": in.AmountCents}
	if s.faults.Strikes("") == "outage" {
		about["exception.type"] = "AcquirerError"
		about["exception.message"] = errAcquirer.Error()
		s.log.Error(ctx, errAcquirer.Error(), about)
		shopkit.Refuse(w, http.StatusInternalServerError, errAcquirer.Error())
		return
	}
	pause(60, 160)
	refunds.Add(ctx, float64(in.AmountCents)/100, nil)
	s.log.Info(ctx, "charge refunded", about)
	shopkit.WriteJSON(w, http.StatusCreated, map[string]any{"id": "re_" + shopkit.NewID(), "status": "refunded"})
}

// pause takes between low and high milliseconds, as a call over the network
// does.
func pause(low, high int) {
	time.Sleep(time.Duration(low+rand.IntN(high-low+1)) * time.Millisecond)
}
