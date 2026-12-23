"""fulfilment-worker: picks, packs and ships paid orders, seconds after the
checkout answered.

It reads the queue orders-api writes. Each message carries the traceparent of
its checkout, so the consumer span joins that trace: one waterfall from the
click to the parcel. Plain OpenTelemetry, as in recommendations.py.
"""

import json
import logging
import os
import random
import threading
import time
from contextlib import asynccontextmanager
from datetime import datetime, timezone
from itertools import permutations

import httpx
import redis
from fastapi import FastAPI
from opentelemetry import baggage, context, metrics, trace
from opentelemetry.instrumentation.utils import suppress_instrumentation
from opentelemetry.processor.baggage import ALLOW_ALL_BAGGAGE_KEYS, BaggageSpanProcessor
from opentelemetry.trace import SpanKind, Status, StatusCode
from opentelemetry.trace.propagation.tracecontext import TraceContextTextMapPropagator

from faults import Faults

log = logging.getLogger("fulfilment")
log.setLevel(logging.INFO)

QUEUE = "orders.paid"
GROUP = "fulfilment"
WORKERS = 4
WAVE_S = 3.0  # an order waits this long for its picking wave
RESTOCK_EVERY_S = 45
RETRY_AFTER_S = (0.3, 0.8)
CARRIERS = ("northpost", "swiftbox", "canalboat")
FEATURE = "featuretrace.feature"

ORDERS = os.environ.get("ORDERS_API_URL", "http://localhost:3003")
INVENTORY = os.environ.get("INVENTORY_API_URL", "http://localhost:3002")

host, _, port = os.environ.get("CACHE_ADDR", "localhost:6379").partition(":")
cache = redis.Redis(host=host, port=int(port or 6379), decode_responses=True, socket_timeout=5)
http = httpx.Client(timeout=5)
faults = Faults("carrier-down", "stuck")

# What is put in OpenTelemetry's baggage becomes an attribute of every span
# started under it: that is how the worker names its feature once.
trace.get_tracer_provider().add_span_processor(BaggageSpanProcessor(ALLOW_ALL_BAGGAGE_KEYS))
tracer = trace.get_tracer("northline.fulfilment")
traceparents = TraceContextTextMapPropagator()

meter = metrics.get_meter("northline.fulfilment")
shipments = meter.create_counter(
    "fulfilment.shipments",
    unit="{order}",
    description="Orders handled, by carrier and outcome: shipped, or delayed after every try failed.",
)
lead_time = meter.create_histogram(
    "fulfilment.lead_time",
    unit="s",
    description="From paid to handed to the carrier.",
    explicit_bucket_boundaries_advisory=[2, 3, 4, 5, 7, 10, 15, 30, 60, 120, 300],
)


def backlog(_options):
    try:
        with suppress_instrumentation():
            groups = cache.xinfo_groups(QUEUE)
    except redis.RedisError:
        return
    for group in groups:
        yield metrics.Observation((group.get("lag") or 0) + group.get("pending", 0))


meter.create_observable_gauge(
    "fulfilment.backlog",
    callbacks=[backlog],
    unit="{order}",
    description="Paid orders that have not left yet.",
)


class CarrierUnavailable(Exception):
    """The carrier's booking service did not answer."""


# ── One order ─────────────────────────────────────────────────────────


def fulfil(fields: dict[str, str]) -> None:
    order = json.loads(fields["message"])
    paid_at = datetime.fromisoformat(order["paid_at"])
    parent = traceparents.extract({"traceparent": fields.get("traceparent", "")})
    under = context.attach(baggage.set_baggage(FEATURE, "fulfilment", parent))
    try:
        with tracer.start_as_current_span(
            f"process {QUEUE}",
            kind=SpanKind.CONSUMER,
            attributes={
                "messaging.system": "valkey",
                "messaging.destination.name": QUEUE,
                "messaging.operation.type": "process",
                "order.id": order["order_id"],
                "customer.tier": order["tier"],
            },
        ) as span:
            carrier = random.choice(CARRIERS)
            with tracer.start_as_current_span("pick and pack", attributes={"order.books": order["books"]}):
                time.sleep(random.uniform(0.02, 0.05) * order["books"])
                remember(order["skus"])
            tell(order, "picked")

            tracking = book(carrier)
            if tracking is None:
                span.set_status(Status(StatusCode.ERROR, f"no answer from {carrier}"))
                shipments.add(1, {"carrier": carrier, "outcome": "delayed", FEATURE: "fulfilment"})
                log.error("order is delayed: no carrier", extra={"order_id": order["order_id"], "carrier": carrier})
                tell(order, "delayed", carrier=carrier)
                return
            tell(order, "shipped", carrier=carrier, tracking=tracking)
            waited = (datetime.now(timezone.utc) - paid_at).total_seconds()
            shipments.add(1, {"carrier": carrier, "outcome": "shipped", FEATURE: "fulfilment"})
            lead_time.record(waited, {FEATURE: "fulfilment"})
            log.info("order shipped", extra={"order_id": order["order_id"], "carrier": carrier, "waited_s": round(waited, 1)})
    finally:
        context.detach(under)


