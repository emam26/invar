# Checkout comparison

## Result

Invar, Hurl and a standard-library Go test agreed on all 33 matched cases per tool. In each version of the event history, the expected stale revision and duplicate payment were detected and every corrected schedule passed. Adding the fourth event took two logical edits in both Invar and Go. The declarative Hurl suite needed updates across seven workflow files. All three replayed the selected failure with one prepared command. Invar took the longest to execute that command on this machine.

## Workload and controls

The comparison ran on 6 December 2026 on Windows 11 Pro build 26300, amd64, with an AMD Ryzen 7 7700 and approximately 15 GiB RAM. The production Invar code was at commit `35e9f65` and reported `dev` when built from source. Hurl was 8.1.0 from the Windows amd64 release archive. Go was 1.26.11. The Hurl archive matched the release digest `dd4eb70d966f37f872d5df9be3926ea18d97e9a93f216cd0875bf0db447d7798`. [Hurl release](https://github.com/Orange-OpenSource/hurl/releases/tag/8.1.0)

All tools used the checkout HTTP simulator from the existing simulation tests, the same JSON fixture files, one reset before every case, and the same final-state assertions. The base history was `placed` at revision 10, `paid` at 20 and `shipped` at 30. The extended history added `delivered` at 40 and raised the expected latest revision to 40. Expected payments stayed at one. For each history the comparison exercised the ordered control, the reverse order, and one adjacent duplicate of each event. It checked the actual HTTP trace and final result independently of the tool reporting it. [Inputs](../../tests/simulation/comparison_data) · [Comparison driver](../../tests/simulation/comparison_test.go)

| Receiver | Three events, per tool | Four events, per tool |
| --- | --- | --- |
| Corrected | 5 passes | 6 passes |
| Accepts older state | 4 passes, reversal failed with revision 10 vs 30 | 5 passes, reversal failed with revision 10 vs 40 |
| Applies duplicate payments | 4 passes, repeated payment failed with 2 vs 1 | 5 passes, repeated payment failed with 2 vs 1 |

All webhook requests returned HTTP 200. There were no execution errors in the matched runs. The extended reversal also passed when replayed against a fresh corrected instance with each tool.

## Fourth-event update

The table counts added and deleted physical lines from `git diff --no-index --numstat` between the saved three- and four-event inputs. The shared one-line JSON payload for `delivered` was added once and is excluded from each row. The comparison driver and simulator are common measurement infrastructure. Lines changed measure the size of the maintenance patch. Time spent editing, reading documentation and learning each tool was outside this pilot.

| Tool | Workflow files touched | Added / deleted | What changed |
| --- | ---: | ---: | --- |
| Invar | 1 | +3 / −1 | Add the fixture reference and raise the revision expectation in YAML. Invar generates the new schedules. |
| Hurl | 7 | +56 / −1 | Add a delivery to five existing chains, add a chain for the new duplicate, and update one shared expected value. Excluding blank lines gives +46 / −1. |
| Go | 1 | +3 / −2 | Add the event ID and raise the expected revision in the JSON input. The reusable parameterized HTTP test stayed unchanged. |

The Hurl baseline uses external payload files, a shared revision variable per stage, and Hurl's request repetition option. A Hurl suite generated from a history by an external helper could reduce the edits. That workflow was outside the comparison. The Go baseline already implements generation from a shared history with standard-library code, which explains why its update size is similar to Invar's. [Hurl request options](https://hurl.dev/docs/request.html#options) · [Go baseline](../../tests/simulation/comparison_native_test.go)

## Replay work and elapsed time

After the tests identify the extended reversal, each tool needs one command with the target and inputs available. Invar reports a failure artifact and replays the recorded sequence after verifying the scenario and fixture digest. Hurl identifies the failing `02-reversed.hurl` file to rerun with the same variables. The Go test names the `reversed` subtest to target with its usual test filter. Hurl and Go rerun the current test definition and can reproduce the original history from the corresponding source revision.

| Tool | Focused replays that reproduced the failure | Median elapsed | Min–max |
| --- | ---: | ---: | ---: |
| Invar | 15/15 | 61.7 ms | 59.0–68.9 ms |
| Hurl | 15/15 | 13.5 ms | 12.0–115.4 ms |
| Go | 15/15 | 9.4 ms | 8.2–10.5 ms |

Timed replays used prebuilt executables, including a compiled Go test binary. A fresh listener and required inputs were ready before each timer started. Each tool first ran an untimed corrected and defective replay. The timed rounds rotated the tool order and measured process launch through output capture. All 45 samples are retained, including Hurl's 115.4 ms sample. Timing excludes installation, builds, locating the replay target in the report and entering the command. Invar's default spacing starts successive webhook requests at least 10 ms apart, so this is end-to-end latency with each tool's default request scheduling. The independent contribution of pacing was not measured. [Raw timings](checkout-comparison-windows-amd64.json) · [Invar scheduling implementation](../../internal/engine/engine.go)

## Reproduce

With Go 1.26 or newer and Hurl 8.1.0, run from the repository in PowerShell. The experiment starts the loopback targets itself.

```powershell
$env:INVAR_COMPARE_HURL = 'C:\path\to\hurl.exe'
$env:INVAR_COMPARE_OUTPUT = Join-Path $env:TEMP 'invar-checkout-comparison.json'
go test ./tests/simulation -count=1 -run '^TestCheckoutComparison$' -v
```

The output variable is optional. The comparison skips unless a Hurl path is supplied, so normal repository tests require no Hurl installation. [Hurl installation](https://hurl.dev/docs/installation.html)

## Decision

**Promising, validate first.** Invar reduced maintenance compared with hand-authored Hurl schedules and kept a durable reference to the exact failed plan. Parameterized Go matched its two logical edits and replayed faster. This controlled run measures one synchronous simulator and one four-event change. It does not resolve the earlier decision criterion of materially lower active developer time. That still calls for independent developers and an unfamiliar receiver before expanding the fault model on the strength of a usability claim. [Decision criterion](competitive-analysis.md#first-comparative-experiment)
