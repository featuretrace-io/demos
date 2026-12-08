# Demo

Northline Books is a small online shop that runs beside FeatureTrace Agent and FeatureTrace. It is the traffic shape an observability tool has to survive: a lot of cheap browsing, a few checkouts that must not be lost, and incidents that show up as errors or slowness rather than as a checkbox on one request.

```
browser ─▶ storefront (nginx) ─▶ orders-api ─▶ catalog-api ─▶ postgres
                                      │              (price)
                                      ├─▶ inventory-api   (reserve, in memory)
                                      └─▶ payments-api    (charge, in memory)

container or pod logs ─▶ featuretrace-agent ─gRPC─▶ ingest-api ─▶ NATS ─▶ processor ─▶ ClickHouse
                                                                                        ▲
                                                              dashboard ─▶ query-api ───┘
```

What the policy keeps (`feature-trace/featuretrace-agent.yaml`, and the same rules in `k8s/featuretrace-agent.yaml`):

| Rule | Keeps |
| --- | --- |
| errors | a 5xx, an error log, or a failure mark (a declined card is a 402, and the SDK marks that trace failed) |
| slow | a trace that lasts at least a second |
| checkout | every `checkout` request, including the ones that succeeded quickly |
| rest | 5% of browsing, search, listing orders, and PostgreSQL chatter |

A kept trace is kept whole, so one checkout shows the storefront, orders, catalog, inventory, and payments lines together.

## Run it with Docker Compose

Needs Docker with Compose v2. FeatureTrace Agent is built from `../feature-trace-agent` and FeatureTrace from `../featuretrace.io`. The shop images compile against `../sdk-go` and `../sdk-nodejs`.

If this directory was used for the previous demo, wipe the old Postgres volume and the old containers first so the `catalog` and `orders` databases are created: `docker compose down -v --remove-orphans`.

```bash
cd feature-trace-demo
docker compose up --build -d
```

| URL | |
| --- | --- |
| http://localhost:8080 | The shop |
| http://localhost:3009 | FeatureTrace dashboard |
| http://localhost:4318/stats | FeatureTrace Agent counters (`/metrics` for Prometheus) |
| http://localhost:3008/v1/logs | Query API |
| http://localhost:8123/play | ClickHouse SQL playground (database `featuretrace`, table `logs`) |

Logs show up a few seconds after they are written: FeatureTrace Agent decides a request about a second after it finishes, and the processor flushes every 5 seconds.

Stop with `docker compose down`. Add `-v` to also wipe orders and collected logs.

## Run it on Kubernetes

Same images, same policy. FeatureTrace Agent is a DaemonSet: it tails `/var/log/pods` on the node and lists pods so it can read the `featuretrace.io/enabled=true` annotation. Shop pods carry that annotation. FeatureTrace's own pods do not, so the tool does not observe itself.

A trace is judged by the FeatureTrace Agent that saw it. On one node that is the whole shop. That is the setup this demo is for (kind, k3d, minikube).

```bash
cd feature-trace-demo
./k8s/up.sh                  # builds the images, loads them into kind, applies k8s/
LOAD_IMAGES=minikube ./k8s/up.sh
./k8s/port-forward.sh        # localhost:8080, :3009, :4318, :3008, :8123
```

`kubectl apply -k feature-trace-demo/k8s` applies the manifests once the images are on the nodes. Data volumes are emptyDirs: a deleted pod starts empty.

## Walk through it

Keep the shop (http://localhost:8080) and the dashboard (http://localhost:3009) side by side. *Live* is on by default.

1. **Place an order.** Pick a book and check out. The dashboard shows that one request across storefront, orders-api, catalog-api, inventory-api, and payments-api. Click *View trace* in the shop, or open `?trace_id=…`.
2. **The feature.** Filter on `checkout`. Successful checkouts are kept because of the feature, not because they failed.
3. **Break the acquirer.** Choose *Payment processor down* and place another order. The shop returns 500. Filter the dashboard on the error level: payments-api logs the outage, orders-api logs the failed charge, and the trace stops after the release of the reserved stock.
4. **A failure that is not a 500.** *Cards declining* returns 402. The trace is still kept, because the SDK marks it failed.
5. **Slowness on a feature you do not keep.** *Search takes 1.2s*, then search for "le guin". `search-books` is sampled, so a fast search usually never arrives. The slow one does, under the slow rule. The waterfall is a single service with a one-second gap in its logs.
6. **Where the time went.** *Acquirer takes 1.5s* and place an order. The trace is a checkout, and the payments line sits 1.5s after orders-api started it.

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

- **Opt-in.** Compose labels traced services `featuretrace.io/enabled=true` (`x-traced` in `docker-compose.yaml`) and gives them the `json-file` log driver. Kubernetes sets the same opt-in as a pod annotation. FeatureTrace Agent and FeatureTrace are not opted in.
- **JSON logs.** The Nest services use `@featuretrace.io/sdk`. The Go services use `sdk-go`. nginx logs API calls the same way (`frontend/nginx.conf.template`). PostgreSQL stays plain text; FeatureTrace Agent still collects it and samples it with everything else.
- **One trace per request.** The browser and the load script send `x-trace-id` and `x-feature`. Each service joins that trace and forwards both headers. A feature named by the caller wins, so a checkout stays `checkout` on catalog, inventory, and payments instead of being renamed to the route's own feature.
- **Chaos is process-wide.** `POST /api/chaos/payments`, `/api/chaos/inventory`, and `/api/chaos/catalog` with `{"mode":"off"}` or a fault mode (`outage`, `decline`, `slow`, `contention`). A slow fault logs a line, waits, then finishes, so the trace has a start and an end more than a second apart. The latency rule reads that span of time.

## Troubleshooting

- **Nothing in FeatureTrace.** Compose: `docker compose logs featuretrace-agent` should print `tailing …` and `sent batch of N records`. Kubernetes: `kubectl -n featuretrace-demo logs daemonset/featuretrace-agent`. The shop pods need the annotation, and the DaemonSet needs `/var/log/pods` on the node (kind and k3d have it).
- **FeatureTrace Agent cannot read Docker's log files.** Compose mounts `/var/lib/docker/containers` from the host. That path is the Linux Docker Engine layout. On Docker Desktop the files live inside the VM.
- **Empty catalog or orders-api restarting.** Postgres init scripts run only on a new volume. `docker compose down -v` and start again.
- **Kubernetes images not pulling.** The manifests use `imagePullPolicy: IfNotPresent` and local tags. `./k8s/up.sh` loads them into kind. A cluster that pulls from a registry needs those tags pushed and the pull policy changed.
