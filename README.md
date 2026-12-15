# parity

[![CI](https://github.com/santhoshsharrma/parity/actions/workflows/ci.yml/badge.svg)](https://github.com/santhoshsharrma/parity/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/santhoshsharrma/parity)](https://github.com/santhoshsharrma/parity/releases)

**Local-first pre-flight check for `.env`, Docker Compose, host ports, and SQL migrations.**

`parity` is a single static Go binary with zero runtime dependencies. Run it after `git pull`, before starting your dev server, or in CI to catch environment drift before debugging phantom errors.

## What It Checks

| Checker | Detects | Auto-Fix (`parity fix`) |
| :--- | :--- | :--- |
| **`env`** | Missing `.env` keys from `.env.example`, placeholder secrets, basic type mismatches | Safely appends missing keys without modifying existing lines or leaking secrets |
| **`port`** | Local TCP port collisions on `PORT`, `APP_PORT`, `API_PORT`, `WEB_PORT`, etc. | — |
| **`docker`** | Missing/stopped Compose containers, stale image tags, host port conflicts | Runs `docker compose up -d <service>` |
| **`migration`** | Unapplied `.sql` files vs `schema_migrations`, Flyway, or Goose history tables | Executes pending `.sql` files transactionally in Postgres |

## Installation

### Go Install
```bash
go install github.com/santhoshsharrma/parity/cmd/parity@latest
```

### Prebuilt Binaries
Download the archive for your OS/architecture (Linux, macOS, Windows — `amd64`/`arm64`) from the [Releases page](https://github.com/santhoshsharrma/parity/releases).

### VS Code Extension
Download `parity-vscode-0.1.0.vsix` from the [Releases page](https://github.com/santhoshsharrma/parity/releases) and install it:
```bash
code --install-extension parity-vscode-0.1.0.vsix
```

## Usage

```bash
# Check current project directory
parity check

# Output machine-readable JSON (for CI or editor integrations)
parity check --json

# Auto-fix all fixable drift (or target a single issue ID)
parity fix
parity fix --id env.missing.REDIS_URL

# Automatically run parity check after every git pull / git merge
parity init --hook
```

## Exit Codes

* `0` — Environment is in parity (warnings may be present)
* `1` — Drift errors detected
* `2` — Invalid flags or internal checker failure
