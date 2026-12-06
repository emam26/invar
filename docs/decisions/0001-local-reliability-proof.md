# 0001 · Prove the local HTTP workflow first

Accepted for Phase 01 on 6 December 2026.

Competitor overlap makes bulk feature implementation premature. Use an ordered control and two deterministic fault families against a disposable generic HTTP service. Define the business checks in YAML and replay using the exact recorded case. Evaluate setup effort against existing HTTP test runners before building more scheduling and adapter abstractions.

Go and the standard library provide distribution, HTTP, confinement and exact JSON integer parsing. Cobra is used for discoverable commands and uniform help. Go YAML v3 is used for strict fields and a stable decoder API. Dependencies are pinned in the module file and checksummed. Freeze the current integer contract while collecting actual use cases for richer comparisons.

Reject remote origins in this proof. Require an explicit test reset and synchronous observation so assumptions are visible and reproducible. Store the fixture-byte digest instead of embedding fixture bodies. This requires keeping sanitized inputs with the test, but reduces the risk of leaking credentials or customer data when sharing a failure.

Use the MIT license for the project baseline. Review dependency notices and public packaging before distribution. Use `invar` as a local module and executable name pending ownership of the public repository path.
