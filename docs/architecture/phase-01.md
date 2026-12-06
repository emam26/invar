# Phase 01 architecture and acceptance plan

```mermaid
flowchart LR
  YAML[Scenario YAML and JSON fixtures] --> Config[Strict local configuration]
  Config --> Plan[Ordered control and bounded delivery variations]
  Plan --> Run[Reset and deliver over loopback HTTP]
  Run --> Observe[Read final JSON state and evaluate assertions]
  Observe --> Report[Text, JSON and JUnit]
  Observe -->|Assertion failure| Artifact[Versioned sequence and contract digest]
  Artifact -->|Replay with validated contract| Run
```

| Boundary | Phase 01 decision |
| --- | --- |
| Delivery plan | Baseline always first. One full reversal and one adjacent duplicate per original event when configured. Budget counts the baseline. No logical fixture mutation. |
| Isolation | Explicit reset POST before every case with 2xx required. Synchronous processing contract. Use one fresh or exclusive disposable instance. Probe after serial delivery. |
| Outcome | Exit 0 for success, 1 for business assertions with valid state, 2 for input or execution errors. Errors stop the suite. A failed baseline stops attribution to a fault. |
| Bounds | Up to 32 events, 34 cases and 33 deliveries per case. Webhook starts spaced by at least 10 ms. Total run deadline 60 s. Per-request 1 ms–10 s. State and individual fixture bodies capped at 256 KiB. |
| Replay | Artifact v1 records generator v1, exact IDs and order, delivery HTTP statuses, observed integer comparisons and semantic digest. Replay matches a generated case and validates the current fixture bytes. The demo profile recreates the original target. With `--corrected`, replay checks the same schedule and assertions against the corrected demo app. The generic profile requires an explicit YAML. |
| Privacy | Fixture and probe bodies remain in memory. Assertion fields, values, fixture IDs and their contract digest are reportable. Use synthetic names and numbers. Share referenced fixtures only after review. |
| Trust | HTTP loopback port only, static mapping of localhost, no creds, queries, redirects or proxies, and no filesystem paths pulled from an artifact. Relative fixture reads are confined by a Go filesystem root. |

## Acceptance checks

1. Validate strict schema, version and fixture failures, including Windows paths with spaces.
2. Verify dry-run locals with zero HTTP requests and doctor with a read-only probe.
3. Verify reset failure prevents delivery. Confirm a failed baseline stops variants and transport/probe failures exit 2.
4. Run the bundled demo. Both ordered controls must pass. The defective app must fail the two named invariants despite only HTTP 200 deliveries. The corrected app must pass identical cases.
5. Replay a bundled artifact and verify exit 1. Replay a generic case against a corrected contract and verify exit 0. Reject edited schedules or changed fixture bytes before sending requests.
6. Capture clean-build status, build target and binary version. Walk through install, demo, init, state assertion, rerun, reproduction and CI output without undocumented steps.
7. Record Windows runtime evidence and distinguish native Linux/macOS CI from cross-compilation.

Spaced sequential sends make the planned schedule easy to inspect. This phase tests terminal observed state. It does not probe transient state or represent arbitrary provider network behavior.
