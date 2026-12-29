# Sync protocol

The working tree serves only loopback HTTP (T02). The replication algorithm
below is exercised by local integration tests. See the approved
[Tailcat design](tailcat.md) for future network authorization.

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
  "ips": ["192.0.2.1"],
  "hostname": "device-a",
  "account": "test@example.invalid",
  "platform": "linux",
  "username": "user-a"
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

The example above represents a legacy op. Upgrades preserve the historical
`ips`, `account`, `hostname`, `platform` and `username` values. New offline ops
carry the configured hostname, host platform and local username. They have
no login account or tunnel IP. `GET /nodes` aggregates the latest origin per
node and a `targets` map from entity ID to last writer. Operations never
contain group membership or connection credentials.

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

`vector[node]` records the highest contiguous sequence applied from that
origin. This assumes each origin has one writer. Two copies of a state
directory can produce different ops with the same ID and identical vectors.

The [receiver](../internal/core/core.go#L268-L305) skips sequences it has
already applied and buffers up to [10,000 ops per origin](../internal/core/core.go#L21)
in memory. In the [out-of-order delivery test](../internal/core/core_test.go#L46-L87),
op 3 arrives first and the receiver reports `gaps[node] = [1, 3]`. This
inclusive range includes op 3, which is already in the buffer. Op 1 applies
on arrival. When op 2 arrives, the receiver applies both 2 and 3, so the
push response reports `applied: 2`. It omits `gaps` when no gaps remain.

For a gap in its own sequence, the sender [reads its local log and pushes
the range again](../internal/sync/engine.go#L199-L213). Other origins can
catch up on later vector exchanges. The engine serves `/sync/range` but
does not call it for this refill.

## HTTP endpoints

The three [replication endpoints](../internal/sync/handler.go#L10-L60) accept
JSON via POST on the isolated test router only. Each handler reads up to 8 MiB
from the request body and returns HTTP 400 on a decoding error.

| Endpoint | Request | Response |
| --- | --- | --- |
| `/sync/pull` | `{node, vector}` | `{node, vector, ops, truncated}` |
| `/sync/push` | `{node, ops[]}` | `{node, vector, applied, gaps}` |
| `/sync/range` | `{node, from, to}` | `{node, vector, ops[]}` |

Pull and range responses contain at most [500 ops](../internal/sync/engine.go#L23).
Range reads one origin's [inclusive interval](../internal/opstore/log.go#L195-L211)
and has no truncation flag. The push handler accepts the decoded batch
without a separate op-count limit.

The [local routes](../internal/api/api.go#L87-L132) serve Web, lists,
todos, health, node metadata and sync status. The event stream starts with
a snapshot, carries `op` and `group` events and sends a keepalive every
25 seconds. `POST /sync/now` returns 503 while the engine is unavailable.

## Device group

All paths here require the verified instance prefix. No invitation or
pairing endpoint is enabled. The [handlers](../internal/api/group.go)
accept one JSON object of up to 4096 bytes with no extra or repeated fields.

| Request | Result |
| --- | --- |
| `GET /group` | 200 with state `independent`, `active` or `unavailable`. An ended group reports `previous_group: true` without an active member. |
| `POST /group/create` with `{}` | 201 with a new group ID, roster version 1, role `admin`, the local member ID and one roster entry. Repeated creation returns 409. |
| `POST /group/end` with `{"id":"…","version":1,"confirm":true}` | 200 with independent status. Send the exact ID and version displayed before confirmation. Cancellation sends no request. |

Malformed input returns 400. A missing match or declined confirmation
returns 409. An unverifiable record or an unconfirmed save returns 503.
Read status again after an uncertain outcome. A `group` event has an empty
object as its payload. Clients fetch current state without changing the
target of an outstanding confirmation.

## Local instance binding

In the working tree, `GET /local/instance` returns a fresh, non-secret
routing ID on every server start. The CLI and TUI compare it with the ID
in the selected directory while its writer holds the OS lock. All their
requests use `/local/{id}` followed by the route above. Local writes,
including `POST /local/{id}/shutdown`, require this prefix. Bare local
writes and requests to a different instance receive HTTP 412. Unprefixed
read probes such as `GET /health` remain available. Opening `/web/` redirects to the current
instance. Reopen it after restart. Group reads also require the prefix.

A successful shutdown requires the listener to refuse connections and the
writer lock to be free. A timeout, redirect, unexpected reply or another
writer aborts the operation. Deletion rechecks the port, directory and
standalone state, then renames the directory before removing its contents.
Only standalone directories and verified ended groups are eligible.
Active or unverifiable group state blocks deletion even with `--yes`.

## Sync cycle in the engine

- **[Immediate push](../internal/sync/engine.go#L222-L259)** sends each new
  local op to all discovered peers, trying the DNS name and then each IP by
  default. It attempts at most one extra refill batch and ignores errors
  from that refill.
- **[Anti-entropy](../internal/sync/engine.go#L102-L125)** runs when the engine starts
  and every 5 seconds by default. `SyncNow` queues a cycle. Multiple
  requests can share one pending cycle.

For each [peer address attempted](../internal/sync/engine.go#L168-L220), the
engine pulls once, even if the response reports `truncated`. It applies the
returned ops and uses the peer's vector to select outgoing ops. Up to 40
iterations follow, each with a push of at most 500 ops and, if needed,
one refill batch of up to 500 ops. A failed push or refill ends that
address attempt. If all addresses fail, the engine records the last error.

A successful contact marks a peer online if it happened within three sync
intervals.

## Peer discovery

T02 does not discover peers. The v0.1.4 release used the Tailscale peer
list. Membership in a local group never starts that discovery process.
