# credctl -- Spec

Status: draft v1
Last updated: 2026-04-23

## 1. Problem

Multiple developer machines need to run CLIs with different credential sources while avoiding accidental credential reuse across work, personal, and service contexts.

The original footgun is ambient shell secrets: a login shell sources a flat secret file, then every pane, editor subprocess, hook, package script, and background service inherits credentials it did not explicitly ask for.

`credctl` replaces that pattern with explicit profile-scoped execution:

```sh
credctl exec <profile> -- <cmd> [args...]
```

## 2. Goals

| ID | Goal |
|---|---|
| G1 | Secrets are fetched just-in-time for one child process tree. |
| G2 | Login shells do not source personal or service secrets. |
| G3 | Shared hosts cannot accidentally use user-owned personal profiles. |
| G4 | Tool state is isolated by profile to avoid account confusion. |
| G5 | Missing, empty, or conflicting secrets fail loudly. |
| G6 | v1 stays small enough to audit and maintain. |

## 3. Non-Goals

| ID | Non-Goal | Rationale |
|---|---|---|
| NG1 | Defend against root/sudo on the same host | A CLI wrapper cannot hide fetched secrets from a privileged local operator. Use host/account isolation for that. |
| NG2 | Replace 1Password, GCP Secret Manager, or CLI-native auth | credctl is an activation layer, not a secret store. |
| NG3 | Automate secret rotation | Rotation belongs to the backend. credctl should pick up new values on next exec. |
| NG4 | Provide team policy management | Each operator/repo owns its catalog. |
| NG5 | Support Windows/WSL in v1 | Only macOS and Linux are in scope. |

## 4. Threat Model

| Threat | v1 stance |
|---|---|
| Accidental exposure to all shells/subprocesses | MUST prevent. |
| Persistent `.env` or generated secret files under `$HOME` | MUST prevent. |
| Cross-profile account confusion | MUST prevent with explicit profile names and per-profile state dirs. |
| Secret rotation requiring local file edits | MUST prevent for backend-fetched secrets. |
| Teammate accidentally using Vish's creds on senna | MUST prevent by refusing user-owned profiles on shared hosts. |
| Teammate with sudo/root intentionally inspecting live processes | Explicitly not solved by v1. |
| Strong teammate isolation on shared infra | Requires per-user VMs, non-shared sudo, or a remote broker that never releases raw personal secrets to senna. |

## 5. Hosts and Profiles

Profiles are declared in a catalog. `credctl` never infers a profile from cwd, hostname, git remote, or shell state.

| Profile | Owner | Host policy | Purpose |
|---|---|---|---|
| `personal` | `user` | laptop only | Personal interactive tools. |
| `apex` | `user` | laptop only by default | User-owned Apex interactive tools. |
| `paperclip-senna` | `service` | senna only | Background service credentials for paperclip on senna. |
| `senna-apex-runtime` | `service` | senna only | Shared-host runtime tools that must not imply Vish-owned credentials. |

Every profile MUST declare at least one allowed host. Shared hosts MUST deny profiles with `owner = "user"` unless the catalog explicitly allows that host and the operator accepts the risk.

## 6. Commands

| Command | v1? | Semantics |
|---|---:|---|
| `credctl exec <profile> -- <cmd> [args...]` | yes | Resolve profile, fetch declared env secrets, build a minimal env, set state-dir vars, then `exec` the command. |
| `credctl preflight <profile>` | yes | Validate host policy, backend availability, secret resolution, empty values, state dirs, and tool-mode conflicts. Never print secret values. |
| `credctl list` | yes | Print available profiles. |
| `credctl which <secret> --profile <profile>` | yes | Print backend reference for one secret without resolving the value. |
| `credctl shell <profile>` | deferred | Useful but easy to misuse because it creates an ambient profile subshell. |
| `credctl materialize` | deferred | Writes secrets to a runtime file; only add if direct `exec` cannot support a required runtime. |
| `credctl doctor` | deferred | Aggregated diagnostics can wait until v1 behavior is stable. |

## 7. Environment Contract

The child environment is constructed from:

1. A strict inherited safelist: `PATH`, `HOME`, `USER`, `LOGNAME`, `SHELL`, `TERM`, `LANG`, `LC_*`, `TZ`, `TMPDIR`, `XDG_RUNTIME_DIR`.
2. Profile-declared env secrets.
3. Profile-declared tool state env vars.
4. `CREDCTL_PROFILE=<profile>`.

Credential-like variables from the parent that are not declared by the profile MUST be removed.

Default deny patterns include: `*_TOKEN`, `*_SECRET`, `*_KEY`, `*_PASSWORD`, `ANTHROPIC_API_KEY`, `OPENAI_API_KEY`, `GH_TOKEN`, `GITHUB_TOKEN`, `GOOGLE_APPLICATION_CREDENTIALS`, `AWS_ACCESS_KEY_ID`, `AWS_SECRET_ACCESS_KEY`.

## 8. Secret Backends

| Backend | Scope | v1 use |
|---|---|---|
| `op` | laptop/user | Personal and user-owned work secrets through 1Password CLI (`op read`). |
| `gcp-sm` | service/shared host | Service-scoped secrets only, fetched through `gcloud secrets versions access`. |

Senna MUST NOT use a backend or service account that can read user-owned personal secrets.

## 9. Catalog

Catalog path defaults to `$XDG_CONFIG_HOME/credctl/catalog.toml`, falling back to `~/.config/credctl/catalog.toml`.

TOML is the v1 format because it is small, typed enough for this use, and easy to generate from home-manager.

Example:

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

## 10. Go Project Practices

Ported from the modern-python posture into Go:

| Python practice | Go equivalent |
|---|---|
| `uv.lock` committed | `go.mod` and `go.sum` committed; avoid dependencies when stdlib is enough. |
| `ruff format/check` | `gofmt`, `go vet`, focused static analysis. |
| `ty check` | Compile-time types plus table-driven tests at package boundaries. |
| `pytest` with coverage | `go test ./...` with meaningful unit tests for catalog, env construction, and CLI errors. |
| `prek`/pre-commit security hooks | pre-commit with `gofmt`, `go test`, `detect-secrets`, `actionlint`, `zizmor`; CI runs secret scanning too. | <!-- pragma: allowlist secret -->
| Minimum package age | Dependabot updates are grouped and reviewed; new third-party dependencies must be at least 14 days old before adoption. |

## 11. Success Criteria

| ID | Criterion | Verification |
|---|---|---|
| S1 | A profile blocked by host policy cannot run. | `credctl exec personal -- env` on disallowed host exits non-zero. |
| S2 | Parent credential env is filtered unless declared. | Test with parent `OPENAI_API_KEY=bad` and profile without that secret. |
| S3 | Declared secret values are injected only into child env. | Backend fake returns value; child sees it; parent remains unchanged. |
| S4 | Empty backend value is failure. | Fake backend returns empty string; `exec`/`preflight` fail. |
| S5 | `which` shows source refs only, never values. | Unit test output. |
| S6 | Repo checks pass. | `go test ./...`, `pre-commit run --all-files`, CI. |

## 12. Deferred

- Runtime env-file materialization.
- Interactive profile subshell.
- Local encrypted-file backend.
- Automatic auth refresh.
- Multi-user/team administration.
- Windows/WSL.
