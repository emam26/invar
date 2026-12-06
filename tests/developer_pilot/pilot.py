"""Stage inputs and verify timed inventory test workflows on loopback."""

import argparse
import json
import os
from pathlib import Path
import subprocess
from threading import Thread
import time

from inventory import inventory_server


BASE = ("receive_12", "safety_4", "safety_9")
EXTENDED = (*BASE, "safety_7")
PAYLOADS = {
    "receive_12": {"id": "receive_12", "kind": "receipt", "units": 12},
    "safety_4": {"id": "safety_4", "kind": "policy", "version": 1, "safety_stock": 4},
    "safety_9": {"id": "safety_9", "kind": "policy", "version": 2, "safety_stock": 9},
    "safety_7": {"id": "safety_7", "kind": "policy", "version": 3, "safety_stock": 7},
}
PHASES = ("setup", "extend", "replay")
LEDGER = Path(".pilot/timing.json")


def payload_bytes(event):
    return (json.dumps(PAYLOADS[event], separators=(",", ":")) + "\n").encode()


def load_ledger():
    if LEDGER.exists():
        return json.loads(LEDGER.read_text(encoding="utf-8"))
    return {}


def save_ledger(ledger):
    LEDGER.parent.mkdir(exist_ok=True)
    staged = LEDGER.with_suffix(".tmp")
    staged.write_text(json.dumps(ledger, indent=2) + "\n", encoding="utf-8")
    staged.replace(LEDGER)


def start(phase, port):
    ledger = load_ledger()
    if phase in ledger:
        raise ValueError(f"{phase} has already started")
    previous = PHASES[:PHASES.index(phase)]
    if any(ledger.get(p, {}).get("elapsed_seconds") is None for p in previous):
        raise ValueError("complete the preceding phase first")
    if previous and ledger["setup"]["port"] != port:
        raise ValueError("use the same port throughout the trial")
    if phase != "replay":
        fixtures = Path("fixtures")
        fixtures.mkdir(exist_ok=True)
        for event in BASE if phase == "setup" else EXTENDED[-1:]:
            (fixtures / (event + ".json")).write_bytes(payload_bytes(event))
    ledger[phase] = {"port": port, "started_ns": time.perf_counter_ns(), "attempts": []}
    save_ledger(ledger)
    print(f"{phase} timer started for http://127.0.0.1:{port}", flush=True)
    if phase == "extend":
        print("Append fixtures/safety_7.json. The new expected safety_stock is 7. on_hand stays 12.")


def expected_cases(history):
    return {
        history,
        tuple(reversed(history)),
        *(history[:i] + (event,) + history[i:] for i, event in enumerate(history)),
    }


def check_trace(trace, history, mode, phase):
    expected = {tuple(reversed(history))} if phase == "replay" else expected_cases(history)
    seen = set()
    events = None
    for kind, status, *args in trace:
        if kind == "reset" and status == 204 and events is None:
            events = []
        elif kind == "webhook" and status == 200 and events is not None:
            event, body = args
            if event not in PAYLOADS or json.loads(body) != PAYLOADS[event]:
                raise ValueError(f"{mode} received an unexpected fixture for {event}")
            events.append(event)
        elif kind == "state" and status == 200 and events is not None:
            case = tuple(events)
            if case not in expected or case in seen:
                raise ValueError(f"{mode} received an extra or repeated schedule {case}")
            stock = 24 if mode == "duplicate" and case.count("receive_12") == 2 else 12
            final_policy = 9 if history == BASE else 7
            if mode == "stale" and case == tuple(reversed(history)):
                final_policy = 4
            if args != [{"inventory": {"on_hand": stock, "safety_stock": final_policy}}]:
                raise ValueError(f"{mode} produced unexpected state for {case}: {args}")
            seen.add(case)
            events = None
        else:
            raise ValueError(f"{mode} received an unexpected request order: {kind}")
    if events is not None or seen != expected:
        raise ValueError(f"{mode} missed schedules: {sorted(expected - seen)}")
    return len(seen)


def exercise(command, port, mode, history, phase):
    with inventory_server(port, mode) as server:
        thread = Thread(target=server.serve_forever, kwargs={"poll_interval": 0.01})
        thread.start()
        try:
            result = subprocess.run(
                command, capture_output=True, text=True, encoding="utf-8",
                errors="replace", timeout=45, env=os.environ.copy(),
            )
        finally:
            server.shutdown()
            thread.join()
        output = result.stdout + result.stderr
        log = Path(".pilot") / f"{phase}-{mode}.txt"
        log.write_text(output, encoding="utf-8")
        print(f"{mode} exited {result.returncode}; report: {log}", flush=True)
        cases = check_trace(server.inventory.trace, history, mode, phase)
        if mode == "corrected":
            if result.returncode != 0:
                raise ValueError(f"corrected app requires exit 0; see {log}")
        else:
            field = "safety_stock" if mode == "stale" else "on_hand"
            if result.returncode <= 0 or field not in output:
                raise ValueError(f"{mode} must report a {field} assertion failure; see {log}")
        return {"mode": mode, "exit": result.returncode, "cases": cases}


def check(phase, command):
    ledger = load_ledger()
    entry = ledger.get(phase)
    if entry is None:
        raise ValueError(f"start {phase} before checking it")
    if entry.get("elapsed_seconds") is not None:
        raise ValueError(f"{phase} is already complete")
    if not command:
        raise ValueError("supply the authored test command after --")
    attempt = {"command": command, "checks": []}
    entry["attempts"].append(attempt)
    save_ledger(ledger)
    try:
        modes = ("corrected", "stale") if phase == "replay" else ("corrected", "duplicate", "stale")
        for mode in modes:
            attempt["checks"].append(
                exercise(command, entry["port"], mode, BASE if phase == "setup" else EXTENDED, phase)
            )
    except (OSError, ValueError, subprocess.TimeoutExpired) as error:
        attempt["error"] = str(error)
        save_ledger(ledger)
        raise
    entry["elapsed_seconds"] = (time.perf_counter_ns() - entry["started_ns"]) / 1e9
    save_ledger(ledger)
    print(f"{phase} accepted in {entry['elapsed_seconds']:.2f} seconds", flush=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["start", "check"])
    parser.add_argument("phase", choices=PHASES)
    parser.add_argument("input", nargs=argparse.REMAINDER)
    args = parser.parse_args()
    try:
        if args.action == "start":
            if len(args.input) != 1 or not 1 <= int(args.input[0]) <= 65535:
                raise ValueError("supply a single loopback port from 1 to 65535")
            start(args.phase, int(args.input[0]))
        else:
            check(args.phase, args.input)
    except (OSError, ValueError, subprocess.TimeoutExpired) as error:
        print(f"Pilot check: {error}", flush=True)
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
