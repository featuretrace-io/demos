# Demo

Northline Books is a small online shop with FeatureTrace Agent running beside it. It is a playground: point the agent at your FeatureTrace tenant and watch what it keeps. It is the traffic shape an observability tool has to survive: a lot of cheap browsing, a few checkouts that must not be lost, and incidents that show up as errors or slowness rather than as a checkbox on one request.

```
browser ─▶ storefront (nginx) ─▶ orders-api ─▶ catalog-api ─▶ postgres
                                      │              (price)
                                      ├─▶ inventory-api   (reserve, in memory)
                                      └─▶ payments-api    (charge, in memory)

container or pod logs ─┐
OTLP spans, metrics ───┴▶ featuretrace-agent ─gRPC + API key─▶ <tenant>.ingest.featuretrace.io ─▶ FeatureTrace
```

Every service writes its logs to stdout and sends its spans to the agent over OTLP/HTTP (`OTEL_EXPORTER_OTLP_ENDPOINT`): one server span per request, and a client span per call it makes, with the W3C `traceparent` header between services. They send their metrics the same way, and those are never sampled. The agent judges a trace's spans and logs together, so a kept checkout arrives as one span tree, orders-api down to payments-api, with every service's log lines in place (the storefront, nginx, sends log lines only).

This repository holds only what is observed (the shop and its Postgres) and the agent next to it. FeatureTrace itself runs elsewhere: the hosted service, or a local copy from the `featuretrace.io` repository.

Cloning this repository is enough. Everything else comes from public registries:

| What | From |
| --- | --- |
| FeatureTrace Agent | `ghcr.io/featuretrace-io/ft-agent` (Docker image) |
| Nest SDK | `@featuretrace/sdk` on npm |
| Go SDK | `featuretrace.io/sdk` (Go module) |

```bash
git clone https://github.com/featuretrace-io/demos.git
cd demos
cp .env.example .env    # your tenant and API key
docker compose up --build -d
```

## Your tenant and key

The agent sends to your tenant's ingest address and proves who it is with the tenant's ingest API key:

| Setting | What it is |
| --- | --- |
| `FEATURETRACE_TENANT` | Your tenant's slug, the first label of `<tenant>.ingest.featuretrace.io` |
| `FEATURETRACE_API_KEY` | An ingest API key of that tenant (`ftk_…`), shown once when it is created |
| `FEATURETRACE_ENDPOINT` | Optional. Defaults to `<tenant>.ingest.featuretrace.io:443` (TLS) |

```bash
cp .env.example .env    # then fill in FEATURETRACE_TENANT and FEATURETRACE_API_KEY
```

`.env` is git-ignored. Both Docker Compose and `k8s/up.sh` read it. A key only works at its own tenant's address: sent to another tenant's host it is refused.

**A local FeatureTrace.** In `../featuretrace.io`, run `make secrets` once, then `make dev` and `make seed`. That makes tenant `northline` with a demo key. Then, here, `scripts/local-env.sh` writes `.env` for it: tenant `northline`, the demo key, and endpoint `northline.ingest.localhost:<FT_HTTP_PORT>`. The agent reaches it through Traefik on this machine. The dashboard is http://dashboard.localhost/northline/ (add `:8080` under rootless podman): invite yourself from the tenant's Members tab in the super admin, accept the mail in Mailpit (http://mail.localhost), and sign in. When FeatureTrace runs on port 8080 (rootless podman), the script moves the shop to 8081 (`DEMO_SHOP_PORT`); point the load scripts at it with `BASE=http://localhost:8081`.

What the policy keeps (`feature-trace/featuretrace-agent.yaml`, and the same rules in `k8s/featuretrace-agent.yaml`):

| Rule | Keeps |
| --- | --- |
| errors | a 5xx, an error log, or a failure mark (a declined card is a 402, and the SDK marks that trace failed) |
| slow | a trace that lasts at least a second |
| checkout | every `checkout` request, including the ones that succeeded quickly |
| rest | 5% of browsing, search, listing orders, and PostgreSQL chatter |

