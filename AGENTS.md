# Agent Instructions

- Keep v1 pragmatic: command-scoped secret injection, no ambient shell secrets, no persistent flat env files.
- Do not claim same-host sudo/root isolation. Shared hosts must block user-owned profiles by policy instead.
- Prefer the Go standard library. Add dependencies only when they clearly reduce risk or complexity.
- Every behavior change needs the smallest relevant oracle first: `gofmt`, `go test`, then broader checks.
- Keep dependencies pinned through `go.mod`/`go.sum`, pinned GitHub Actions, and lockfiles where available.

