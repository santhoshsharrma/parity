<div align="center">

# parity

**Pre-flight check for your local dev environment.**
Catch the missing `.env` key, the dead container, the port collision, and the unapplied migration *before* they cost you twenty minutes.

[![CI](https://github.com/santhoshsharrma/parity/actions/workflows/ci.yml/badge.svg)](https://github.com/santhoshsharrma/parity/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/santhoshsharrma/parity)](https://github.com/santhoshsharrma/parity/releases)
[![VS Code Marketplace](https://img.shields.io/visual-studio-marketplace/v/santhoshsharrma.parity-vscode?label=VS%20Code%20Marketplace)](https://marketplace.visualstudio.com/items?itemName=santhoshsharrma.parity-vscode)
[![License: MIT](https://img.shields.io/badge/license-MIT-blue.svg)](LICENSE)
![Go](https://img.shields.io/badge/built%20with-Go-00ADD8?logo=go&logoColor=white)
![Platforms](https://img.shields.io/badge/platforms-linux%20%7C%20macOS%20%7C%20windows-lightgrey)

[Install](#install) · [Quick start](#quick-start) · [What it checks](#what-it-checks) · [VS Code](#vs-code-extension) · [CI usage](#use-it-in-ci) · [Contributing](#contributing)

<br><br>
<img src="assets/demo.gif" alt="parity demo" width="900">

</div>

---

## The problem

You `git pull` the latest `main`, start the server, and it falls over:

- a teammate added `REDIS_URL` to `.env.example` and your `.env` doesn't have it
- the Postgres container from yesterday is stopped
- something else is already bound to port `8080`
- there's a new `migrations/002_add_sessions.sql` you never applied

Each one is trivial. Finding them one crash at a time is not.

**`parity` checks all four in a single pass, in milliseconds, and fixes the safe ones for you.**

```text
$ parity check
  [error]   env       .env: missing key REDIS_URL (defined in .env.example) [fixable]
  [warning] env       .env:4 STRIPE_API_KEY looks like a placeholder value
  [error]   docker    compose.yaml: service "db" is not running [fixable]
  [error]   migration migrations/002_add_sessions.sql has not been applied [fixable]

3 errors, 1 warning (42ms)
Run `parity fix` to resolve 3 fixable issues.
```

## Why parity

- **One static binary.** No daemon, no runtime, no dependencies. Drop it on your `PATH`.
- **Zero config.** It reads the conventions you already follow: `.env.example`, Compose files, `migrations/*.sql`. No new manifest to keep in sync.
- **Only runs what's relevant.** No Compose file, no Docker check. No migrations directory, no migration check.
- **Safe by design.** `check` is strictly read-only. `fix` never overwrites a value or deletes a container or volume.
- **Built for humans and machines.** Readable terminal output, `--json` for tooling, and meaningful exit codes for CI.
- **Fits where you work.** CLI, git hook, CI step, and a VS Code extension.

## Install

### Go

```bash
go install github.com/santhoshsharrma/parity/cmd/parity@latest
```

### Prebuilt binaries

Grab the archive for your platform from the [Releases page](https://github.com/santhoshsharrma/parity/releases) and put `parity` on your `PATH`.

| OS | amd64 | arm64 |
| :--- | :---: | :---: |
| Linux | ✅ | ✅ |
| macOS | ✅ | ✅ |
| Windows | ✅ | ✅ |

Every release ships a `checksums.txt`. To verify a download:

```bash
sha256sum -c checksums.txt --ignore-missing
```

### From source

```bash
git clone https://github.com/santhoshsharrma/parity.git
cd parity
go build -o parity ./cmd/parity
```

## Quick start

```bash
# 1. See what's wrong
parity check

# 2. Fix everything that's safe to fix
parity fix

# 3. (Optional) never think about it again: check after every git pull/merge
parity init --hook
```

## What it checks

`parity` inspects the project directory and runs only the checkers relevant to the files it finds.

| Checker | Looks for | Detects | `parity fix` |
| :--- | :--- | :--- | :--- |
| `env` | `.env` and `.env.example` | Missing keys, placeholder secrets, basic type mismatches | Appends missing keys to `.env` without modifying existing lines or overwriting values |
| `port` | App port vars (`PORT`, `APP_PORT`, `API_PORT`, `WEB_PORT`, etc.) | Local TCP port collisions | none (you decide what to stop) |
| `docker` | `compose.yaml` / `docker-compose.yml` | Stopped or missing containers, stale image tags, host port conflicts | Runs `docker compose up -d <service>` |
| `migration` | `migrations/*.sql` + a Postgres DSN | Unapplied `.sql` files, checked against `schema_migrations`, Flyway, or Goose history tables | Executes pending `.sql` files inside a transaction |

### Severity

- `error` means your environment has drifted and something will likely break.
- `warning` means worth a look, but not blocking (for example, a value that looks like a placeholder).
- `[fixable]` means `parity fix` can resolve it safely.

## Usage

```bash
# Check the current directory
parity check

# Check a specific project directory
parity check -d ./path/to/repo

# Machine-readable output for scripts, CI, or editors
parity check --json

# Apply all safe auto-fixes
parity fix

# Apply a single fix by issue ID
parity fix --id env.missing.REDIS_URL

# Run `parity check` automatically after every `git pull` or `git merge`
parity init --hook
```

### Git hook

`parity init --hook` appends an **idempotent** check block to `.git/hooks/post-merge`. Run it twice and nothing is duplicated, and your existing hook logic is left untouched.

### Exit codes

| Code | Meaning |
| :---: | :--- |
| `0` | No drift errors (warnings may still be reported) |
| `1` | One or more drift errors detected |
| `2` | Invalid arguments or internal checker failure |

## Use it in CI

Because of the exit codes, `parity` drops straight into a pipeline. For example, to fail a job when the repo's `.env.example` and migrations are out of step with a test environment:

```yaml
# .github/workflows/parity.yml
name: parity
on: [pull_request]

jobs:
  drift-check:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
      - uses: actions/setup-go@v5
        with:
          go-version: stable
      - run: go install github.com/santhoshsharrma/parity/cmd/parity@latest
      - run: parity check --json
```

## VS Code extension

A thin sidebar extension wraps the `parity` binary and brings drift detection into your editor:

- Live **Explorer sidebar** listing every issue
- **Status bar badge** with the current error/warning count
- **Debounced file watchers** on `.env*`, Compose files, and `migrations/*.sql`
- **Click-to-jump** to the exact `.env` line
- **One-click inline fixes**

**Install**

1. Make sure `parity` is on your `PATH` (or set `parity.binaryPath` in VS Code settings).
2. Install **Parity** from the [Visual Studio Code Marketplace](https://marketplace.visualstudio.com/items?itemName=santhoshsharrma.parity-vscode), or via the CLI:

```bash
code --install-extension santhoshsharrma.parity-vscode
```

## Design boundaries

`parity` is deliberately small. These are features, not gaps.

- **Non-destructive by default.** `parity check` is strictly read-only. `parity fix` never overwrites existing `.env` values and never deletes containers or volumes.
- **Zero config.** It relies on standard conventions rather than introducing another manifest format.
- **Not a replacement for your stack.** It does not wrap Docker Compose, manage secrets, or replace dedicated migration tools. It tells you when your local state has drifted from them.

## FAQ

**Will `parity fix` touch my secrets?**
No. It only *appends* keys that are missing from `.env`. Existing lines and values are never modified or overwritten.

**Does it replace Flyway, Goose, or my migration tool?**
No. It reads their history tables to tell you what hasn't been applied, and can run pending `.sql` files in a transaction. Your migration tool stays the source of truth.

**Does it need a config file?**
No. Run it in a repo that follows normal conventions and it works.

**Does it send anything over the network?**
`parity` is a local tool. It talks to your local Docker daemon, local ports, and the Postgres DSN you've configured for your own project.

## Contributing

Issues and pull requests are welcome, whether it's a bug, a new checker idea, or a convention `parity` doesn't understand yet.

```bash
git clone https://github.com/santhoshsharrma/parity.git
cd parity
go vet ./...
go test -race ./...
```

Please make sure both commands pass before opening a PR. For larger changes (a new checker, say), open an issue first so we can talk through the design.

## License

[MIT](LICENSE) © [Santhosh Sharma](https://github.com/santhoshsharrma)

<div align="center">

If `parity` saved you a debugging session, consider giving it a ⭐. It helps other developers find it.

</div>
