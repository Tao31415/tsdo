# tsdo

Local-first todo list that syncs across your devices over Tailscale. One Go
binary, no central server: each device keeps an append-only operation log and
replicates it to peers on your tailnet.

[中文](docs/README.zh-CN.md) · [Architecture](docs/architecture.md) · [Protocol](docs/protocol.md) · [Changelog](CHANGELOG.md)

## Features

- CLI, Bubble Tea TUI and embedded web UI. A background **server** owns state;
  UIs attach to its local API.
- Offline-first: changes merge automatically; deletes are tombstones and can
  be restored.
- Append-only op log with HLC field-level last-writer-wins and vector-clock
  anti-entropy — no conflict dialogs.
- **full** variant embeds a `tsnet` node (no system Tailscale needed);
  **lite** uses an installed `tailscaled` and is much smaller.
- Every op records the producing machine's Tailscale IP, hostname, account,
  platform and local user. TUI (`n`) and web UI show known machines, each
  todo's last writer and peer RTT.

## Install

```sh
curl -fsSL https://raw.githubusercontent.com/Tao31415/tsdo/main/install.sh | sh
```

Installs to `$HOME/.local/bin`. Overrides: `TSDO_INSTALL_DIR` (target dir),
`TSDO_VERSION=vX.Y.Z` (pin a release), `TSDO_UPDATE_REPO=owner/repo` (fork),
and `install.sh --lite` for the smaller build. Downloads are verified with
`checksums.txt` when available.

From source (Go 1.27+):

```sh
go build -o tsdo .                  # full
go build -tags lite -o tsdo-lite .  # lite
```

## Quick start

```sh
tsdo login                 # full build: open the printed URL
tsdo add "Buy milk" -p 1 --due 2026-12-20
tsdo ls                    # open todos
tsdo done <id>             # use -u to undo
tsdo                       # TUI (alias: tsdo tui)
tsdo web                   # print/open the web UI
```

On a second device in the same tailnet, run `tsdo`; todos appear within one
5-second sync cycle. No cloud account and no extra setup.

## Commands

| Command | Description |
| --- | --- |
| `tsdo` / `tsdo tui` | interactive TUI with live updates |
| `add`, `ls`, `done`, `edit`, `rm`, `restore` | todo CRUD (`done -u` undoes) |
| `list {ls,create,rename,rm}` | manage lists |
| `login`, `status`, `sync` | tailnet login, peer status, force a sync |
| `web` | open the web UI (`--no-open` prints the URL) |
| `server` | run the state-owning server in the foreground |
| `doctor` | validate the local op log (read-only) |
| `version`, `info` | build info; local config and paths |
| `stop`, `update`, `uninstall` | daemon and lifecycle management |

Global flags: `--state-dir`, `--hostname`, `--local-port`, `--sync-port`,
`--sync-interval`, `-v/--verbose`.

## Configuration

Environment variables (CLI flags take precedence):

| Variable | Default | Purpose |
| --- | --- | --- |
| `TSDO_STATE_DIR` | `<user config dir>/tsdo` | state, op log, tsnet keys |
| `TSDO_LOCAL_PORT` | `8420` | loopback API port |
| `TSDO_SYNC_PORT` | `8421` | tailnet sync port |
| `TSDO_SYNC_INTERVAL` | `5s` | anti-entropy interval |
| `TSDO_HOSTNAME` | `tsdo-<machine>` | tailnet hostname |
| `TSDO_UPDATE_REPO` | build-time `Repo` | repo used by `update` / `install.sh` |
| `TS_AUTHKEY` | — | optional auth key for the full build |

For machines sharing a host (e.g. WSL mirrored networking), override peer
discovery with `TSDO_PEER_PREFIX`, `TSDO_PEER_HOST`, `TSDO_PEER_PORT` and
`TSDO_SYNC_BIND`.

## How sync works

Each mutation appends an op (`node:seq`, HLC, target, fields). Peers pull
vector-clock diffs and push missing ops; local changes also push immediately.
Fields merge by HLC, so concurrent edits converge. Details: [Protocol](docs/protocol.md).

### First sync on a new device

A fresh device has an empty op log and pulls all history from peers. Before
adding one, check:

- **Hostname prefix** — discovery only accepts tailnet hostnames starting with
  `tsdo-` (the default `tsdo-<machine>` qualifies). If you set `TSDO_HOSTNAME`
  to something else (`tao`, `mac`, ...), set the same `TSDO_PEER_PREFIX` on
  **every** node; otherwise they will not see each other.
- **At least one reachable peer** — history is replicated in every node's op
  log, so one online node is enough. All nodes must share the sync port
  (default `8421`); for two instances in one network namespace use
  `TSDO_PEER_HOST` / `TSDO_PEER_PORT` / `TSDO_SYNC_BIND`. Pulls are capped at
  500 ops per 5s round, so a large history converges over several rounds.
- **Reasonably accurate clocks** — ops whose HLC is more than 5 minutes ahead
  of the receiving machine are rejected with a warning. Keep device clocks
  in sync (NTP).

## Development

```sh
make check          # fmt + vet + tests + both builds
make test
make release-local  # cross-build 6 assets + checksums into dist/
```

CI runs on push/PR; tag push builds and publishes a release (configurable via
workflow dispatch).

## License

MIT — see [LICENSE](LICENSE).
