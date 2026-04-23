# credctl

`credctl` runs a command with explicit, profile-scoped credentials fetched just
in time from a secret backend. It replaces the old pattern of sourcing a flat
`.env` in a login shell, where every subsequent pane, editor subprocess, hook,
or package script silently inherits credentials it never asked for.

The core invocation is:

```sh
credctl exec <profile> -- <cmd> [args...]
```

The spec of record is [`docs/credctl-spec.md`](docs/credctl-spec.md). This
README is the short tour.

## Status

- v1 draft. Small, auditable, `stdlib`-only Go.
- Platforms: macOS and Linux. No Windows/WSL in v1.
- Backends: 1Password CLI (`op`) and GCP Secret Manager via `gcloud`.

## What v1 does

- Builds a minimal child environment from a safelist (`PATH`, `HOME`, `USER`,
  `LOGNAME`, `SHELL`, `TERM`, `LANG`, `LC_*`, `TZ`, `TMPDIR`,
  `XDG_RUNTIME_DIR`), then overlays declared secrets, declared tool-state env
  vars, and `CREDCTL_PROFILE=<profile>`.
- Strips credential-like variables (`*_TOKEN`, `*_SECRET`, `*_KEY`,
  `*_PASSWORD`, and well-known names like `OPENAI_API_KEY`,
  `ANTHROPIC_API_KEY`, `GH_TOKEN`, `GITHUB_TOKEN`,
  `GOOGLE_APPLICATION_CREDENTIALS`, `AWS_ACCESS_KEY_ID`,
  `AWS_SECRET_ACCESS_KEY`) from the parent unless the profile declares them.
- Enforces a per-profile host allowlist. A profile that does not list the
  current host will not run.
- Ensures each declared tool-state directory lives under `$HOME`, is a real
  directory (no symlinks in the path under `$HOME`), and has `0700`
  permissions.
- Fails loudly on an empty resolved secret, a missing backend/ref, a NUL byte
  in a value, or a tool env name that collides with an inherited variable or a
  declared secret.
- `exec` replaces the credctl process with the child (`execve`), so secrets
  are not kept alive in an intermediary.

## What v1 does not claim

`credctl` is a CLI activation layer, not a secret store, and not a sandbox.

- **No defense against same-host sudo/root.** A privileged local operator can
  inspect live process env and child memory. Do not rely on credctl for that
  boundary; use host/account isolation, per-user VMs, or a remote broker that
  never releases raw personal secrets to a shared host.
- **Shared hosts must block user-owned profiles by policy.** The catalog host
  allowlist is the mechanism: keep user-owned profiles off shared hosts
  instead of pretending credctl can hide them.
- **No login-shell sourcing, no persistent materialized `.env` under `$HOME`,
  no rotation, no team policy engine, no ambient subshell** (`shell`,
  `materialize`, `doctor` are deferred).

## Install

Requires Go 1.26 or newer.

```sh
go install github.com/bridgeburner/credctl/cmd/credctl@latest
```

Or build from a clone:

```sh
git clone https://github.com/bridgeburner/credctl.git
cd credctl
go build -o bin/credctl ./cmd/credctl
```

Runtime dependencies for the backends you use:

- `op` backend: the [1Password CLI](https://developer.1password.com/docs/cli/)
  on `PATH`, signed in.
- `gcp-sm` backend: `gcloud` on `PATH`, authenticated with a principal that
  can read the referenced secret versions.

## Catalog

Catalog path resolution, in order:

1. `--catalog <path>` global flag.
2. `$XDG_CONFIG_HOME/credctl/catalog.toml`.
3. `~/.config/credctl/catalog.toml`.

A minimal catalog (see [`examples/catalog.toml`](examples/catalog.toml)):

```toml
[profiles.personal]
owner = "user"
hosts = ["macbook"]

[profiles.personal.env.OPENAI_API_KEY]
backend = "op"
ref = "op://Private/OpenAI/api-key"

[profiles.personal.tools.codex]
env = "CODEX_HOME"
state_dir = "~/.local/state/credctl/profiles/personal/codex"

[profiles.paperclip-senna]
owner = "service"
hosts = ["morpheos-dev-senna"]

[profiles.paperclip-senna.env.OPENAI_API_KEY]
backend = "gcp-sm"
ref = "projects/apex-dev/secrets/paperclip-openai-api-key/versions/latest"
```

Rules the loader enforces:

- `owner` must be `"user"` or `"service"`.
- `hosts` must be non-empty; profiles without an allowed current host are
  rejected at run time.
- Secret and tool env names must be valid shell identifiers
  (`[A-Z_][A-Z0-9_]*`).
- Each secret must declare both `backend` and `ref`.
- Each tool must declare both `env` and `state_dir`.

## Commands

| Command | Purpose |
|---|---|
| `credctl exec <profile> -- <cmd> [args...]` | Validate host + state dirs, resolve declared secrets, build the child env, then `exec` the command. |
| `credctl preflight <profile>` | Run the same validation and resolution as `exec`, without running the command. Prints `ok` on success. Never prints secret values. |
| `credctl list` | Print available profiles, one per line, sorted. |
| `credctl which <secret> --profile <profile>` | Print `<backend>\t<ref>` for one declared secret. Never resolves the value. |

Global flag:

- `--catalog <path>` — override catalog path.

Example:

```sh
credctl exec personal -- codex
credctl preflight paperclip-senna
credctl which OPENAI_API_KEY --profile personal
credctl list
```

## Development

Checks (see [`Makefile`](Makefile)):

```sh
make fmt          # gofmt -w
make check        # fmt-check + vet + actionlint + zizmor + go test ./...
make secrets-check  # detect-secrets via pre-commit
```

Pre-commit hooks are configured in [`.pre-commit-config.yaml`](.pre-commit-config.yaml).
Install and run with:

```sh
pre-commit install
pre-commit run --all-files
```

CI runs the same suite.

Project posture:

- Prefer the Go standard library. New third-party dependencies are rare and
  must be at least 14 days old before adoption.
- Pin everything: `go.mod` / `go.sum`, GitHub Actions, and lockfiles.
- Every behavior change starts with the smallest oracle: `gofmt`, then
  `go test`, then broader checks.

## License

See [`LICENSE`](LICENSE).
