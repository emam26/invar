const express = require("express");

const app = express();
app.use(express.json({ limit: "256kb" }));
const seen = new Set();
const state = { fulfillment_count: 0, revision: 0 };

app.post("/webhook", (req, res) => {
  const { id, revision, fulfill } = req.body ?? {};
  if (typeof id !== "string" || id.length === 0 ||
      !Number.isSafeInteger(revision) || revision < 1 || typeof fulfill !== "boolean") {
    return res.sendStatus(400);
  }
  if (!seen.has(id)) {
    seen.add(id);
    state.fulfillment_count += Number(fulfill);
    state.revision = Math.max(state.revision, revision);
  }
  return res.sendStatus(200);
});

app.post("/test/reset", (_req, res) => {
  seen.clear();
  state.fulfillment_count = 0;
  state.revision = 0;
  res.sendStatus(204);
});

app.get("/test/state", (_req, res) => res.json(state));

const port = Number(process.env.INVAR_EXAMPLE_PORT ?? "8080");
if (!Number.isInteger(port) || port < 1 || port > 65535) {
  throw new Error("INVAR_EXAMPLE_PORT must be an integer between 1 and 65535");
}
app.listen(port, "127.0.0.1", () => {
  console.log(`Listening at http://127.0.0.1:${port}`);
});