def book(carrier: str) -> str | None:
    """A tracking number, or None after every try failed."""
    for attempt, pause in enumerate((*RETRY_AFTER_S, 0), start=1):
        with tracer.start_as_current_span(
            f"book {carrier}",
            kind=SpanKind.CLIENT,
            attributes={"peer.service": carrier, "retry.attempt": attempt},
            record_exception=False,
            set_status_on_exception=False,
        ) as span:
            try:
                return ask(carrier)
            except CarrierUnavailable as err:
                # An exception event: FeatureTrace reads the type, the
                # message and the stack from it.
                span.record_exception(err)
                span.set_status(Status(StatusCode.ERROR, str(err)))
        time.sleep(pause)
    return None


def ask(carrier: str) -> str:
    time.sleep(random.uniform(0.05, 0.16))
    if faults.strikes(carrier) == "carrier-down" or random.random() < 0.01:
        raise CarrierUnavailable(f"{carrier} did not answer")
    return f"{carrier[:2].upper()}{random.randrange(10**9):09d}"


def tell(order: dict, status: str, **details: str) -> None:
    http.post(f"{ORDERS}/orders/{order['order_id']}/status", json={"status": status, **details})


def remember(skus: list[str]) -> None:
    """Books that leave in one parcel, for recommendations-api."""
    pairs = list(permutations(set(skus), 2))
    if not pairs:
        return
    with cache.pipeline() as pipe:
        for one, other in pairs:
            pipe.zincrby(f"together:{one}", 1, other)
        pipe.execute()


# ── The loops ─────────────────────────────────────────────────────────


def consume(name: str) -> None:
    while True:
        try:
            if faults.strikes() == "stuck":
                time.sleep(1)  # alive, healthy, and doing nothing
                continue
            # An empty poll is not a request: without this, each one would be
            # a trace of its own.
            with suppress_instrumentation():
                batch = cache.xreadgroup(GROUP, name, {QUEUE: ">"}, count=1, block=2000) or []
            for _, messages in batch:
                for message_id, fields in messages:
                    # The id starts with the time it was sent, in ms.
                    early = WAVE_S - (time.time() - int(message_id.split("-")[0]) / 1000)
                    if early > 0:
                        time.sleep(early)
                    try:
                        fulfil(fields)
                    except Exception:
                        log.exception("order could not be handled")
                    with suppress_instrumentation():
                        cache.xack(QUEUE, GROUP, message_id)
        except redis.RedisError as err:
            log.warning("the queue is unreachable: %s", type(err).__name__)
            time.sleep(2)


def restock() -> None:
    """A job on a clock. It names no feature, and neither does what it calls:
    the rule `restock-job` in the agent's configuration names its traces."""
    while True:
        time.sleep(RESTOCK_EVERY_S)
        with tracer.start_as_current_span("restock the shelves", attributes={"job.name": "restock"}) as span:
            try:
                books = http.post(f"{INVENTORY}/stock/restock").raise_for_status().json()["books"]
                span.set_attribute("restock.books", books)
                log.info("shelves refilled", extra={"books": books})
            except httpx.HTTPError as err:
                span.record_exception(err)
                span.set_status(Status(StatusCode.ERROR, "restock failed"))
                log.error("restock failed", extra={"reason": type(err).__name__})


def make_group() -> None:
    while True:
        try:
            cache.xgroup_create(QUEUE, GROUP, id="0", mkstream=True)
            return
        except redis.ResponseError:  # it exists
            return
        except redis.RedisError:
            time.sleep(1)


@asynccontextmanager
async def lifespan(_app: FastAPI):
    make_group()
    for n in range(WORKERS):
        threading.Thread(target=consume, args=(f"worker-{n}",), daemon=True).start()
    threading.Thread(target=restock, daemon=True).start()
    log.info("fulfilment is waiting for orders")
    yield


app = FastAPI(title="fulfilment-worker", lifespan=lifespan)
app.include_router(faults.routes)


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok"}
