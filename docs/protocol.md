# Sync protocol

## Operation log

An op is the unit of replication:

```json
{
  "id": "a1b2c3d4:7",
  "node": "a1b2c3d4",
  "seq": 7,
  "hlc": {"wall": 1765270000000, "counter": 0, "node": "a1b2c3d4"},
  "kind": "todo.update",
  "target": "019b...",
  "fields": {"done": true},
  "ips": ["100.79.227.73"],
  "hostname": "ubuntu24",
  "account": "Tao31415@github",
  "platform": "linux",
  "username": "tao"
}
```

- `seq` is per-node and contiguous starting at 1; `id` is always `node:seq`.
- `hlc` orders writes: wall clock milliseconds, a counter for the same
  millisecond, then node ID as a tie-breaker. The HLC node must equal the op's
  origin node; ops whose wall clock is more than 5 minutes ahead of the
  receiving machine are rejected with a warning, so keep device clocks in sync.
- Logs are append-only. Deletes are ops too (`todo.delete` sets `deleted=true`),
  so history is never lost and `todo.restore` can reverse them.

## Origin metadata

Every op carries the identity of the machine that created it, so cross-machine
information travels with the data instead of being stored separately:

| Field | Source |
| --- | --- |
| `ips` | Tailscale IPs from the node's LocalAPI status |
| `hostname` | Tailscale hostname (falls back to the configured `--hostname`) |
| `account` | Tailscale login name (`UserProfile.LoginName` of the node's user) |
| `platform` | Tailscale node OS (`linux`, `windows`, `macOS`, …), else `runtime.GOOS` |
| `username` | Local OS user (`os/user.Current()`) |

The server stamps these on each local `Mutate` (`core.SetNodeInfo`), and
recipients store them verbatim in their own op log. `GET /nodes` aggregates the
latest origin per node plus a `targets` map (entity ID → last writer node) used
by the TUI and web UI. Older ops without these fields remain valid; all origin
fields are optional.

## Merge rule

Each entity field carries the HLC of its winning write. Applying an op sets a
field only when its HLC is greater than the field's current HLC. This is
per-field last-writer-wins: two devices editing different fields of the same
todo both win on their own field; simultaneous edits to the same field converge
on the larger HLC. Applying the same op set in any order yields the same state.

## Fields and dates

Todo fields: `title`, `notes`, `priority` (0–3), `done`, `deleted`, `list_id`,
`due`, `created_at`; list fields: `name`, `order`, `created_at`. All values are
plain JSON scalars merged by field-level LWW.

`due` and `created_at` are stored as canonical strings in **UTC**: a `YYYY-MM-DD`
due input means UTC midnight, and RFC3339 inputs are converted to UTC (`Z`).
This makes the stored value an absolute instant, identical on every device
regardless of its timezone. Localization is a display concern only: the web UI
formats timestamps with `Intl.DateTimeFormat` in the browser timezone, and
CLI/TUI use the host timezone (`time.Local`). Locale and timezone are never
written into `Op.Fields` or `Entity.Fields`, so they can never cause a merge
conflict. Lexicographic ordering of the fixed-width UTC strings is also
chronological order.

## Vector clocks

`vector[node] = highest contiguous seq applied from node`. A vector diff tells
a peer exactly which ops it is missing. Ops arriving out of order are buffered;
when the missing sequence arrives, the buffer is drained in order. Gaps are
also reported back to the sender, which refills them with `/sync/range`.

## HTTP endpoints

All endpoints use POST with a JSON body. The tailnet mux exposes:

| Endpoint | Request | Response |
| --- | --- | --- |
| `/sync/pull` | `{node, vector}` | `{node, vector, ops, truncated}` |
| `/sync/push` | `{node, ops[]}` | `{node, vector, applied, gaps}` |
| `/sync/range` | `{node, from, to}` | `{node, vector, ops[]}` |

The local mux exposes CRUD (`/lists`, `/todos`), `GET /events` (SSE: initial
snapshot then `op` events, 25s keepalive), `GET /health`,
`GET /nodes` (origin metadata / cross-machine info), `GET /sync/status` (each peer includes `rtt_us` / `rtt_ms` measured on the
last successful pull), `POST /sync/now` and `POST /shutdown`.

## Sync cycle

- **Immediate push**: after every local mutation, the engine fans the op out
  to all peers discovered via `netx.Net.Peers`, trying DNS name then each IP.
- **Anti-entropy**: every interval (default 5s, plus `POST /sync/now`), for
  each peer: `/sync/pull` with our vector → apply returned ops → compute ops
  the peer lacks from its returned vector → `/sync/push` in batches of up to
  500, refilling any reported gaps. Failures per peer are recorded and shown
  in `tsdo status`.

A successful contact marks a peer online if it happened within three sync
intervals.

## Peer discovery

The full build reads peers from the embedded node's LocalAPI; the lite build
reads it from system `tailscaled`. Both filter for hostnames starting with
`tsdo-` (`netx.HostnamePrefix`), so unrelated tailnet devices are ignored.
Set `TSDO_PEER_PREFIX` (a comma-separated list of allowed prefixes) on all
nodes when hostnames use a different convention, or they will not find each
other.

Every tsdo node uses the same configured sync port (default 8421). A new node
starts with an empty log and pulls history from peers, so at least one peer
must be online and reachable. When two instances share a network namespace,
override the dial target with `TSDO_PEER_HOST` / `TSDO_PEER_PORT` and the
listener with `TSDO_SYNC_BIND`. Pulls are capped at 500 ops per round; with the
default 5s interval, a large history converges over several rounds.
