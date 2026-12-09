# tsdo

A local-first todo list that syncs between your devices over Tailscale.
`tsdo` is a single Go binary with a CLI, a terminal UI and a tiny web UI.
There is no central server: every device owns its append-only operation log and
replicates it directly to peers on your tailnet.

[中文文档](README.zh-CN.md) · [Architecture](docs/architecture.md) · [Sync protocol](docs/protocol.md) · [Changelog](CHANGELOG.md)

## Features

- Two processes, like opencode: a background **server** owns state and syncs;
  lightweight **UI** processes (CLI/TUI/web) attach to its local API.
- Local-first: works offline; changes merge when peers reconnect.
- Append-only op log + per-field last-writer-wins on hybrid logical clocks
  (HLC), with vector clocks for anti-entropy. No conflict dialogs.
- Two build variants:
  - **full** (default): embeds a `tsnet` node — no system Tailscale required;
    first run prints a login URL (or set `TS_AUTHKEY`).
  - **lite** (`-tags lite`): uses an installed, logged-in `tailscaled` via
    LocalAPI; much smaller binary.
- Web UI for quick testing, SSE live updates, and one-shot CLI commands for
  scripting.
- Every op records the producing machine's Tailscale IP, hostname, account,
  platform and local username. The TUI (`n`) and web UI list all known
  machines and show which machine last edited each todo, plus measured peer
  sync latency (`rtt_us` / `rtt_ms`).

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/Tao31415/tsdo/main/install.sh | sh
```

The script installs to `$HOME/.local/bin` (override with `TSDO_INSTALL_DIR`)
and verifies the download with `checksums.txt` when available.
Use `TSDO_UPDATE_REPO=owner/repo` to point at your own fork, and
`TSDO_VERSION=v1.2.3` to pin a version. `install.sh --lite` selects the
smaller system-Tailscale variant.

Or build from source (Go 1.27+):

```sh
go build -o tsdo .                 # full (embedded tsnet)
go build -tags lite -o tsdo-lite . # lite (system tailscaled)
```

## Quick start

```sh
tsdo login                 # full build: open the printed URL to join your tailnet
tsdo add "Buy milk" -p 1 --due 2026-12-20
tsdo ls                    # list open todos
tsdo done <id>             # mark done; `done -u <id>` undoes
tsdo                       # open the interactive TUI (same as `tsdo tui`)
tsdo web                   # print/open the web UI URL
tsdo status                # peers, sync state and login status
```

Run `tsdo` on a second device with the same tailnet; todos appear within one
sync interval (5s by default). No extra setup, no cloud account.

## Commands

| Command | Description |
| --- | --- |
| `tsdo` / `tsdo tui` | Interactive terminal UI (live updates) |
| `tsdo server` | Run the state-owning server in the foreground |
| `tsdo login` | Wait for tailnet login and print the auth URL |
| `tsdo add <title...>` | Add a todo (`-l/--list`, `-n/--notes`, `-p/--priority`, `-d/--due`) |
| `tsdo ls` | List todos (`-a` includes done, `-l` filters by list) |
| `tsdo done <id>` | Mark done (`-u` marks not done) |
| `tsdo edit <id>` | Edit title/notes/due/priority/list |
| `tsdo rm <id>` / `tsdo restore <id>` | Delete / restore a todo |
| `tsdo list {ls,create,rename,rm}` | Manage lists |
| `tsdo web` | Open the web UI (`--no-open` to just print the URL) |
| `tsdo status` | Node, tailnet and sync peer status |
| `tsdo sync` | Trigger an immediate sync cycle |
| `tsdo doctor` | Validate the local op log (read-only) |
| `tsdo version` | Version, commit, build date, Go version, transport |
| `tsdo info` | Local config, paths and node ID (no server needed) |
| `tsdo stop` | Gracefully stop the local server |
| `tsdo update` | Update to the latest release (`--check`, `--force`, `--version vX.Y.Z`) |
| `tsdo uninstall` | Stop the server and remove local data (`--yes`, `--keep-data`) |

Global flags: `--state-dir`, `--hostname`, `--local-port`, `--sync-port`,
`--sync-interval`, `-v/--verbose`.

## Configuration

Environment variables (CLI flags take precedence):

| Variable | Default | Meaning |
| --- | --- | --- |
| `TSDO_STATE_DIR` | `<user config dir>/tsdo` | State, op log and tsnet keys |
| `TSDO_LOCAL_PORT` | `8420` | Loopback API port |
| `TSDO_SYNC_PORT` | `8421` | Tailnet sync port |
| `TSDO_SYNC_INTERVAL` | `5s` | Anti-entropy interval |
| `TSDO_HOSTNAME` | `tsdo-<machine>` | Tailnet hostname |
| `TSDO_UPDATE_REPO` | build-time `Repo` | GitHub repo for `update`/`install.sh` |
| `TS_AUTHKEY` | — | Optional Tailscale auth key for the full build |
| `TSDO_BANNER` | shown | TUI startup banner; set to `0` to disable |

Advanced sync overrides (mainly for machines sharing a host, e.g. Windows +
WSL mirrored networking): `TSDO_PEER_PREFIX` (comma-separated allowed peer
hostnames instead of `tsdo-*`), `TSDO_PEER_HOST` (fixed peer host),
`TSDO_PEER_PORT` (fixed peer port), `TSDO_SYNC_BIND` (sync listen address
instead of the Tailscale IP).

## How sync works

Every mutation appends an op (`node:seq`, HLC, target, fields) to the local
log. Each device periodically pulls the peer's vector clock diff and pushes
its own missing ops; a local change also triggers an immediate push. Ops are
merged per-field by HLC, so concurrent edits converge to the same state.
Deleted items are tombstones and can be restored. See [docs/protocol.md](docs/protocol.md).

## Development

```sh
make check        # fmt check + vet + tests + both builds
make test         # go test ./...
make release-local # cross-build all six assets + checksums into dist/
```

`.github/workflows/ci.yml` runs checks on push/PR; `release.yml` builds the
linux-x86_64 / macos-arm64 / windows-x86_64 matrices in both variants and
creates a draft release on tag push (configurable via workflow dispatch).

## License

MIT — see [LICENSE](LICENSE).
