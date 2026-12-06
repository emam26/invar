# Express test target

Run from the repository root with Node.js 22 or newer.

```sh
npm ci --prefix examples/express
npm start --prefix examples/express
```

In another terminal, run `invar init --output local.yaml`, `invar doctor local.yaml` and `invar run local.yaml`. The example processes synthetic fulfillment events synchronously, ignoring duplicate event IDs and retaining the newest revision. All generated schedules should pass.

If port 8080 is busy, set `INVAR_EXAMPLE_PORT` to a free port before starting Express, then update `target` in `local.yaml`.
