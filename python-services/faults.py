"""What is wrong with a service right now, set at /chaos by the storefront's
buttons and the load script. The same contract as the Go and Nest services."""

import logging
import random

from fastapi import APIRouter, HTTPException
from pydantic import BaseModel, Field

log = logging.getLogger("faults")


class Fault(BaseModel):
    mode: str = "off"
    share: float = Field(default=1, gt=0, le=1)
    only: str | None = None


class Faults:
    def __init__(self, *modes: str) -> None:
        self.modes = modes
        self.current = Fault()
        self.routes = APIRouter()
        self.routes.get("/chaos")(self.read)
        self.routes.post("/chaos")(self.set)

    def strikes(self, kind: str | None = None) -> str:
        """The mode that hits this request, or "off"."""
        now = self.current
        if now.only and now.only != kind:
            return "off"
        return now.mode if random.random() < now.share else "off"

    def read(self) -> Fault:
        return self.current

    def set(self, fault: Fault) -> Fault:
        if fault.mode != "off" and fault.mode not in self.modes:
            raise HTTPException(400, f"mode is one of off, {', '.join(self.modes)}")
        self.current = fault
        log.info("fault set to %s", fault.mode, extra={"mode": fault.mode, "share": fault.share})
        return fault
