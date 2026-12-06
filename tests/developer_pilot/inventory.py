"""Disposable inventory webhook receiver used in the developer pilot."""

import argparse
import json
from http.server import BaseHTTPRequestHandler, HTTPServer


class Inventory:
    def __init__(self, mode):
        self.mode = mode
        self.trace = []
        self.reset()

    def reset(self):
        self.on_hand = 0
        self.safety_stock = 0
        self.policy_version = 0
        self.receipts = set()

    def accept(self, event):
        kind = event["kind"]
        if kind == "receipt":
            if self.mode == "duplicate" or event["id"] not in self.receipts:
                self.on_hand += event["units"]
            self.receipts.add(event["id"])
        elif kind == "policy":
            if self.mode == "stale" or event["version"] > self.policy_version:
                self.policy_version = event["version"]
                self.safety_stock = event["safety_stock"]
        else:
            raise ValueError("unknown event kind")

    def state(self):
        return {"inventory": {"on_hand": self.on_hand, "safety_stock": self.safety_stock}}


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_args):
        pass

    def reply(self, status, body=None):
        self.send_response(status)
        if body is not None:
            self.send_header("Content-Type", "application/json")
        self.end_headers()
        if body is not None:
            self.wfile.write(json.dumps(body).encode())

    def do_POST(self):
        app = self.server.inventory
        if self.path == "/testing/reset":
            app.reset()
            app.trace.append(("reset", 204))
            self.reply(204)
        elif self.path == "/inventory/webhook":
            try:
                length = int(self.headers.get("Content-Length", "0"))
                if self.headers.get_content_type() != "application/json" or not 0 < length <= 4096:
                    raise ValueError("invalid request")
                body = self.rfile.read(length)
                event = json.loads(body)
                app.accept(event)
            except (KeyError, ValueError, TypeError, UnicodeError):
                app.trace.append(("invalid", 400))
                self.reply(400)
                return
            app.trace.append(("webhook", 200, event["id"], body))
            self.reply(200)
        else:
            self.reply(404)

    def do_GET(self):
        if self.path != "/testing/state":
            self.reply(404)
            return
        app = self.server.inventory
        state = app.state()
        app.trace.append(("state", 200, state))
        self.reply(200, state)


def inventory_server(port, mode):
    server = HTTPServer(("127.0.0.1", port), Handler)
    server.inventory = Inventory(mode)
    return server


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--port", type=int, default=18130)
    parser.add_argument("--mode", choices=["corrected", "stale", "duplicate"], default="corrected")
    args = parser.parse_args()
    with inventory_server(args.port, args.mode) as app:
        print(f"Inventory test app at http://127.0.0.1:{app.server_port} ({args.mode})", flush=True)
        app.serve_forever()
