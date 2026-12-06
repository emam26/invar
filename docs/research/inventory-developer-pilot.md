# Inventory webhook developer pilot

## Results

All six trials passed setup, extension and focused replay on their first checker attempt. The checker accepted 210 scheduled case executions across the trials. The diagnostic audit confirmed the expected final-state values, including the extended reversal's observed safety stock of 4 versus the expected 7. [Raw timings, commands and diagnostics](inventory-developer-pilot-data.json)

| Agent | Order | Tool | Setup | Add event | Replay |
| --- | ---: | --- | ---: | ---: | ---: |
| A | 1 | Invar | 16.68 s | 8.47 s | 4.39 s |
| A | 2 | Hurl with a Python generator | 49.47 s | 5.12 s | 4.88 s |
| B | 1 | Hurl with authored workflows | 38.44 s | 28.83 s | 10.86 s |
| B | 2 | Go | 32.05 s | 12.08 s | 13.63 s |
| C | 1 | Go | 26.98 s | 14.00 s | 10.19 s |
| C | 2 | Invar | 17.78 s | 9.12 s | 6.02 s |

| Tool | Median setup | Median add event | Median replay |
| --- | ---: | ---: | ---: |
| Invar | 17.23 s | 8.80 s | 5.20 s |
| Hurl | 43.96 s | 16.97 s | 7.87 s |
| Go | 29.52 s | 13.04 s | 11.91 s |

Invar had the shortest median for each task. Hurl with a reusable generator had the fastest individual extension at 5.12 seconds, after the longest setup at 49.47 seconds. The two Hurl trials used different implementations, so their median summarizes the observed tool choices and is sensitive to either observation. The agents used the Invar command printed with the artifact, the Hurl file named in its failure report, and the Go test's named subtest. Go replay used ordinary `go test` and included its build and startup cost. The earlier checkout comparison measured prepared command execution and used prebuilt binaries for all three tools. [Checkout comparison](checkout-comparison.md)

Both Hurl participants reported command-tool refusals while submitting compound shell commands. The affected phase timings include the time spent switching to separate commands. The exact attributable delay was not available. Each tool's setup and extension passed on the first checker attempt.

**Decision.** This pilot supports testing Invar's setup and replay workflow with human developers. The timed Hurl generator also shows why a reusable baseline matters. The small agent-only result cannot resolve the active human-time threshold for broadening the product.

## Method

The checkout comparison measured changed lines and the runtime of a ready-to-run command. This follow-up measured elapsed time from receiving a task through passing an independent check. The app was a new disposable Python inventory receiver with a synchronous HTTP contract. A stock receipt adds 12 units. Two subsequent events set the safety stock threshold to 4 and then 9. The extension adds a fourth event that sets it to 7.

An independent checker ran each authored suite against the corrected app and against two separately defective variants. It verified each reset, delivered fixture, HTTP status and state read, and checked the set of actual schedules. The reversed history exposes the stale threshold variant. The duplicate receipt exposes the repeated stock credit variant. Each tool must cover the ordered history, one reversal and one adjacent duplicate per event. For replay the checker accepts only the saved or selected reversal and requires it to pass on the corrected app and reproduce the assertion failure on the stale app. [Task brief](../../tests/developer_pilot/tasks.md) · [Inventory receiver](../../tests/developer_pilot/inventory.py) · [Checker](../../tests/developer_pilot/pilot.py)

Three independent coding agents worked in separate, initially empty directories. Each tried two tools. A used Invar then Hurl. B used Hurl then Go. C used Go then Invar. Each tool therefore had one first exposure and one second exposure. The toolchains were ready on the same Windows 11 amd64 host. The versions were Invar 0.1.0-dev.2, Hurl 8.1.0, Go 1.26.11 and Python 3.11.9. Trials overlapped on the same host. The preflight ran separately and did not contribute observations.

The setup timer started after the checker staged the three shared fixtures. It included reading tool references, writing the workflow, running commands and fixing any rejected checks. The extend timer started when the checker provided the fourth fixture and updated oracle. The replay timer included finding the failure in the report, constructing the command and checking two fresh targets. Each timer ended at the first accepted check. Shell execution, compilation during the task, and checker overhead are included in these wall times. Installation, fixture creation and release setup are excluded.

These were coding-agent measurements. They do not estimate human onboarding time. Two observations per tool on one simple service cannot separate tool effects from agent differences, shared host contention or experience carried into the second trial.

## Repeat the trial

Use the [task brief](../../tests/developer_pilot/tasks.md) and the same checker with a fresh work directory per tool. Supply a dedicated free loopback port per participant. Install the three tools first, then start each timer in PowerShell. Substitute the authored suite or replay command at each check.

```powershell
$pilot = 'F:\invar\tests\developer_pilot\pilot.py'
python $pilot start setup 18130
python $pilot check setup -- <suite command>
python $pilot start extend 18130
python $pilot check extend -- <updated suite command>
python $pilot start replay 18130
python $pilot check replay -- <focused replay command>
```

The angle-bracketed arguments are placeholders. The checker launches and stops the app, and stores timing and reports in the working directory's `.pilot` folder. For a human follow-up, assign the six possible tool orders across participants, record active time separately from tool runtime and pauses, and retain incomplete tasks and rejected checks.
