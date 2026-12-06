# Invar project status

Updated 6 December 2026. Phase 00 cleared the research gate for a narrow proof of concept. Phase 01 demonstrated the local HTTP detection and replay workflow. Invar is a development build.

## Evidence and implementation

| Gate | Result |
| --- | --- |
| Phase 00 research | Verified provider guarantees and the provenance of five issue reports. Compared documented capabilities and setup of direct and adjacent tools. Developer effort remains a hypothesis. [Problem validation](research/problem-validation.md) · [Competitive analysis](research/competitive-analysis.md) |
| Ordered control | The defective and corrected synthetic services passed the same ordered case. |
| Fault detection | Reversal produced revision 1 with expected 2. A repeated request produced two fulfillments with expected one. All webhook requests returned HTTP 200. |
| Corrected control | The corrected service passed all four cases, including both triggering schedules. |
| Replay | Both demo artifacts reproduced the named assertion. Invar 0.1.0-dev.2 replayed those existing artifacts against the corrected demo with exit 0. Integration tests verified generic replay against the corrected app and rejection of edited schedules or changed fixture bytes before HTTP requests. |
| Execution and safety | Tests covered refused reset, redirected requests, proxy isolation, request timeouts, cancellation, invalid state, exact integer comparisons, traffic-free dry-run, and stopped fault generation after a failed control. |
| Developer workflow | Noninteractive and guided init, strict validation, read-only doctor, dry-run, replay commands, JSON and JUnit. FastAPI and Express each passed four schedules in a Windows smoke test. |
| Platforms | Functional CLI runs on Windows amd64 and Linux amd64 under WSL2. Built Windows, Linux and macOS binaries for amd64 and arm64 with CGO disabled and SHA-256 checksums. Native macOS and arm64 runtime checks remain pending. |

## Verification and review

- Windows with Go 1.26.11 passed `go test -count=1 ./...`, `go vet ./...`, formatting inspection and module checksum verification. A short config fuzz run executed 110,634 inputs across four workers without a reported failure. The run was a smoke check with a four-second fuzzing budget.
- Ubuntu under WSL2 with Go 1.26.11 passed `go test -race -count=1 ./...`, `go vet ./...`, module checksum verification and the built Linux demo. This validates Linux amd64 in that environment.
- Independent reviewers contributed research, design review and HTTP integration tests. Code review identified YAML float coercion and unsafe example replay quoting. Regression coverage rejects fractional assertion values. Replay output now quotes paths and artifacts cannot supply the path rendered as a command.
- One independent Windows walkthrough measured 195 ms for placing and checking the already available executable, 216 ms for the bundled demo, and 1.035 s for the scripted workflow using a prepared local integration. These single-run measurements exclude download, human input and learning time, and development tool installation. [Onboarding check](research/onboarding-check.md)
- A follow-up PowerShell 5.1 check launched the executable by its full path from outside the checkout. Development build `0.1.0-dev.1` printed usable absolute executable paths and reproduced both failures with the printed commands. The earlier demo artifact also replayed successfully.
- The black-box suite builds and runs the CLI against an independent synthetic checkout server. Seven configured profiles and corrected generic replay with JUnit reporting passed on Windows and under WSL2. The tests compare actual HTTP request traces, exit codes, reports and artifact counts. Linux race tests and vet passed, and all six rebuilt binaries matched their SHA-256 manifest. [Simulation scenarios](guides/simulations.md)
- The repository CI workflow targets Windows, Linux and macOS.

## Open validation

Historical reports are research inputs. Phase 01 experiments used only disposable synthetic services. No historical bug reproduction, matched competitor trial or adoption survey has been executed. Phase 01 assumes synchronous processing, a correct reset implementation and an exclusive app instance. It observes terminal integer state and reports values selected by assertions.

The matched checkout comparison is complete. Each tool agreed on 33 cases. Extending the history took two logical edits for both Invar and parameterized Go, while hand-authored Hurl required seven workflow file changes. All three replayed the selected failure, and Invar took the longest to execute the prepared command. [Checkout comparison](research/checkout-comparison.md)

Three coding agents completed six timed trials on a new inventory webhook app. Invar had the fastest median setup, extension and replay in this pilot. Hurl with a generator had the fastest single extension. Active human developer time remains unmeasured. Keep provider support, seeded concurrency and delay, asynchronous observation, reduction and release distribution behind their roadmap gates. [Inventory developer pilot](research/inventory-developer-pilot.md)
