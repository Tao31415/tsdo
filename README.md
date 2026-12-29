# tsdo

Local-first todo list with a CLI, terminal UI and embedded web UI. Each device
keeps an append-only operation log. The released v0.1.4 syncs over Tailscale.
The current development build runs locally while device pairing is in progress.

[中文](docs/README.zh-CN.md) · [Architecture](docs/architecture.md) · [Protocol](docs/protocol.md) · [Changelog](CHANGELOG.md)

## Working tree · T02

The development build runs offline on this machine. Before switching, stop
the old daemon with its original binary. Use a separate loopback port for
each state directory. The new daemon keeps your operation log, node ID and
old `tsnet/` directory. It never opens the old login data. Both build tags
now use the same local mode. The release instructions below cover v0.1.4.

```sh
go build -o tsdo .
./tsdo add "Buy milk"
./tsdo devices          # inspect without joining or creating anything
./tsdo devices create   # this device becomes the sole administrator
./tsdo status
./tsdo devices end      # confirm with y, or press Enter to cancel
```

Press `v` in the TUI or select **Add device** on the Web. In the TUI use
`c` to create, `e` then `y` to end, `n` to cancel and `r` to refresh. Ending
keeps all local edits. Use a separate directory to join another existing
group in the future. **Joining, discovery and device sync are unavailable**
in this build. There is no `login` command or tailnet listener.

Keep `group.json` and `group/replica.key` private and together. If either
is damaged, local edits still work. Keep the directory and use a compatible
version to check the records before retrying. Do not delete either file to
reset the group. `uninstall --keep-data` only stops the service.
`uninstall --yes` cannot end a group or bypass state and shutdown checks.

## Released v0.1.4

### Features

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
- Bilingual (English / 中文) CLI, TUI and web UI. Language follows the system
  locale (`LANG`/`LC_*`) or can be forced with `--lang` / `TSDO_LANG`; the web
  UI detects `navigator.language` and offers an in-app switch. Timestamps are
  stored in UTC and rendered in each device's local timezone.

### Install

```sh
curl -fsSL https://raw.githubusercontent.com/Tao31415/tsdo/main/install.sh | sh
```

Installs to `$HOME/.local/bin`. Overrides: `TSDO_INSTALL_DIR` (target dir),
`TSDO_VERSION=vX.Y.Z` (pin a release), `TSDO_UPDATE_REPO=owner/repo` (fork),
and `install.sh --lite` for the smaller build. Downloads are verified with
`checksums.txt` when available.

To build the development version from source, see [T02](#working-tree--t02).

### Quick start

```sh
tsdo login                 # full build: open the printed URL
tsdo add "Buy milk" -p 1 --due 2026-12-20
tsdo ls                    # open todos
tsdo done <id>             # use -u to undo
tsdo                       # TUI (alias: tsdo tui)
tsdo web                   # print/open the web UI
```

On the second device, join the same tailnet with `tsdo login` (full) or
the system Tailscale client (lite), then run `tsdo`. Sync runs every 5 seconds
by default. Large histories can take several cycles. No separate tsdo account
is required.

### Commands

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
`--sync-interval`, `--lang`, `-v/--verbose`.

TUI keys: `j/k` move, `space` done, `a` add todo, `A` add list, `e` edit,
`d` delete, `0`–`3` priority, `h/l` switch list, `/` filter, `n` machines,
`ctrl+r` sync, `q` quit. The TUI language is chosen at startup via `--lang` /
`TSDO_LANG`; the web UI has an in-app 中/EN switch.

### Configuration

Environment variables (CLI flags take precedence):

| Variable | Default | Purpose |
| --- | --- | --- |
| `TSDO_STATE_DIR` | `<user config dir>/tsdo` | state, op log, tsnet keys |
| `TSDO_LOCAL_PORT` | `8420` | loopback API port |
| `TSDO_SYNC_PORT` | `8421` | tailnet sync port |
| `TSDO_SYNC_INTERVAL` | `5s` | anti-entropy interval |
| `TSDO_HOSTNAME` | `tsdo-<machine>` | tailnet hostname |
| `TSDO_LANG` | — | output language `en`/`zh` (else detected from `LANG`/`LC_*`); `--lang` overrides |
| `TSDO_UPDATE_REPO` | build-time `Repo` | repo used by `update` / `install.sh` |
| `TS_AUTHKEY` | — | optional auth key for the full build |

For machines sharing a host (e.g. WSL mirrored networking), override peer
discovery with `TSDO_PEER_PREFIX`, `TSDO_PEER_HOST`, `TSDO_PEER_PORT` and
`TSDO_SYNC_BIND`.

### How sync works

Each mutation appends an op (`node:seq`, HLC, target, fields). Peers pull
vector-clock diffs and push missing ops; local changes also push immediately.
Fields merge by HLC, so concurrent edits converge. Details: [Protocol](docs/protocol.md).

#### First sync on a new device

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

### Date & time

- `--due` accepts `YYYY-MM-DD` (treated as **midnight UTC**) or any RFC3339
  timestamp (e.g. `2026-12-20T09:30:00+08:00`). Values are normalized and
  **stored as UTC** RFC3339, so every device holds the same absolute instant.
- Timestamps (`due`, `created_at`) are rendered in the **viewer's local
  timezone**: the web UI uses the browser timezone, CLI/TUI use the host
  timezone. The `Inbox` list name stays canonical in storage and is only
  translated for display (`收件箱` in Chinese).
- Locale and timezone are presentation-only and never stored in the replicated
  op log, so different device languages/timezones cannot cause sync conflicts.

## Development

After a restart, reopen the TUI or run `tsdo web` again. Local HTTP scripts
must use the [instance prefix](docs/protocol.md#local-instance-binding)
for all writes and group requests. See the [architecture](docs/architecture.md),
[protocol](docs/protocol.md) and [Tailcat design](docs/tailcat.md).

```sh
make check          # fmt + vet + tests + both builds
make test
make release-local  # cross-build 6 assets + checksums into dist/
```

CI runs on push/PR; tag push builds and publishes a release (configurable via
workflow dispatch).

## License

MIT — see [LICENSE](LICENSE).
