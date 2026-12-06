# Contributing to Invar

Start with [project scope](PROJECT.md) and [current status](docs/STATUS.md). Changes to request scheduling, isolation or replay should include a concrete failure case and explain how the controls rule out a test setup error.

Use Go 1.26 or newer. Run `go fmt ./...`, `go test ./...`, `go vet ./...` and the bundled demo. Run `go test -race ./...` where a supported C toolchain is installed. Use synthetic fixtures and disposable localhost services for integration checks. Document any acceptance check you could not run.