A kept trace is kept whole, so one checkout shows the storefront, orders, catalog, inventory, and payments lines together.

These rules are the starting point. Once the workspace has a policy of its own, set under *Cut noise* on the dashboard, the agent runs that one instead, within 30 seconds and without a restart.

## Metrics

What the shop counts itself, whatever the policy keeps of its traces:

| Metric | Labels | From |
| --- | --- | --- |
| `orders.placed`, `orders.revenue` (USD), `orders.value` (USD, how orders spread) | | orders-api |
| `checkout.failures` | `step`: `price`, `stock`, `payment`, `order` | orders-api |
| `payments.charges` | `outcome`: `authorized`, `declined`, `failed` | payments-api |
| `inventory.reservations` | `outcome`: `reserved`, `short`, `locked`, `failed` | inventory-api |
| `inventory.stock` | | inventory-api |
| `catalog.searches` | `result`: `found`, `empty` | catalog-api |

The SDKs add the feature of the request, so `orders.placed` can be read for `checkout` alone, and an example trace to open from the chart. They also measure requests, calls between services and the runtime (`http.server.request.duration`, `go.memory.used`, `nodejs.eventloop.utilization`, and so on) without any code.

A label is a short list of values. A sku or an order id would make a series of each, which is what logs and traces are for.

## Run it with Docker Compose

Needs Docker with Compose v2, and `.env` (above). Compose pulls FeatureTrace Agent and builds the shop images; the builds install the SDKs from npm and the Go module proxy.

If this directory was used for the previous demo, wipe the old Postgres volume and the old containers first so the `catalog` and `orders` databases are created: `docker compose down -v --remove-orphans`. `--remove-orphans` also removes the FeatureTrace containers that this file used to start.

```bash
docker compose up --build -d
```

| URL | |
| --- | --- |
| http://localhost:8080 | The shop |
| http://localhost:4318/stats | FeatureTrace Agent counters (`/metrics` for Prometheus) |

Logs show up in FeatureTrace a few seconds after they are written: FeatureTrace Agent decides a request about a second after it finishes, and FeatureTrace stores in batches every 5 seconds.

Stop with `docker compose down`. Add `-v` to also wipe orders.

## Run it on Kubernetes

Same images, same policy. FeatureTrace Agent is a DaemonSet: it tails `/var/log/pods` on the node and lists pods so it can read the `featuretrace.io/enabled=true` annotation. Shop pods carry that annotation.

A trace is judged by the FeatureTrace Agent that saw it. On one node that is the whole shop. That is the setup this demo is for (kind, k3d, minikube).

```bash
./k8s/up.sh                  # builds the images, loads them into kind, stores .env in a Secret, applies k8s/
LOAD_IMAGES=minikube ./k8s/up.sh
./k8s/port-forward.sh        # localhost:8080 (shop), :4318 (agent stats)
```

The nodes pull FeatureTrace Agent from ghcr.io; `k8s/up.sh` builds and loads only the shop images. It stores the endpoint and the key in the Secret `featuretrace-agent` (namespace `featuretrace-demo`), which the DaemonSet reads. Run it again after changing `.env`. A variable set on the command line wins over `.env`. To send to FeatureTrace's own data plane in the same cluster (`make k8s` in `../featuretrace.io`, no API keys there yet):

```bash
FEATURETRACE_ENDPOINT=ingest-api.featuretrace.svc.cluster.local:50051 ./k8s/up.sh
```

`kubectl apply -k k8s` applies the manifests once the images are on the nodes and the Secret exists. Data volumes are emptyDirs: a deleted pod starts empty.

## Walk through it

