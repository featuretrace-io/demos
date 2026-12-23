# Northline Books, a demo of FeatureTrace

Northline Books is a small online bookshop with the FeatureTrace Agent beside it: nine services (nginx, Node, Go and Python), two stores, a queue, and shoppers to keep it busy. It breaks on command. Point the agent at your FeatureTrace workspace, break something, and see what you can find out.

```mermaid
flowchart LR
  browser([shoppers]) --> storefront[storefront<br>nginx]
  storefront --> catalog[catalog-api<br>Node]
  storefront --> accounts[accounts-api<br>Go]
  storefront --> cart[cart-api<br>Go]
  storefront --> orders[orders-api<br>Node]
  catalog --> recommendations[recommendations-api<br>Python]
  catalog --> inventory[inventory-api<br>Go]
  orders --> accounts
  orders --> cart
  orders --> catalog
  orders --> inventory
  orders --> payments[payments-api<br>Go]
  orders -. queue .-> fulfilment[fulfilment-worker<br>Python]
  fulfilment --> orders
  fulfilment --> inventory
```

catalog-api and orders-api keep their data in Postgres. Sessions, carts, the catalog cache and the queue are in Valkey (Redis).

## Start it

You need Docker with Compose, and a FeatureTrace workspace with an ingest API key. Everything else comes from public registries.

```bash
git clone https://github.com/featuretrace-io/demos.git
cd demos
cp .env.example .env      # your workspace (FEATURETRACE_TENANT) and its key (FEATURETRACE_API_KEY)
docker compose up --build -d
```

| | |
| --- | --- |
| http://localhost:8080 | The shop. *Behind the counter* has the incidents, and a link from each of your requests to its trace |
| http://localhost:4318/stats | What the agent keeps and drops |

Buy a book, then look at your workspace: the checkout is there a few seconds later, as one trace.

**With the previous version of this demo on your machine**, run `docker compose up --build -d --remove-orphans`. Its orders stay.

## See it all in eleven minutes

```bash
./demo tour
```

Shoppers come in, and things go wrong one after another: two bad releases and their repairs, an outage, a slow search, a crash nobody notices, a queue that hangs. For each step, the tour says what happens and which page of FeatureTrace shows it. Keep the dashboard open next to it. It repairs everything it breaks, also when you stop it.

Every tour ships its releases under versions of its own, such as `2.5.0-1223.0211`, so you can run it again in the same workspace.

`./demo` runs with Go when you have it, and in a container when you do not (`tour` then skips the two releases).

| Command | |
| --- | --- |
| `./demo tour` | The whole story by itself. `-pace 0.5` halves everything but the releases |
| `./demo traffic` | Shoppers for a minute. `-seconds 0` is until you stop it, `-profile stress` is a busy day |
| `./demo incident payment-outage` | One incident, with shoppers in it. `./demo incident list` has all twelve |
| `./demo deploy payments-api 2.5.0` | Another version of a service, announced as CI would |
| `./demo verify` | Uses the shop, then checks each capability below in FeatureTrace. Needs a read key |
| `./demo dashboards` | Proposes three dashboards over MCP, for you to look at and save. Needs a read key |
| `./demo stats` | What the agent keeps and drops, live |

A read key (`ftr_…`) is made on the dashboard under *Settings*, *Read keys*, and goes into `.env` as `FEATURETRACE_READ_KEY`.

`docker compose --profile traffic up -d` keeps shoppers in the shop day and night.

## What shows what

