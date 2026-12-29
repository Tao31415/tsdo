# Architecture

T02 runs a single local service. Device pairing and network sync in the
[Tailcat design](tailcat.md) are still pending. The released v0.1.4 uses Tailscale.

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
  |  group: original replica proof + signed local roster         |
  |  api: Web, CRUD, SSE, group management, status, shutdown     |
  +--------------------------------------------------------------+
```

The server is the single writer for its state directory. UIs never touch the
store directly; they call the loopback API, so any number of UIs can attach
concurrently. The CLI auto-spawns the server on first use and exits; `tsdo stop`
asks the verified instance to shut down. Closing the listener alone does
not establish that the writer has released the state directory.

A foreground or detached writer holds an exclusive OS lock from before
opening the log until shutdown. A local client compares the per-start
ID from the locked file with the loopback instance response. Its requests
stay bound to that instance, including event stream reconnects. A stale
file without a held lock cannot establish ownership. This protects against
accidental port reuse. It provides no authentication against hostile local
processes and confers no device group privileges.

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
| `internal/group` | Serialized group creation, confirmation, signed records and public status |
| `internal/netx` | Local origin metadata and the engine’s transport interface |
| `internal/proc` | Detached server spawning and health checks |
| `internal/tui` | Bubble Tea terminal UI |
| `internal/update`, `internal/buildinfo` | Self-update and build metadata |
| `test` | End-to-end sync test over real HTTP handlers |

## Data flow

1. A CLI/TUI/web mutation hits the local API.
2. `core.Mutate` assigns the next per-node `seq` and an HLC timestamp, appends
   the op, applies it to the store and publishes an event (SSE listeners see it).
3. Group actions use a separate mutex and storage. Each successful action
   sends a `group` event so other local clients can refresh the roster.
   It consumes no operation sequence number.

## Replication engine in tests

The running daemon does not start this engine. The HTTP integration test
exercises the following existing behavior with two independent stores.

1. The engine's `OnLocalOp` hook pushes the op to every discovered peer.
2. At startup, on a timer or on demand, the engine pulls the peer's vector
   diff, applies missing ops and pushes back ops the peer lacks. It can
   [refill gaps in its own sequence](protocol.md#vector-clocks) from its local log.
3. [`core.ReceiveOps`](../internal/core/core.go#L268-L305) skips sequences already
   applied for each origin. It buffers ops that arrive ahead of a gap and
   applies them in order once the missing ops arrive.

## Build variants

Both build tags use local mode. The full and lite names remain for the
existing updater and packaging until T23. Neither contacts a system
daemon, initializes tsnet or opens a sync listener. Old network flags
cannot enable pairing or replication.

## State layout

```
<state-dir>/
  state.json        node ID and creation time
  ops/              append-only log, one file per node
  logs/server.log   detached server output
  tsnet/            legacy state left untouched during startup and edits
  group.json        signed roster, active membership or signed end record
  group/replica.key private proof for this original replica
  start.lock        transient spawn coordination
  server.lock       per-start routing ID and lifetime OS lock
  remove.lock/      transient exclusion during directory removal
```

## Group records and permissions

Only explicit creation writes group state. The daemon generates an Ed25519
proof key and a separate member key, signs the initial version 1 roster
and binds it to this replica's operation origin. The public status contains
the group ID, version, role and public member identifiers. The operation
origin, proof and local routing ID each have distinct purposes. None of
them alone grants authority.

The [record reader](../internal/group/record.go) verifies the format,
origin, signature and local keys before exposing membership. The first
save installs the proof before publishing the roster. Later changes replace
only the roster file. A partial pair, a symlink or an unknown record blocks
group actions and deletion. A recognized end record retains the proof and
drops the former member's signing seed. A new group gets a fresh ID and
member key. Losing both records is indistinguishable from an old standalone
directory. Full directory cloning and rollback are unsupported.

The [loopback router](../internal/api/api.go#L51-L75) applies
[instance binding](protocol.md#local-instance-binding). The separate
[replication router](../internal/api/api.go#L79-L85) exposes only the
three sync handlers in tests. It has no production listener or membership
authorization yet.
