# Parity

Local-first pre-flight check for `.env`, Docker Compose, host ports, and SQL migrations inside VS Code.

## Features

* **Live Drift Sidebar:** Automatically checks `.env*`, `compose.yaml` / `docker-compose.yml`, and `migrations/*.sql` on file save.
* **One-Click Auto-Fixes:** Appends missing `.env` keys safely, starts stopped Compose services, and runs pending Postgres migrations directly from the Explorer **Parity** panel.
* **Click-to-Jump:** Clicking any warning or error jumps directly to the offending file and line number.
* **Status Bar Indicator:** Displays live error and warning counts in the bottom-left status bar.

## Prerequisite: Install the `parity` CLI

This extension wraps the standalone `parity` binary. Install it via Go or download a prebuilt binary from [GitHub Releases](https://github.com/santhoshsharrma/parity/releases):

```bash
go install github.com/santhoshsharrma/parity/cmd/parity@latest
```

Ensure `parity` is on your `PATH`, or set `parity.binaryPath` in VS Code Settings.

## Extension Settings

* `parity.binaryPath`: Path to the compiled `parity` CLI binary (defaults to `"parity"`).