| FeatureTrace | In the shop | Try |
| --- | --- | --- |
| **One trace across services**, spans and log lines together | A checkout goes through eight of the nine services. The parcel leaves seconds later through a queue, in the same trace | Buy a book, and open its trace from *Behind the counter* |
| **Features and their parts** | `checkout` has `checkout.pricing`, `.stock`, `.payment` and `.fraud`; `catalog`, `cart`, `account` and `orders` have theirs | *Features* |
| **Four ways to name a feature** | In code (`@Feature('checkout')`), from the trace (nginx names none), with a resource attribute (recommendations-api), with a rule in the agent (the restock job) | `feature-trace/featuretrace-agent.yaml` |
| **Tail sampling** | Failures, slow requests, checkouts and gold readers are kept. 5% of the rest is. The health of every feature is counted before that | `./demo traffic`, then `./demo stats` |
| **Long work, live** | The sales report takes nine seconds, and its trace is there before it is done | `curl localhost:8080/api/reports/sales` |
| **Error signatures** | One crash is one signature, with its line, however many readers met it | `./demo incident broken-recommendations` |
| **Deploys, before and after** | payments-api 2.5.0 crashes on some orders. catalog-api 1.5.0 fails at nothing and asks the database 24 times | `./demo deploy catalog-api 1.5.0` |
| **Metrics** of the application, with example traces | Orders, revenue, charges by card, stock by genre, parcels by carrier | *Metrics*, or `./demo dashboards` |
| **Metrics alone** | The worker hangs: healthy, no error, no slow request. Only the backlog grows | `./demo incident stuck-queue` |
| **Targets, error budgets and alerts** | Set them once, see below | `./demo incident payment-outage` |
| **Plain OpenTelemetry** | The Python services and nginx have no FeatureTrace code | `python-services/` |
| **Prometheus** | The agent reads the exporters of Postgres and Valkey | *Metrics*, `pg_` and `redis_` |
| **AI clients (MCP)** | Ask Claude or another MCP client why checkouts failed | *MCP* on the dashboard has the address and the setup |

## Set a target and an alert

This takes a minute on the dashboard, and gives the incidents somebody to wake up.

1. Open the feature `checkout` and give it an owner and targets: under 1% of requests failing, p95 under 1,000 ms. The feature now has two SLOs, each with an error budget.
2. Do the same for `catalog.search` (p95 under 300 ms) and `fulfilment` (under 5% failing).
3. Under *Alerts*, add a contact, then a rule on the targets of every feature.
4. Add a rule on the metric `fulfilment.backlog`: its maximum over 1 minute, over 5.

`./demo incident payment-outage` sets off the first rule, and `./demo incident stuck-queue` the second.

## Two bad releases

Each service reports its version (`service.version`). Another version is a deploy, with or without an announcement. `./demo deploy` restarts the service as that version and announces it the way a pipeline would:

```bash
curl -X POST https://$FEATURETRACE_TENANT.ingest.featuretrace.io/v1/deploys \
  -H "authorization: Bearer $FEATURETRACE_API_KEY" \
  -d '{"service":"payments-api","version":"2.5.0","commit":"c4e97a1"}'
```

| Release | What it does |
| --- | --- |
| payments-api 2.5.0 | Prints the discount on the card statement. Divides by zero when a discounted order has one book, after the card was charged |
| payments-api 2.5.1 | Repairs it |
| catalog-api 1.5.0 | Shows fresh ratings on the list of books. Asks the database once per book |
| catalog-api 1.5.1 | Repairs it |

How FeatureTrace compares:

- It takes the time since the deploy, up to an hour, and as long before it. So look while the release runs: what comes after it counts too, and an outage in the minutes before hides what a bad release did.
- It needs a minute, 30 requests on each side, and a difference that chance does not explain: keep `./demo traffic -profile stress -seconds 0` running next to it, from a few minutes before.
- A deploy is the first time a version is seen. The same number again is no new deploy. To ship one again, add a dash and anything: `2.5.0-2` runs the code of 2.5.0.

The next `docker compose up` goes back to the first releases, unless `.env` says otherwise (`PAYMENTS_API_VERSION=2.5.0`).

## The services

| Service | Written in | Watched with | Does |
| --- | --- | --- | --- |
| storefront | nginx, React | nginx's OpenTelemetry module | The page, and the door to the APIs. Opens every trace |
| catalog-api | Node, Nest | `@featuretrace/sdk` | Books, search, reviews |
| orders-api | Node, Nest | `@featuretrace/sdk` | Checkout, orders, refunds, the sales report |
| accounts-api | Go | `featuretrace.io/sdk` | Sign-in |
| cart-api | Go | `featuretrace.io/sdk` | Carts |
| inventory-api | Go | `featuretrace.io/sdk` | Stock |
| payments-api | Go | `featuretrace.io/sdk` | Cards, risk rules, refunds |
| recommendations-api | Python, FastAPI | OpenTelemetry | What else to read |
| fulfilment-worker | Python | OpenTelemetry | Ships paid orders, refills the shelves |

Where to look in the code:

- **A feature on a route:** `backend/apps/catalog-api/src/books/books.controller.ts`, and the mux in `go-services/cmd/payments-api/main.go`.
- **A part of a feature, as a step:** `step('reserve the stock', …)` in `backend/apps/orders-api/src/orders/orders.service.ts`, and `shopkit.As` in payments-api.
- **A metric:** at the top of the same files. It is counted inside the request, which is how it gets its feature and an example trace.
- **A trace through a queue:** `announce` in `orders.service.ts` puts the `traceparent` on the message, and `fulfil` in `python-services/fulfilment.py` picks it up.
- **What to keep:** `feature-trace/featuretrace-agent.yaml`. A policy made on the dashboard under *Cut noise* replaces those rules within 30 seconds.

