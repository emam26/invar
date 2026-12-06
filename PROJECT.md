# Invar

Break delivery, not business logic.

## Purpose and evidence

Invar is a local-first, language-independent CLI for testing whether an application preserves observable business rules under unreliable webhook delivery. Its first users are backend developers who maintain billing, fulfillment and custom HTTP consumers, and the QA engineers who exercise those integrations in CI.

Stripe documents duplicate deliveries and no ordering guarantee. GitHub's failed delivery policy differs. Public reports describe stale billing state, repeated effects and asynchronous application errors. They establish plausible failure modes and motivate a test harness. The initial reports do not estimate production frequency or market demand. [Evidence and revision audit](docs/research/problem-validation.md)

Existing tools already implement much of the workflow. Hurl is a strong generic baseline for reset, HTTP calls and state assertions. The closest provider-specialized baselines add delivery variations and probes. The product hypothesis is that generating schedules and saving immediately replayable failures reduces authoring and diagnosis effort for a generic HTTP integration. Test that claim under matched conditions before expanding. [Competitive analysis and continuation rule](docs/research/competitive-analysis.md)

## Current and first-release scope

| Phase 01 proof of concept | First-release targets gated on evidence |
| --- | --- |
| Generic JSON requests to a disposable synchronous HTTP application | Generic HTTP and Stripe test signatures with independent provider validation |
| Ordered control, reverse delivery, and one adjacent duplicate per event | Bounded seeded generation, concurrency, delay, retry simulation and combinations |
| Explicit reset and one final HTTP JSON read per case | Test lifecycle and explicit asynchronous completion with polling |
| Exact signed integer equality and bounds on observable fields | Typed business assertions and rules with declared applicability |
| Immutable schedules and digest-checked replay artifacts | Bounded reduction preserving failure identity and flakiness assessment |
| Bundled demo, init wizard and template, dry-run, doctor, text/JSON/JUnit | Reviewed cross-platform installation, language examples and CI onboarding |

The user owns the logical event history, fixtures, test state and business oracle. Faults vary delivery of that history. Future omission requires explicit opt-in and assertion applicability, and must preserve the distinction between logical occurrence and delivered inputs. A version and seed will describe the planned schedule when random generation is added. External execution and thread scheduling remain properties of the target.

## Architecture

Go builds a self-contained binary. Cobra handles command parsing and help. Go YAML v3 supplies strict struct decoding. The standard library handles HTTP, guarded fixture reads, exact integer observation, timing, artifacts and reporting. The CLI coordinates small packages for config, planning/execution, saved artifacts and the synthetic target. The current provider is generic HTTP, with a signing/request-preparation boundary to be extracted when a second provider justifies it. [Architecture and Phase 01 plan](docs/architecture/phase-01.md) · [Design decision](docs/decisions/0001-local-reliability-proof.md)

Every case requires a successful reset, followed by bounded HTTP delivery and a state probe. Classification is based on execution evidence and application state. Case results distinguish failed assertions from refused or failed requests, incomplete state and malformed responses. Phase 01 is restricted to one loopback origin. Config and artifact files cannot execute code or select network destinations outside that origin.

## Roadmap and gates

| Phase | Gate |
| --- | --- |
| 00 Research | Verified delivery semantics and reported use cases, nearest alternatives checked, measurable hypothesis and stop rule |
| 01 Proof | Ordered controls and actual HTTP failures detected through state, corrected positive control, reproducible artifacts and working first-run flow |
| 02 Execution | Seeded schedules, bounded concurrency and time, explicit retry and delay semantics, cancellation and race tests |
| 03 State and isolation | Asynchronous readiness, typed assertions and applicability, exercised preconditions and clean reset |
| 04 Reproduction and reduction | Stable artifact semantics, repeat runs, bounded reduction against the same named failure, unstable cases identified |
| 05 Providers | Test-mode Stripe fixtures and signatures checked against official tooling, event time independent of signing time |
| 06 Developer experience | Native platform verification, FastAPI/Express/Go onboarding, artifact/report CI docs, independent first-use measurements |
| 07 Evaluation | Matched baseline trials, fixed corpus and environment, error-rate and reproducibility evidence |
| 08 Release | License and notices reviewed, package/name reviewed, stable checksummed distribution, security policy, public docs and explicit publication authorization |

The working name and command are Invar. Existing projects use `invar`, including [invar-tools](https://pypi.org/project/invar-tools/) and [invar-cli](https://docs.rs/crate/invar-cli/latest). A public module URL and package registry names require confirmed ownership and a collision check. The local Go module is intentionally unpublished.

## Evaluation

Run identical histories and schedules against synthetic defective and corrected pairs. Require an ordered control, observe state after processing, and treat setup or transport failures as a separate outcome. Log app revision, fixture hashes, tool versions, schedule count, seeds where relevant, system and wall time. Record known applicable bugs detected, misses, corrected false positives, replay success, reduction size and attempt count, authored lines, first-use elapsed time and process resources. Report denominators, repetitions and confounders. Leave actual adoption claims to independent users and extended results.

For the next decision, compare Hurl and a native test on a generic service with identical observables and reset. For a payment-specific comparison, run the pinned provider baseline only with a matched test-mode workload. Record added boilerplate and the time from failure to rerun before claiming differentiation.

First-use targets are under one minute for installation, two minutes for the bundled demo, ten minutes for a meaningful small integration, and one replay command. Test the documented path on Windows, Linux and macOS. Core CLI use needs neither Go, Docker, a cloud account nor credentials when a binary is available. Distinguish extracting an existing executable from building it and distinguish prepared-example time from first-use time.

## Risks and direction

Incomplete state visibility, invalid business assumptions, asynchronous writes after reset, target drift and unobserved side effects can invalidate conclusions. The disposable app and its observable contract matter as much as the runner. Benchmarks on synthetic bugs establish detection under defined schedules and cannot establish production frequency.

Use provider-focused webhook testing until the usability and evaluation gates warrant expansion. Queue systems, dashboards, hosted execution, database adapters and additional infrastructure are outside the first release plan.
