# Invar repository instructions

Read [PROJECT.md](PROJECT.md) for scope and [docs/STATUS.md](docs/STATUS.md) for the current gate. Work from strong evidence and record decisions at the level needed to resume development.

- Check Git status before editing. Preserve unrelated edits. Keep local commits focused, and obtain authorization before publishing.
- Delegate bounded, independent tasks when supported. Set file ownership, expected evidence and a handoff. Integrate after review. Get independent review for changes to delivery, assertion or replay semantics.
- Use idiomatic Go and the existing package boundaries. Keep CLI presentation separate from planning and HTTP. Preserve config version semantics. Extend frameworks and interfaces when practical use justifies them.
- Keep targets disposable and local for Phase 01. Use synthetic or sanitized fixtures. Avoid ambient credentials, automatic redirects, executable config and raw application bodies in artifacts. Check proposed limits and lifecycle changes against adverse cases.
- Add targeted regression tests when behavior changes. Run `go test ./...`, `go vet ./...` and formatting checks before calling a change ready. Run the built CLI through relevant user workflows. Use race and native platform tests where available, and record unexecuted checks.
- Prefer targeted search and reads. Keep state in the repository. Update status and docs when behavior or evidence changes. Require successful controls, tested integration, reviewed risks and clear limitations before completing a gate.
