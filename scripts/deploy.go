package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"time"
)

// release is a version somebody wrote for this demo, with what its deploy
// says about itself. Each image holds all of its service's releases; the
// version it is started with chooses.
type release struct {
	service, version, commit, author, about string
}

var releases = []release{
	{"payments-api", "2.4.0", "8f21c0d", "Imani", "What runs at first"},
	{"payments-api", "2.5.0", "c4e97a1", "Tomas", "Print the discount on the card statement. Crashes on a discounted order of one book"},
	{"payments-api", "2.5.1", "d10b3f6", "Tomas", "Repair the statement of one-book orders"},
	{"catalog-api", "1.4.0", "51aa7e2", "Noor", "What runs at first"},
	{"catalog-api", "1.5.0", "e8806bd", "Noor", "Fresh ratings on the list of books. Asks the database once per book"},
	{"catalog-api", "1.5.1", "f3c2d94", "Imani", "Ask for all the ratings at once"},
}

var deployable = []string{"storefront", "catalog-api", "orders-api", "accounts-api", "cart-api", "inventory-api",
	"payments-api", "recommendations-api", "fulfilment-worker"}

// releaseOf finds the code behind a version. 2.5.0-2 is 2.5.0, shipped again.
func releaseOf(service, version string) release {
	code, _, _ := strings.Cut(version, "-")
	for _, r := range releases {
		if r.service == service && r.version == code {
			r.version = version
			return r
		}
	}
	return release{service: service, version: version, about: "Another version number, the same code"}
}

func runDeploy(ctx context.Context, args []string) error {
	fs := newFlags("deploy", "<service> <version> [flags]", `Restart one service as another version, and tell FeatureTrace as CI would:
POST /v1/deploys with the commit, who and what. FeatureTrace compares before
and after by itself. A deploy nobody announced shows up too, from the version
in the telemetry: -quiet tries that.

Any version number works. These have code of their own:

`+releaseList()+`
FeatureTrace dates a deploy by the first time it sees the version: the same
number again is no new deploy. To ship one again, add a dash and anything:
2.5.0-2 runs the code of 2.5.0.

The version lasts until the service is started again by docker compose up: put
it in .env (PAYMENTS_API_VERSION and so on) to keep it.`)
	quiet := fs.Bool("quiet", false, "do not announce it")
	words, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(words) != 2 {
		fs.Usage()
		return fmt.Errorf("a service and a version are required")
	}
	r := releaseOf(words[0], words[1])
	changed, err := r.ship(ctx, !*quiet)
	if err != nil {
		return err
	}
	if !changed {
		fmt.Printf("%s already runs %s\n", r.service, r.version)
		return nil
	}
	fmt.Printf("%s runs %s: %s\n", r.service, r.version, r.about)
	base := openShop(env("BASE", "http://localhost:"+env("DEMO_SHOP_PORT", "8080")))
	fmt.Printf("compare: %s/services/%s/deploys/%s (after a minute, with shoppers in the shop before and after)\n", base.dashboard(), r.service, r.version)
	return nil
}

func releaseList() string {
	var b strings.Builder
	for _, r := range releases {
		fmt.Fprintf(&b, "  %-13s %s  %s\n", r.service, r.version, r.about)
	}
	return b.String()
}

// ship starts the service as this version and says whether that changed
// anything.
func (r release) ship(ctx context.Context, announce bool) (changed bool, err error) {
	known := false
	for _, service := range deployable {
		known = known || service == r.service
	}
	if !known {
		return false, fmt.Errorf("no service %q: one of %s", r.service, strings.Join(deployable, ", "))
	}
	before, err := compose(ctx, nil, "ps", "-q", r.service)
	if err != nil {
		return false, err
	}
	if before == "" {
		return false, fmt.Errorf("%s is not running: docker compose up -d first", r.service)
	}
	variable := strings.ToUpper(strings.ReplaceAll(r.service, "-", "_")) + "_VERSION=" + r.version
	if _, err := compose(ctx, []string{variable}, "up", "-d", "--no-deps", "--wait", r.service); err != nil {
		return false, err
	}
	after, err := compose(ctx, nil, "ps", "-q", r.service)
	if err != nil {
		return false, err
	}
	if before == after {
		return false, nil
	}
	if announce {
		return true, r.announce(ctx)
	}
	return true, nil
}

// announce is the step a pipeline takes after a deploy. curl does as well:
//
//	curl -X POST https://<workspace>.ingest.featuretrace.io/v1/deploys \
//	  -H "authorization: Bearer $FEATURETRACE_API_KEY" \
//	  -d '{"service":"payments-api","version":"2.5.0","commit":"c4e97a1"}'
func (r release) announce(ctx context.Context) error {
	key := env("FEATURETRACE_API_KEY", "")
	if key == "" {
		return fmt.Errorf("deployed, not announced: no FEATURETRACE_API_KEY in .env")
	}
	body, err := json.Marshal(map[string]string{
		"service": r.service, "version": r.version, "environment": "demo", "at": time.Now().UTC().Format(time.RFC3339),
		"commit": r.commit, "author": r.author, "description": r.about,
	})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, ingest()+"/v1/deploys", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("authorization", "Bearer "+key)
	req.Header.Set("content-type", "application/json")
	res, err := newClient(10 * time.Second).Do(req)
	if err != nil {
		return fmt.Errorf("deployed, not announced: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusAccepted {
		said, _ := io.ReadAll(io.LimitReader(res.Body, 300))
		return fmt.Errorf("deployed, not announced: %s %s", res.Status, strings.TrimSpace(string(said)))
	}
	return nil
}

// compose runs docker compose on this repository.
func compose(ctx context.Context, settings []string, args ...string) (string, error) {
	root := repository()
	if root == "" {
		return "", fmt.Errorf("a deploy restarts a service with docker compose: run ./demo on the machine itself, with Go installed")
	}
	cmd := exec.CommandContext(ctx, "docker", append([]string{"compose"}, args...)...)
	cmd.Dir = root
	cmd.Env = append(os.Environ(), settings...)
	var said bytes.Buffer
	cmd.Stderr = &said
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("docker compose %s: %w\n%s", strings.Join(args, " "), err, strings.TrimSpace(said.String()))
	}
	return strings.TrimSpace(string(out)), nil
}
