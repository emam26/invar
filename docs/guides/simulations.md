# Simulate webhook deliveries to test Invar

Run from the repository root with Go 1.26 or newer.

```sh
go test ./tests/simulation -v
```

The suite builds and launches the actual Invar CLI and drives a separate synthetic HTTP target on loopback. It requires no running application or provider account. The same suite runs through `go test ./...`.

The [checkout history](../../tests/simulation/testdata/checkout.yaml) has three events. An order is placed at revision 10, paid at 20 and shipped at 30. The declared invariants require one payment and revision 30. The simulated app records the observed sequence of reset, webhook and probe requests. The tests compare that sequence with the expected plan and check the reported outcome and exit code.

| Scenario | Expected behavior |
| --- | --- |
| Stale event applied after reversal | Ordered control passes. Reversal returns only HTTP 200 and fails the revision assertion with observed 10 and expected 30. Exit 1 and one replay artifact. |
| Payment accepted twice | Ordered control passes. Repeated payment returns only HTTP 200 and fails the payment assertion with observed two and expected one. Exit 1 and one replay artifact. |
| Corrected receiver | All five schedules pass. Exit 0 with no failure artifacts. |
| Case budget of three | Run exactly three schedules, including the ordered control. |
| Reset refused with HTTP 409 | Stop before delivering any webhook. Report an execution error with exit 2. |
| Receiver rejects the first reversed event with HTTP 503 | Ordered control passes. Stop the faulty case before reading its state. Report an execution error with exit 2. |
| State probe returns malformed JSON | Report an execution error with exit 2 even though the ordered webhook requests succeeded. |
| Replay after a fix | The same saved reversal passes on a corrected receiver on a fresh port. A JUnit report from the original artifact retains the original named failure. |

The three execution-error cases must produce no business failure artifacts. These synthetic tests cover Phase 01 scheduling and reporting. They exercise sequential delivery and synchronous state observation.

The same checkout simulator also drives an opt-in comparison of Invar, Hurl and a plain Go test. [Comparison and reproduction commands](../research/checkout-comparison.md)
