# parity

**Local-first pre-flight check for `.env`, Docker Compose, host ports, and SQL migrations.**

`parity` is a single static binary with zero runtime dependencies. Run it after `git pull`, before starting your dev server, or inside CI to catch environment drift before debugging phantom errors.

## What It Checks

| Checker | Detects | Auto-Fix (`parity fix`) |
| :--- | :--- | :--- |
| **`env`** | Missing `.env` keys from `.env.example`, dummy placeholder secrets, basic type mismatches | Appends missing keys safely without modifying existing lines or leaking secrets |
| **`port`** | TCP port collisions on `PORT`, `APP_PORT`, `API_PORT`, `WEB_PORT`, etc. | — |
| **`docker`** | Missing/stopped Compose containers, stale image tags, host port conflicts | Runs `docker compose up -d <service>` |
| **`migration`** | Unapplied `.sql` files vs `schema_migrations`, Flyway, or Goose history tables | Executes pending `.sql` files transactionally inside Postgres |

## Quickstart

    # Build from source
    go build -o parity ./cmd/parity

    # Check current directory
    parity check

    # Output machine-readable JSON (for CI or editor integrations)
    parity check --json

    # Auto-fix all fixable drift (or target a single issue ID)
    parity fix
    parity fix --id env.missing.REDIS_URL

    # Automatically run `parity check` after every `git pull` / `git merge`
    parity init --hook

## Exit Codes

* `0` — Environment is in parity (warnings may be present)
* `1` — Drift errors detected
* `2` — Invalid flags or internal checker failure