Keep the shop (http://localhost:8080) and your FeatureTrace dashboard (`https://dashboard.featuretrace.io/<tenant>/`, or http://dashboard.localhost/northline/ for a local FeatureTrace) side by side. *Live* is on by default.

1. **Place an order.** Pick a book and check out. The dashboard shows that one request across storefront, orders-api, catalog-api, inventory-api, and payments-api: a waterfall of real spans (orders-api's request, its calls to catalog, inventory and payments, and each service's own span under its call), with the log lines of each. Click *View trace* in the shop, or open `?trace_id=…`.
2. **The feature.** Filter on `checkout`. Successful checkouts are kept because of the feature, not because they failed.
3. **Break the acquirer.** Choose *Payment processor down* and place another order. The shop returns 500. Filter the dashboard on the error level: payments-api logs the outage, orders-api logs the failed charge, and the trace stops after the release of the reserved stock.
4. **A failure that is not a 500.** *Cards declining* returns 402. The trace is still kept, because the SDK marks it failed.
5. **Slowness on a feature you do not keep.** *Search takes 1.2s*, then search for "le guin". `search-books` is sampled, so a fast search usually never arrives. The slow one does, under the slow rule. The waterfall is a single service with a one-second gap in its logs.
6. **Where the time went.** *Acquirer takes 1.5s* and place an order. The trace is a checkout, and the payments line sits 1.5s after orders-api started it.

7. **Count what it cost.** Open *Metrics* and pick `checkout.failures`, one line per `step`. The incidents above are all there, in full, next to `orders.revenue`. *Add to a dashboard* keeps the chart; a dashboard also takes the most frequent errors, the slowest traces and each feature against its targets.
8. **Ship a version.** Each service reports its version (`OTEL_RESOURCE_ATTRIBUTES` in `docker-compose.yaml`; payments-api is 2.4.0). Run `PAYMENTS_API_VERSION=2.4.1 docker compose up -d payments-api`, then choose *Payment processor down* and place a few orders. *Services* shows 2.4.1 as a deploy, a dashed line on payments-api's charts and on checkout's. The deploy's page compares each feature before and after it, and lists the errors that appeared or grew.
9. **Every failure, counted.** *Errors* groups failures by what went wrong (exception type, message, the line of code), counted by the agent before sampling, so the counts include the checkouts the policy dropped. A signature first counted in the last day is *new*; one back in a version after a version without it is *regressed*. An editor can ignore one.

Every dashboard view is a URL (`?feature=checkout&level=error`, `?trace_id=…`).

The same incidents are shop-wide. The buttons and the script below write the same chaos mode, so a load test and a person at the counter hit one outage.

## Load and incidents

The load tool is a Go program in `scripts/`, with no dependencies beyond the standard library. Point `BASE` at the shop if it is not on `http://localhost:8080`.

```bash
# Quiet hour: mostly browsing, a checkout a second. Leave it running and watch
# http://localhost:4318/stats — bytes_saved_ratio is the volume you did not pay to store.
go run ./scripts traffic

# Heavier mix, one minute.
go run ./scripts traffic -profile stress

# What FeatureTrace Agent decided, printed when the numbers change.
go run ./scripts stats

# An incident under load. The fault is cleared when the command exits.
go run ./scripts incident payment-outage
go run ./scripts incident slow-search -seconds 30
go run ./scripts incident card-declines
go run ./scripts incident stock-contention
go run ./scripts incident warehouse-down
go run ./scripts incident slow-acquirer
go run ./scripts incident clear
```

`traffic` prints a status mix every five seconds (`2xx`, `4xx`, `5xx`). During `payment-outage`, checkouts leave the 2xx bucket and the error rule is what keeps them. During `slow-search`, browsing stays fast and sampled; the slow searches are the ones that arrive.

Rates are `-browse`, `-search`, and `-checkout`, in requests per second. In-flight calls are capped, so a slow acquirer lowers the achieved checkout rate: each client waits, which is the interesting part of that incident.

## How the shop is wired

- **Opt-in.** Compose labels traced services `featuretrace.io/enabled=true` (`x-traced` in `docker-compose.yaml`) and gives them the `json-file` log driver. Kubernetes sets the same opt-in as a pod annotation. FeatureTrace Agent is not opted in.
- **JSON logs.** The Nest services (`backend/`) use `@featuretrace/sdk`. The Go services use `featuretrace.io/sdk`. nginx logs API calls the same way (`frontend/nginx.conf.template`). PostgreSQL stays plain text; FeatureTrace Agent still collects it and samples it with everything else.
- **One trace per request.** The browser and the load script send `x-trace-id` and `x-feature`. Each service joins that trace and forwards both headers. A feature named by the caller wins, so a checkout stays `checkout` on catalog, inventory, and payments instead of being renamed to the route's own feature.
- **Metrics are made once, at the top of a file** (`createCounter` in `orders.service.ts`, `sdk.NewCounter` in `payments-api/main.go`) and counted inside the request, which is how they get its feature.
- **Chaos is process-wide.** `POST /api/chaos/payments`, `/api/chaos/inventory`, and `/api/chaos/catalog` with `{"mode":"off"}` or a fault mode (`outage`, `decline`, `slow`, `contention`). A slow fault logs a line, waits, then finishes, so the trace has a start and an end more than a second apart. The latency rule reads that span of time.

## Troubleshooting

- **`required variable FEATURETRACE_TENANT is missing a value`.** There is no `.env`, or it is missing the tenant or the key. See *Your tenant and key*.
- **Nothing in FeatureTrace.** Compose: `docker compose logs featuretrace-agent` should print `tailing …` and `sent batch of N records`. Kubernetes: `kubectl -n featuretrace-demo logs daemonset/featuretrace-agent`. The shop pods need the annotation, and the DaemonSet needs `/var/log/pods` on the node (kind and k3d have it).
- **`Unauthenticated` or `PermissionDenied` in the agent's log.** `Unauthenticated`: the key is wrong or was revoked. `PermissionDenied`: the key belongs to another tenant than `FEATURETRACE_TENANT`, or the tenant is suspended.
- **A local FeatureTrace is not reachable.** The agent resolves `<tenant>.ingest.localhost` to this machine (`host-gateway`) and sends to Traefik's published port. Check that `make dev` is running in `../featuretrace.io`, and that `FEATURETRACE_ENDPOINT` carries its `FT_HTTP_PORT` (8080 under rootless podman).
- **No versions, deploys or *Errors*.** They need agent 0.3 or later, and SDKs 0.4 or later for the versions: `docker compose pull featuretrace-agent` and `docker compose build`.
- **Traces arrive, but no metrics.** The agent needs version 0.2 or later: `docker compose pull featuretrace-agent`, and check `FEATURETRACE_AGENT_IMAGE` in `.env`. `metric_points_received` on http://localhost:4318/stats counts what the shop sends, every 15 seconds.
- **FeatureTrace Agent cannot read Docker's log files.** Compose mounts `/var/lib/docker/containers` from the host. That path is the Linux Docker Engine layout. On Docker Desktop the files live inside the VM.
- **Empty catalog or orders-api restarting.** Postgres init scripts run only on a new volume. `docker compose down -v` and start again.
- **Kubernetes images not pulling.** The shop manifests use `imagePullPolicy: IfNotPresent` and local tags. `./k8s/up.sh` loads them into kind. A cluster that pulls from a registry needs those tags pushed and the pull policy changed. The agent image is public on ghcr.io.

## Changing an SDK or the agent

For work on the SDKs or the agent themselves, with their repositories checked out next to this one:

- **Agent.** `docker build -t featuretrace-agent:dev ../ft-agent`, then `FEATURETRACE_AGENT_IMAGE=featuretrace-agent:dev` in `.env`.
- **Go SDK.** `go work init ./inventory-api ./payments-api ../sdk-go` for local runs (`go.work` is git-ignored).
- **Nest SDK.** In `../sdk-nodejs`, `npm run build && npm pack`, then in `backend/`, `npm install ../../sdk-nodejs/featuretrace-sdk-<version>.tgz`. Do not commit that change to `package.json`.

The Docker images always build against the published versions.
