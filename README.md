# Invar

Break delivery, not business logic.

Invar tests what your webhook consumer did after the requests succeeded. Give it an ordered history of JSON events and a way to read test state. It generates repeated and reversed deliveries, checks the state you specify, and saves a replay command when an assertion fails.

## Install and try the demo

Use the standalone build for your OS and CPU, if provided with your checkout. Check the file against `dist/SHA256SUMS`. Put it on your PATH as `invar` on Linux or macOS, or `invar.exe` on Windows. The binary runs without Go, Docker, credentials or an account.

If building from this source checkout, use Go 1.26 or newer:

```sh
# Linux and macOS
go build -trimpath -o invar ./cmd/invar
./invar version
./invar demo
```

```powershell
# Windows PowerShell
go build -trimpath -o invar.exe ./cmd/invar
.\invar.exe version
.\invar.exe demo
```

For a binary on PATH, run `invar version` and `invar demo`. To upgrade, replace the existing executable with a newly built or checksummed binary, then run `invar version` from a new terminal and confirm it resolves to the intended copy.

The demo starts and stops two bundled targets on ephemeral local ports. Ordered delivery passes in both versions. In the defective app, two schedules return HTTP 200 for every delivery while violating a business rule. The same schedules pass in the corrected app. When running a built executable, copy a printed replay command into the same shell to rerun the failure in a new demo instance. The command includes the executable path. The demo exits successfully when both expected failures and all controls are observed. It retains artifacts in `.invar/` in your current directory.

Append `--corrected` to a printed replay command to run that exact sequence against the corrected demo app. A passing replay exits 0. Use the printed command as-is to reproduce the original failure with exit 1. For your own application, start the fixed version and use `replay --scenario` with the original scenario contract.

## Test a local application

The examples below use a binary on PATH. For a binary in the checkout, substitute `./invar` on Linux or macOS or `.\invar.exe` in PowerShell.

1. Run `invar init --interactive --output local.yaml`. Enter the loopback origin of a disposable app, its routes and each JSON fixture path relative to `local.yaml`, in logical event order. Choose an integer field returned by your state endpoint. For a ready-to-run scenario, use `invar init --output local.yaml` with the bundled example below.
2. Implement or reuse an HTTP state endpoint and a test-only reset endpoint. Reset must clear the app's state and side effects before returning 2xx. The webhook must finish writes before acknowledging delivery in this version.
3. Run the checks and inspect the plan.

   ```sh
   invar validate local.yaml
   invar doctor local.yaml
   invar run local.yaml --dry-run
   invar run local.yaml
   ```

4. Copy the replay command from a failed case. For a generic artifact pass the original YAML and keep the same JSON fixture bytes. You can point the YAML at a fresh app listening on a different loopback port.

   ```sh
   invar replay .invar/failure-123456789.json --scenario local.yaml
   ```

## Examples

Run `go run ./examples/generic -broken` in one terminal and the commands above in another using the scenario from noninteractive `init`. Stop the server and restart using `go run ./examples/generic` to run the corrected app. The same failing schedule should now pass. For an equivalent HTTP contract in another framework, see [FastAPI](examples/fastapi/README.md) or [Express](examples/express/README.md).

If port 8080 is busy, use `-port 18080` for the Go example and set `target: http://127.0.0.1:18080` in the YAML.

The scenario format uses ordinary YAML:

```yaml
version: 1
name: fulfillment
target: http://127.0.0.1:8080
webhook: /webhook
reset: /test/reset
observe: /test/state
events:
  - id: request
    fixture: events/request.json
  - id: complete
    fixture: events/complete.json
faults: [duplicate, reorder]
assertions:
  - name: exactly_one_fulfillment
    field: fulfillment_count
    op: eq
    value: 1
```

Use `fixture` for a relative JSON file or `payload` for inline JSON text. Each event ID identifies the fixture in reports. Keep any real application event IDs inside the fixture bytes. Nested assertion paths use periods, such as `order.fulfillment_count`. Values are signed 64-bit integers. Operators are `eq`, `lte`, and `gte`. The same checks apply to every case since each delivers every event at least once.

## CI and troubleshooting

Start a fresh test instance, wait for its probe, then run `invar run local.yaml --format junit > invar-results.xml`. Use `--format json` for structured logs or plain text by default. Archive `invar-results.xml` and `.invar/` on failure. Preserve the exit status in any shell wrapper. Repository CI exercises the bundled CLI workflow on all three operating systems.

| Exit | Meaning |
| --- | --- |
| 0 | The command succeeded |
| 1 | A valid state observation violated a business assertion |
| 2 | Invalid input, execution or reporting error |

- If the probe is unreachable, start the app and check the local port. `doctor` only calls the read-only probe and checks types. Exercise the POST routes with `run`.
- If reset fails, route it to a test-only handler and ensure state is clear before it acknowledges. Use the app exclusively for one Invar run.
- If the ordered control fails, inspect the fixture and assertion before attributing a failure to delivery conditions. Invar stops after a failed baseline.
- Reports include event labels and selected assertion values. Raw request and state bodies are excluded. Use synthetic or sanitized data and keep test probes off production.

Phase 01 supports generic loopback HTTP, synchronous handlers and sequential delivery. Stripe signing, concurrency, asynchronous polling and failure minimization are planned. See [project scope and evidence](PROJECT.md) and [contribution guidelines](CONTRIBUTING.md).

## Test Invar itself

From the repository root, run `go test ./tests/simulation -v` with Go 1.26 or newer. The suite builds Invar and tests it against an independent local checkout service. [Simulation scenarios and expected results](docs/guides/simulations.md)