A label of a metric takes a handful of values. A book or an order id belongs in logs and traces: as a label it would make a series of each.

### In the shop

Anybody at `northline.example` can sign in with the password `northline`; `ada`, `grace` and `katherine` are gold. Promo codes: `WELCOME10`, `GOLD20` for gold readers, and `SUMMER25`, which has ended. The cards on the checkout page say how each one ends. *Northline Letterpress: Six Stories* has a print run of six and sells out until the shelves are refilled.

An incident is in the service itself, so the page, the shoppers and your own `curl` all meet it:

```bash
curl -X POST localhost:8080/api/chaos/payments -H 'content-type: application/json' \
  -d '{"mode":"outage","share":0.3,"only":"amex"}'
```

`share` is the share of requests it hits. `{"mode":"off"}` repairs it, and `./demo incident clear` repairs everything.

## Settings

`.env` is git-ignored, and both Compose and `k8s/up.sh` read it. `.env.example` has every setting.

| Setting | |
| --- | --- |
| `FEATURETRACE_TENANT` | Your workspace: the first label of `<workspace>.ingest.featuretrace.io` |
| `FEATURETRACE_API_KEY` | An ingest key of that workspace (`ftk_…`), shown once when it is made |
| `FEATURETRACE_READ_KEY` | Optional. A read key (`ftr_…`), for `./demo verify` and `./demo dashboards` |
| `DEMO_SHOP_PORT` | Optional. The shop's port, 8080 if not set |

**A local FeatureTrace.** In `../featuretrace.io`, run `make dev` and `make seed`. Then `scripts/local-env.sh` here writes `.env` for its workspace `northline`. When FeatureTrace itself is on port 8080, the shop moves to 8081.

## On Kubernetes

The same images and the same rules. The agent is a DaemonSet that tails the pods annotated `featuretrace.io/enabled=true`. It judges a trace from what its own node saw, so use a cluster of one node (kind, k3d, minikube).

```bash
./k8s/up.sh                       # builds the images, loads them into kind, applies k8s/
LOAD_IMAGES=minikube ./k8s/up.sh
./k8s/port-forward.sh             # the shop on localhost:8080, the agent's stats on :4318
kubectl -n featuretrace-demo scale deploy/shoppers --replicas=1
kubectl -n featuretrace-demo set env deploy/payments-api SERVICE_VERSION=2.5.0    # a deploy
```

The key goes into the Secret `featuretrace-agent`; run `up.sh` again after changing `.env`. A variable set on the command line wins over `.env`. The stores keep nothing when their pod is deleted.

## When something is off

- **`set FEATURETRACE_TENANT in .env`.** There is no `.env`, or the workspace or the key is missing from it.
- **Nothing arrives.** `docker compose logs featuretrace-agent` should say `tailing …` and `sent batch …`. `Unauthenticated` is a wrong or revoked key. `PermissionDenied` is the key of another workspace.
- **Spans and metrics arrive, and no log lines of the Node and Go services.** The agent reads Docker's log files in `/var/lib/docker/containers`. That is where Docker Engine on Linux has them; Docker Desktop keeps them inside its VM.
- **A local FeatureTrace is out of reach.** `FEATURETRACE_ENDPOINT` needs its port, and `make dev` has to be running.
- **A trace you made is not there.** Of ordinary browsing, one trace in twenty is kept. Sign in as `ada`: gold readers are always kept.
- **`./demo verify` says something is missing.** It waits up to 75 seconds for each answer, so a ✗ is worth a look. The line under it says what came back instead.

Stop with `docker compose down`, and with `-v` to forget the orders too.

## Work on the SDKs or the agent

With their repositories checked out next to this one:

- **Agent.** `docker build -t featuretrace-agent:dev ../ft-agent`, then `FEATURETRACE_AGENT_IMAGE=featuretrace-agent:dev` in `.env`.
- **Go SDK.** `go work init ./go-services ../sdk-go` (`go.work` is git-ignored).
- **Node SDK.** `npm run build && npm pack` in `../sdk-nodejs`, then `npm install` the archive in `backend/`. Do not commit that.

The Docker images always build with the published versions.
