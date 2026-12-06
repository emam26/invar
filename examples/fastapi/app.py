from threading import Lock

from fastapi import FastAPI, Response
from pydantic import BaseModel, Field


class Event(BaseModel):
    id: str = Field(min_length=1)
    revision: int = Field(ge=1, strict=True)
    fulfill: bool


app = FastAPI()
lock = Lock()
seen: set[str] = set()
state = {"fulfillment_count": 0, "revision": 0}


@app.post("/webhook")
def deliver(event: Event) -> Response:
    with lock:
        if event.id not in seen:
            seen.add(event.id)
            state["fulfillment_count"] += int(event.fulfill)
            state["revision"] = max(state["revision"], event.revision)
    return Response(status_code=200)


@app.post("/test/reset")
def reset() -> Response:
    with lock:
        seen.clear()
        state.update(fulfillment_count=0, revision=0)
    return Response(status_code=204)


@app.get("/test/state")
def observe() -> dict[str, int]:
    with lock:
        return state.copy()
