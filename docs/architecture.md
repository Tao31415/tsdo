# Architecture

## Process model

```
                       local machine
  +--------------------------------------------------------------+
  |  UI processes (short-lived)                                  |
  |    CLI commands   TUI (bubbletea)   browser (embedded web)   |
  +---------------------------+----------------------------------+
                              | loopback HTTP API (127.0.0.1:8420)
                              v
  +--------------------------------------------------------------+
  |  server process (long-lived, auto-spawned)                   |
  |  core: HLC + op log + store + event hub                      |
  |  sync engine: peer discovery, push fanout, anti-entropy       |
  |  api: local mux (CRUD, SSE, status, shutdown)                 |
  |       tailnet mux (local mux + /sync/push|pull|range)         |
  +---------------------------+----------------------------------+
                              | Tailscale (tsnet or tailscaled)
                              v
                    other tsdo servers on the tailnet
```

The server is the single writer for its state directory. UIs never touch the
store directly; they call the loopback API, so any number of UIs can attach
concurrently. The CLI auto-spawns the server on first use and exits; `tsdo stop`
asks it to shut down via `POST /shutdown`.

## Packages

| Package | Responsibility |
| --- | --- |
| `cmd` | Cobra commands, config resolution, UI launching, ops commands |
| `internal/core` | State assembly: clocks, op application, vector clocks, events |
| `internal/opstore` | Append-only per-node op log, range scans, gap detection |
| `internal/store` | Materialized lists/todos with per-field LWW |
| `internal/clock` | Hybrid logical clock |
| `internal/model` | Op, Entity, HLC, vector clock types |
| `internal/events` | In-process pub/sub for SSE |
| `internal/sync` | Peer discovery, immediate push, periodic pull engine |
| `internal/api` | HTTP handlers, embedded web assets, SSE |
| `internal/apiclient` | Shared CLI/TUI HTTP client |
| `internal/i18n` | Locale detection and en/zh string tables; local date/time formatting (presentation-only, never replicated) |
| `internal/netx` | Transport abstraction: embedded tsnet vs system tailscaled |
| `internal/proc` | Detached server spawning and health checks |
| `internal/tui` | Bubble Tea terminal UI |
| `internal/update`, `internal/buildinfo` | Self-update and build metadata |
| `test` | End-to-end sync test over real HTTP handlers |

## Data flow

1. A CLI/TUI/web mutation hits the local API.
2. `core.Mutate` assigns the next per-node `seq` and an HLC timestamp, appends
   the op, applies it to the store and publishes an event (SSE listeners see it).
3. The engine's `OnLocalOp` hook pushes the op to every discovered peer.
4. Independently, a ticker runs anti-entropy: pull the peer's vector diff,
   apply missing ops, then push back ops the peer is missing (with gap refill).
5. Remote ops pass `core.ReceiveOps`: contiguous per-node sequences are applied
   and older/out-of-order ones are buffered until gaps are filled.

## Build variants

- **full** (`!lite`): `tsnet.Server` embedded in the process. First launch
  prints an auth URL; state lives under `<state-dir>/tsnet`. Larger binary.
- **lite** (`-tags lite`): `tailscale.com/client/local` talks to an existing
  `tailscaled`. Sync listener binds the machine's Tailscale IP. Smaller binary,
  but requires Tailscale installed and logged in.

Both variants share the same protocol, so they can peer with each other.

## State layout

```
<state-dir>/
  state.json        node ID and creation time
  ops/              append-only log, one file per node
  logs/server.log   detached server output
  tsnet/            embedded node state (full build only)
  start.lock        transient spawn coordination
```

## Security

The management API binds only to `127.0.0.1`; the sync endpoints are exposed
only on the Tailscale listener. Authorization currently relies on tailnet
membership (no per-user authentication) — a trusted tailnet is assumed.
