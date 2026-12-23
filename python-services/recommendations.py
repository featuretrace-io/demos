"""recommendations-api: what readers of a book bought next.

A service without a FeatureTrace SDK. OpenTelemetry's own Python agent sends
its traces, metrics and logs to the FeatureTrace Agent over OTLP/gRPC. Its
feature comes from one line of configuration:
OTEL_RESOURCE_ATTRIBUTES=featuretrace.feature=recommendations.
"""

import logging
import os
import random
import time

import redis
from fastapi import FastAPI, Request
from fastapi.responses import JSONResponse
from opentelemetry import metrics

from faults import Faults

log = logging.getLogger("recommendations")
log.setLevel(logging.INFO)

SHOWN = 3
SLOW_S = 0.9  # catalog-api waits 0.6 s

meter = metrics.get_meter("northline.recommendations")
strength = meter.create_histogram(
    "recommendations.strength",
    unit="{order}",
    description="How many orders stand behind the best suggestion of a page.",
)
served = meter.create_counter(
    "recommendations.served",
    unit="{page}",
    description="Pages answered, by whether anyone bought the book with another yet: known or cold.",
)

app = FastAPI(title="recommendations-api")
faults = Faults("broken", "slow")
app.include_router(faults.routes)

host, _, port = os.environ.get("CACHE_ADDR", "localhost:6379").partition(":")
cache = redis.Redis(host=host, port=int(port or 6379), decode_responses=True, socket_timeout=1)


@app.exception_handler(Exception)
def crashed(_: Request, __: Exception) -> JSONResponse:
    """uvicorn hangs up after a crash. Say so, or the caller's next request
    goes out on a connection that is about to close, and never arrives."""
    return JSONResponse({"message": "recommendations-api crashed"}, 500, {"Connection": "close"})


@app.get("/health")
def health() -> dict[str, str]:
    return {"status": "ok"}


@app.get("/recommendations/{sku}")
def recommendations(sku: str) -> dict[str, object]:
    fault = faults.strikes()
    if fault == "slow":
        log.warning("the model is loading", extra={"delay_ms": int(SLOW_S * 1000), "sku": sku})
        time.sleep(SLOW_S)

    # The fulfilment worker counts which books leave in the same parcel.
    together = cache.zrevrange(f"together:{sku}", 0, 20, withscores=True)
    if fault == "broken":
        together = [(other, None) for other, _ in together] or [(sku, None)]
    best = rank(together)

    strength.record(best[0][1] if best else 0)
    served.add(1, {"history": "known" if best else "cold"})
    log.info("ranked", extra={"sku": sku, "candidates": len(together)})
    return {"sku": sku, "skus": [other for other, _ in best]}


def rank(together: list[tuple[str, float]]) -> list[tuple[str, float]]:
    """The strongest first, with a little chance so that new pairs are seen."""
    scored = [(other, count * random.uniform(0.8, 1.2)) for other, count in together]
    return sorted(scored, key=lambda pair: pair[1], reverse=True)[:SHOWN]
