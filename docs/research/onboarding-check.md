# Independent Windows onboarding check

One reviewer walkthrough on 6 December 2026 used a fresh temporary directory and a process-local PATH on Windows 11 Pro (build 26300, AMD Ryzen 7 7700, 16 GB RAM). The provided amd64 binary reported `invar 0.1.0-dev` and matched the supplied SHA-256 manifest (`05b86190e4c0ced950b43d19c96bca11cfc26c553b6b5473f423a42f289a494b`).

| Check | Observed | Timing boundary |
| --- | --- | --- |
| Install and identify binary | 195 ms with a matching checksum and version | Fresh directory, copy, checksum, temporary PATH, and version command. Binary and manifest already on disk. |
| Bundled demo | 216 ms, exit 0 | CLI invocation through demo completion. The ordered control passed, the two intended failures returned only HTTP 200, and all corrected cases passed. |
| Bundled replay | 54 ms, exit 1 | Ran the printed command verbatim in PowerShell. Reversal reproduced the same revision assertion. |
| Build disposable application | 1,073 ms | Warm Go 1.26.11 installation and build cache. Built the README's Go example. |
| First customized business check | 1,035 ms after build, exit 1 | Write two local fixtures, start server, check probe, answer the wizard, validate, diagnose, preview, and execute. Answers were scripted. |

The second terminal started the defective Go example with `-broken -port 18082`. With `invar init --interactive --output local.yaml`, the reviewer supplied the target `http://127.0.0.1:18082`, valid POST and probe paths, and two external fixtures in logical order. The test replaced the default equality assertion with a named upper bound, `at_most_one_fulfillment` (`fulfillment_count lte 1`). The wizard wrote 23 YAML lines including four comments. Dry-run previewed four cases. The ordered control, reversal, and completion duplicate passed. The request duplicate produced three successful HTTP responses and observed two fulfillments. The printed generic replay arguments selected the same assertion failure and returned exit 1.

For CI-style output, the same scenario generated parseable JUnit XML with four tests, one failure, zero errors, and exit 1. Restarting the local app in corrected mode passed all four cases and returned exit 0 for replay against the same saved schedule. Both app processes were stopped after the checks.

These observations cover a prepared Windows setup with the documented Go example. The binary was already available, the Go toolchain and cache were warm, and the example's routes and state contract were known. A timed human adaptation to an unfamiliar service, network installation and other platforms need separate checks.
