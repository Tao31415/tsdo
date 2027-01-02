# Sync protocol

T18 exposes local UI and management routes on loopback. Paired devices
use [Tailcat](tailcat.md) with separate pairing, roster verification and
replication services.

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
  "username": "user-a",
  "sync_ip": "fd7a:115c:a1e0::1",
  "verify_ip": "fd7a:115c:a1e0::2",
  "candidates": ["203.0.113.8"]
}
```

- `seq` is per-node and contiguous starting at 1; `id` is always `node:seq`.
- `hlc` orders writes: wall clock milliseconds, a counter for the same
  millisecond, then node ID as a tie-breaker. The HLC node must equal the op's
  origin node. The receiver defers an operation more than five minutes ahead
  of its clock. It checks again as a gap closes. Exactly five minutes is
  allowed. Only durable, contiguous history advances the observed clock.
  An exhausted counter or a rollback beyond the same limit stops new local
  business writes. A verified submission records a non-executed attempt
  before reporting this refusal. Recovery requires explicit retry.
- Logs are append-only. Deletes are ops too (`todo.delete` sets `deleted=true`),
  so history is never lost and `todo.restore` can reverse them.

## Origin metadata

The example above represents a legacy op. Upgrades preserve the historical
`ips`, `account`, `hostname`, `platform` and `username` values. New offline ops
carry the configured hostname, host platform and local username. Their account
is empty unless an older record already supplied one. `sync_ip` and `verify_ip`
are the two long-lived local Tailcat service addresses, recorded separately and
left empty when unavailable. `candidates` contains only deduplicated local
IPv4/IPv6 addresses that are suitable public candidates, without ports. A
temporary pairing service, a client address, a remote endpoint, a DERP address,
or a complete Tailcat connection string is never recorded. `GET /nodes`
aggregates the latest origin per node and a `targets` map from entity ID to last
writer. `GET /origins?target=<id>` returns a read-only, newest-first page of the
operation's own source snapshots. The optional `before=node:seq` cursor selects
older records without joining them to the latest node metadata. The response
contains no fields, todo text, membership or connection credentials. Operations
never contain group membership or connection credentials.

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

An ordinary invitation rejects a second writer for a node in the signed
roster before saving an application. The issuer independently repeats
the check before consuming the invitation.

For sync, the [log](../internal/opstore/prefix.go) maintains a rolling digest
per origin. Starting with 32 zero bytes, each step hashes the preceding
digest followed by the JSON encoding of the operation using SHA-256.
An absent HLC origin defaults to the operation node. Reopening a directory
reconstructs the index from the log without rewriting history.

Pull requests and responses include `prefixes`, a map from node to hex
digest at the corresponding vector position. Each side checks the entries
it can compare. The side with a longer history can check the shorter prefix.
A push includes the known prefix just before the lowest sequence sent for
each origin. Missing comparisons alone do not establish a conflict. The
digests grant no permissions and cannot detect every clone.

The [receiver](../internal/core/core.go) checks for different
records at the same position in the log, pending buffer or incoming batch,
and for operations beyond its own last issued sequence. A conflict rejects
the batch before applying any of it. The affected direct peer is blocked
in memory, including range reads. The sync listener returns 409
`source_conflict`. A restart checks the histories again. Matching copies
can arrive through any authorized peer. The receiver skips applied copies
and buffers up to [10,000 ops per origin](../internal/core/core.go#L22)
in memory. In the [out-of-order delivery test](../internal/core/core_test.go#L46-L87),
op 3 arrives first and the receiver reports `gaps[node] = [1, 3]`. This
inclusive range includes op 3, which is already in the buffer. Op 1 applies
on arrival. When op 2 arrives, the receiver applies both 2 and 3, so the
push response reports `applied: 2`. It omits `gaps` when no gaps remain.

The receiver checks conflicting copies **before** applying the time limit.
For a skipped future operation it remembers only the earliest blocked
sequence and a normalized digest per origin. [This in-memory check](../internal/core/clock_guard.go)
covers up to 256 origins. Eviction or restart loses this evidence. A later
copy still has to pass all ordinary checks. Repeated time warnings share
one current health entry.

For an immediate push gap in its own sequence the sender [reads its log
and resends the range](../internal/sync/engine.go#L393). For a blocked
pull, the [receiver](../internal/sync/progress.go#L176) uses the actual
vector and prefixes from a normal pull to request other origins in turn.
A range must come from that same direct peer and cover consecutive entries
inside its advertised history. A range reaching the advertised tip must
match the digest. A normal pull rechecks shared prefixes after range reads
and before reverse transfer. Pause, removal, conflicts and unverifiable
responses stop the transfer. A time delay alone leaves the peer reachable.

The local `/sync/status` response separates contact from progress. Each
peer can report up to 16 outstanding ranges in `delays`, with direction,
source, inclusive decimal-string positions and a reason. Metadata can
block the whole exchange without a source range. An unchanged remote
vector indicates pending work without identifying a remote clock problem.

## HTTP endpoints

The three [replication endpoints](../internal/sync/handler.go) accept
JSON via POST on the authorized sync listener. Each handler reads up to 8 MiB
from the request body and returns HTTP 400 on a decoding error.

| Endpoint | Request | Response |
| --- | --- | --- |
| `/sync/pull` | `{node, vector, prefixes}` | `{node, vector, prefixes, ops, truncated}` |
| `/sync/push` | `{node, ops[], prefixes}` | `{node, vector, applied, gaps}` |
| `/sync/range` | `{node, from, to}` | `{node, vector, ops[]}` |

Each new push request, pull response and range response fits at most
[500 operations](../internal/sync/engine.go) and [8 MiB of compact JSON](../internal/sync/batch.go).
This includes the envelope, separators, escapes, vector and prefixes as
applicable. A range reads one inclusive interval and has no truncation
flag. Continue from the actual last verified sequence. A single oversized
operation leaves its origin blocked. An empty truncated pull advertises
the real vector so a range can isolate the oversized position. A range
that cannot fit one entry, oversized metadata or an over-count push
returns HTTP 413. Decoding rejects trailing JSON and over-budget requests.
The client still accepts complete larger pull responses from earlier
count-only senders. It never splits, rewrites or acknowledges a partial row.
The v0.1.4 handlers can produce such bodies. Their ordinary pulls omit
prefix digests, so the range repair path cannot use them as proof.
Message decoding grants no group membership. Upgrade and explicitly pair
both replicas before exchanging history through Tailcat.

The [local routes](../internal/api/api.go#L109-L167) serve Web, lists,
todos, health, node metadata and sync status. The event stream starts with
a snapshot, carries `op`, `group` and `sync` events and sends a keepalive every
25 seconds. A roster advance learned through verification sends a `group`
notification after persistence. The `sync` event signals a contact state
change. Both notifications have an empty JSON object as payload.
`POST /sync/now` returns 409 if no peer is unpaused or conflicts block every unpaused peer, and 503
when no signed destination is ready. HTTP 200 acknowledges scheduling.
Read `GET /sync/status` for `member_id`, `node`, recent contact and
`last_error`. The legacy `hostname` field still carries the source node ID.
`/nodes` lists the latest metadata per origin, including indirect origins. `/origins` lists the selected operations with their historical metadata.

## Administrator transfer

The instance-bound loopback API accepts `POST /group/transfer` with the
displayed `id`, `version`, full peer ID `target`, `confirm: true`, `action`
and `request`. Use `start` with an empty request. Use `accept`, `decline`
or `cancel` with the displayed `transfer.id`. Start and acceptance require
a fresh peer verification even when todo exchanges are paused.
The local `transfer` view has `id`, `peer` and `phase`. A can cancel only
during `preparing`. B can accept or decline only during `offered`. The
states `accepted`, `declined` and `released` wait for the next exchange.
A stale selection returns HTTP 409. A live check that cannot confirm the
peer returns `group_transfer_offline`.

The two selected members exchange signed offers, decisions and releases
inside the existing verification presentations. Each step binds the group,
old roster digest, next version, identities, request and prior signatures.
Preparation closes nearby windows and invalidates all unused invitations.
The administrator signs a per-recipient `transfer_seq` in each presentation.
The initial value is zero and omitted. Starting increments it to an odd
value, cancellation or decline increments it to an even value. A release
keeps the offer’s sequence. Each side retains the last value until the
roster changes, ignoring older messages even after restart.
The previous administrator persists the release before sending it. It
cannot cancel or leave while awaiting the receipt. The successor persists
its signed receipt and the new roster together before serving as administrator.
Each transfer occupies one version and leaves admission order unchanged.
An offline peer verifies the succession from its trusted administrator.

A former issuer retains the original redemption seals and deadline.
The recovery challenge stays bound to the original issuer. A signed removal
can carry public handoff evidence to a replica that missed the role change.
All peers must understand the new roster format before transferring.

### Handoff history

A complete signed roster carries the ordered releases and receipts. Any
member may present it. The receiver checks the trusted prefix, group, prior
administrator, eligibility, release and receipt at each step. A pending
release is retired only by its own matching receipt. Membership, endpoint
commitments and the live challenge are checked separately before granting
access. A former administrator cannot supersede a known transfer by signing
a higher version.

| Local `GET /group` flag | Effect on synchronization |
| --- | --- |
| `succession_pending` and `members[].succession_pending` | A known peer presented a signed suffix without a verifiable path to its issuer. Retain the trusted roster, cancel this peer's transfers and continue verification. The exact receipt in a continuous history clears the hold. A partial advance keeps it. |
| `succession_conflict` | Two verified receipts name different successors for the same group, outgoing administrator, base digest and version. Keep the last trusted roster, cancel all data transfers and block membership changes. A restart, a higher version or another presenter cannot select a branch. |

A missing prefix can later establish a conflict. Compare the stored receipt
with the candidate history before adoption. Only verified conflict evidence
is relayed in the signed presentation's optional `succession_conflict`
field. This field holds a competing signed step and, if necessary, a signed
public roster connecting it to earlier trust. A peer's claim alone has no
effect. No private endpoint is added to the evidence. The UI flags are
omitted when false. User pauses survive repair.

`POST /sync/now` returns HTTP 409 with `group_succession_conflict` on a
fork. While records are missing it requests a verification cycle and
returns `group_succession_pending` unless user pauses already prevent
all sync, in which case it returns `sync_paused`. Background verification
continues during user pauses. Local todo editing remains available.

## Group rebuild

`GET /group` includes a nonempty `rebuild_revision` for active ordinary
members, including an administrator that has already released control,
and for devices blocked by a verified succession conflict. Clients must
display the old group ID and warn that remaining devices may keep syncing
with the lost device and that a delayed handoff can still take effect in
that group. Cancel locally without submitting a request.

Send `POST /group/rebuild` only on the instance-bound loopback API.
Supply exactly the displayed `id`, `version`, full local `member_id`,
`rebuild_revision` and `confirm: true`. A changed handoff or fork can
invalidate the revision even at the same roster version. No liveness
check, timeout or vote can authorize a rebuild.

| Response | Meaning |
| --- | --- |
| 201 | New group ID and member ID, version 1, one administrator, `rebuilt: true`. No peer has access yet. |
| 400 | Missing, duplicate, unknown or malformed field. |
| 409 | Confirmation refused or selection no longer applicable. Refresh before trying again. |
| 503 | Cannot read or persist group state. Keep the directory, check storage and restart the daemon to resume an interrupted rebuild. |

The previous group's public records are reserved for migration checks. They
cannot grant membership or authorize synchronization. Existing group
sessions close before new membership is published. See the [persistence
and recovery sequence](architecture.md#rebuilding-a-group). Ordinary
invitations still reject another group's directory.

## Previous group migration

Use the instance-bound loopback API. The status flags `can_host_migration`
and `can_migrate` distinguish the rebuilt administrator from an eligible
applicant. The optional `migration` view contains window ID, request ID,
source, target, original member ID, approval and expiry. The entry is
returned only on open. Discard it on close or when a request appears.

| POST under `/group/migration/` | Required fields | Success |
| --- | --- | --- |
| `open` | Current `id`, `version` | 201 with a private entry in `token` and `expires_at`. |
| `apply` | Old `id`, `version`, `member_id`, pasted `entry` | 202 after comparing the signed histories and proving possession. |
| `approve` | Window `id`, `request`, `confirm: true` | 202 after the administrator signs a grant for this applicant. |
| `confirm` | Window `id`, `request`, `confirm: true` | 201 after local installation of the verified result. Inspect removal and acknowledgement status. |
| `cancel` | Window `id`, `request` (empty before application) | 200 with local state. Withdrawal is best effort if the peer is offline. |

Compare both group IDs and the original member ID before either approval.
Only known removals can be excluded. Explain that the old group persists,
the full histories merge both ways and C disconnects first. An unavailable
approval returns `group_migration_waiting` while the request is pending.
`group_migration_proof` means the previous affiliation could not be verified.
`group_migration` indicates a closed window or changed selection. Refresh
local status after errors. `migration_pending` marks a disconnected attempt.
For an interrupted move, `POST /group/recover` with `{}` resumes the saved
application. A bound request checks for a result first. Only a signed
negative challenge permits retry within the original grant deadline.
`POST /group/join/cancel` takes `pending_join` and `confirm: true`. It
requires no network. On an uncertain send, `migration_residual` in status
identifies the registration to check. A disconnected device with
`can_migrate` can use its original `id`, `version` and `member_id` for
another verification with that same destination. It has no sync access.

When verification finds that registration, both local `migration` views
include `replace`. Require an explicit choice on the administrator. Send
that exact full member ID as `replace` in **both** `approve` and `confirm`.
Omit it for first admission and cancellation. Missing or extra fields
return 400. A different selection returns 409. The host rejects early
replacement with `group_migration_retained`. A changed roster invalidates
the selection. A matching grant retires the old ID and installs the new
one at the same version, exactly one above the reviewed roster.

The temporary listener accepts only `POST /migration/apply` and
`POST /migration/grant`. The latter requires a signed query from the new
application key, including for withdrawal. Administrator approval replaces
the five-minute verification deadline with a five-minute redemption deadline.

Before approval, `migration.expires_at` gives the window deadline on both
screens. C checks for the signed grant over the verification tunnel. When
`approved` becomes true, both sides show the grant deadline. On B this
disables approval. On C it still requires explicit confirmation. Delivery
alone cannot initiate a move. C queries the issuer again on confirmation.
Once received, a different signed grant for the same claim is rejected.

A second application gets 409 and cannot receive a proposal or displace
the selected request. If a late submission proves a conflicting signed
history or removal of that member, the host retires the request. Closing
or restarting the listener never revives a previous selection.

A handoff closes the window and voids unused grants. For a rebuilt group,
the signed offer includes `prior_digest`. Only a release addressed to the
designated successor carries `prior_group` in the verification presentation.
A missing or mismatched record cannot complete that release. After a
transfer, the successor opens a new window. The proposal includes the
founder's signed `Origin` linking the previous roster to the new group.
Only the original issuer serves an already completed redemption.
The private `replace_after` map in the sealed prior evidence carries
unexpired cutoffs for eligible member IDs. It carries no result, invitation
ID or transport credentials.

Only the private pairing listener accepts `POST /migration/redeem`.
Both the new member and the original replica sign the exact application,
including the rotated addresses and grant. A roster change or transfer
voids outstanding approvals. The standard 24-hour receipt period starts at
successful redemption. See [the cutover sequence](architecture.md#migration-from-the-previous-group).

## Device removal

Only the instance-bound loopback API accepts these requests. Each field is
required exactly once. The version and ID must match the displayed group.
Both calls return the new local group view on success.

- `POST /group/remove` accepts `id`, `version`, `target` (the full member ID)
  and `confirm: true`. Only the administrator can remove another current
  member. A new version invalidates previous invitations and closes the
  pairing window. The administrator sees the latest `last_removal` version
  and `members[].unconfirmed` for remaining peers admitted before that
  removal until their [signed confirmations](#roster-confirmations) arrive.
  A successful sync alone never clears this indication.
- `POST /group/leave` accepts `id`, `version`, the local `member_id` and
  `confirm: true`. An ordinary member or a removed device can leave.
  The response reports `state: independent`, `left: true` and
  `previous_group: true`. No roster change is sent to other devices.
- Malformed or duplicate fields return 400. Stale, unauthorized or
  unconfirmed actions return 409. An unverified local instance returns 412.

Each signed roster retains ordered `removals`. A removal binds the group,
the former member ID, node, replica proof, admission version and removal
version. The administrator signs it separately so a former member can
verify it without the current directory. Extension checks preserve all
earlier removals, admission versions and unchanged member records. Skipped
versions can include admissions and removals. For a replacement the
administrator also signs `replaced: true` on the removal. This version
must admit exactly one successor with the same node and replica proof.
An ordinary removal admits nobody in its version. Retained members stay
in admission order. If the successor later leaves the roster, its signed
`joined` field still identifies the original replacement version.

A verified stale presentation from a removed peer receives HTTP 410 on
`POST /verify` with only the signed removal. The recipient checks the
trusted administrator, group, local member, node, replica proof and both
versions before recording `state: removed`. HTTP status alone never revokes
membership. Connection failure without verified contact can set
`membership_unconfirmed` in `GET /sync/status`. Both states allow local edits.

## Roster confirmations

The administrator's local `GET /group` includes `removals` in ascending
version order. Each event has the removal `version`, the removed
`member_id` and an array of `confirmations`. Each entry names a peer
by `member_id`. Its optional `version` is the roster the peer confirmed.
An absent version means no verified response has arrived. The array
excludes the current administrator, the issuer of that removal, later
admissions and members who have since
been removed. An empty array means there is nobody to wait for. The
ordinary member view omits this history. The local API never returns the
signed evidence, keys for proving replica identity or endpoint directory.

Both directions of `POST /verify` may carry `removal_acks` inside the
signed presentation. Each receipt carries the signer's `member_id`,
the removal version `removal`, the applied roster `version` and an
independent Ed25519 `signature`. The sender signs the presentation
for the session. A relay preserves the member's original signature.

1. Verify the sender and administrator, including the roster's extension
   of the trusted history, before merging receipts. A stale peer must
   retry with the current roster. A removed peer gets only its own proof.
2. Reconstruct the ordered admissions and removals from that trusted
   roster. Each admission contributes the member ID, source node and
   replica proof. Each removal contributes the administrator's signature
   over that exact event. A replacement contributes both the old member's
   removal signature and the successor's admission in the `replacement`
   domain at one version. A transfer contributes its signed receipt in the
   `succession` domain. The SHA-256 prefix through the applied version
   commits to these changes even after later departures.
3. Check the original member signature over the group ID, signer,
   administrator's event signature, applied version and history prefix
   in the `applied-removal` domain. Require admission before the event
   and a version from the event through the latest trusted roster.
   Ignore invalid or duplicate receipts. The first valid receipt for a
   surviving identity and event determines its displayed version.
4. Persist accepted receipts separately from expiring join results in
   the group record. New evidence triggers a local `group` event even
   when the roster version is unchanged. Receipt exchange also runs
   under a sync pause and never changes the operation vector.

## Sync pauses

Only the pinned local API accepts `POST /group/pause`. Send exactly four
fields once each. Use the group ID and roster version shown to the user.
The `target` is `"all"` or another member's full ID from `GET /group`.
Set the boolean `paused` to `true` to pause or `false` to resume.

```json
{"id":"<group-id>","version":3,"target":"all","paused":true}
```

- HTTP 200 returns the updated local group view and schedules a refresh.
  HTTP 400 rejects malformed input. HTTP 409 rejects a stale roster, the
  local member or an unknown target. An unpinned or stale instance gets 412.
  HTTP 503 indicates unavailable state or a save failure.
- `GET /group` and `GET /sync/status` expose the independent `paused_all`
  switch and a `paused` flag on each member or peer. Missing flags are false.
  Either flag blocks direct transfers. Paused peers do not count as online.
  If every destination is paused, `POST /sync/now` returns 409 `sync_paused`.
- The recipient denies pull, push and range requests from a paused peer
  with HTTP 403 even on existing connections. Periodic verification can
  still exchange signed rosters without sending operation vectors or data.
  Only the direct peer is checked. Another eligible peer can relay the
  same operations. Resume does not grant membership.

## Device group

Local calls require the verified instance prefix. Only the dedicated
pairing tunnel accepts the three ordinary issuer callbacks below and
the approved nearby redemption described in [Nearby pairing](#nearby-pairing). The
[group handlers](../internal/api/group.go) accept one JSON object up to
40 KiB. The invitation field is bounded separately at 16 KiB.

| Request | Result |
| --- | --- |
| `GET /group` | 200 with state `independent`, `active`, `removed` or `unavailable`. An ended group reports `previous_group: true`. An unresolved application exposes a public `pending_join` identifier. A joined device may report `ack_pending: true`. |
| [`POST /group/rebuild`](#group-rebuild) with the exact local selection and confirmation | 201 after the old transport closes and the new group is committed. |
| `POST /group/create` with `{}` | 201 with a new group ID, roster version 1, role `admin`, the local member ID and one roster entry. Repeated creation returns 409. |
| `POST /group/invite` with `{}` | 201 with an opaque five-minute invitation and a full merge warning. Only the current administrator can issue one. |
| `POST /group/replace` with current group `id`, `version`, full old member ID `target` and `confirm: true` | 201 with a private five-minute invitation for this registration only. Only the administrator can select another current member. |
| `POST /group/join` with `{"invitation":"…"}` | 201 after the issuer consumes the invitation and the joining replica verifies the signed roster. |
| **Pairing only** `POST /group/redeem` with a token, applicant keys and private service addresses | Issuer callback that publishes the next roster and returns the signed result. |
| `POST /group/recover` with `{}` | 200 with the original registration, or the current local membership after an acknowledgment retry. |
| `POST /group/join/cancel` with `{"pending_join":"…","confirm":true}` | 200 after discarding only the displayed pending application. No request goes to the issuer. |
| **Pairing only** `POST /group/result/challenge` | Issuer returns a signed challenge for one fetch or acknowledgment. |
| **Pairing only** `POST /group/result` | Issuer returns the original signed result (200) or confirms receipt cleanup (204) after checking both signatures. |
| `POST /group/invite/cancel` with `{}` | 200 after all unused ordinary and replacement invitations for the current group are invalidated. |
| `POST /group/end` with `{"id":"…","version":1,"confirm":true}` | 200 with independent status. Send the exact ID and version displayed before confirmation. Cancellation sends no request. |

`POST /group/invite` returns a five-minute bearer token and a warning covering
lists, todos, deletions, relayed history, edits made while apart, machine information and the
irreversibility of delivered data. The token is signed by the current
administrator and includes the private pairing address and roster commitments.
The two permanent group addresses are released only after authorization. Only a hash, expiry
and cancellation flag are kept in memory. Unused invitations die on
cancellation, expiry, roster change or issuer restart. A successful redemption
persists the signed result and roster together, even if the HTTP response is lost.

## Nearby pairing

All actions below use POST on the instance-bound loopback API. Read
`GET /group` for the local `nearby` view, including `id`, `expires_at`, and
when present `request`, `code` and `approved`. The event stream sends only a
refresh hint. An asynchronous failure may set a local `nearby_error`.

| Local action | Required fields | Result |
| --- | --- | --- |
| `/group/nearby/open` | Current group `id` and `version` | 201. Administrator only. One window for five minutes. |
| `/group/nearby/browse` | Empty object | 200. A fresh array of temporary IDs. No identity, group or invitation is created. |
| `/group/nearby/apply` | Selected full window `id`, `confirm: true` | 202. The independent applicant can compare the code while awaiting approval. |
| `/group/approve` | Window `id`, `request`, displayed `code`, `confirm: true` | 202. Approves that request only. Check the new roster for completion. A mismatch closes the window. |
| `/group/approve-replacement` | Window `id`, `request`, displayed `code`, full old member ID `target`, `confirm: true` | 202. Pins the target to this approval. The applicant must prove it owns the original replica before the roster changes. |
| `/group/nearby/cancel` | Window `id`, `request` or the empty string before an application | 200. Close the matching window or stop applying and attempt withdrawal. |

1. A fresh IPv4 mDNS scan asks for `_tsdo-pair._tcp.local.` on UDP 5353.
   Each DNS-SD answer contains the ephemeral public node key as the instance
   label, the ephemeral discovery key as the SRV target under `.local.`,
   tunnel port 8423 and TXT fields `v=1` and `r=<region number>`. Key labels
   use unpadded base32. Resolve the relay locally, never by dialing an
   advertised host. The UI shows 12 hex digits of a 128-bit selection ID.
   The responder withdraws with zero TTL. A stale discovery cannot reopen it.
2. The **temporary window** accepts only `/nearby/request` and
   `/nearby/check`. Commit to the application's digest before receiving a
   fresh request nonce. Reveal that digest on the same transport. Both sides
   derive eight decimal digits from the window ID, request nonce, actual
   WireGuard client key and digest. Only one application can occupy a window.
   The code stays on the local screens. Comparing it grants no access.
3. The approved client obtains the signed public roster and private pairing
   address. It saves its recovery identity before submitting the exact join
   request to **private pairing only** `/nearby/redeem`. The issuer checks
   the request digest, window, roster version, approval and deadline under
   the membership lock. The next signed roster and receipt are one write.
   An interrupted response follows [Result recovery](#result-recovery).
4. If the opening request expires during setup, discard the temporary
   listener and reservation. Once open, the window belongs to the daemon.
   Cancellation, timeout, shutdown or successful admission retire the window.
   A disconnected applicant can stop locally. If its withdrawal cannot reach
   the administrator, the administrator can close the window or let it expire.
   Issuing or cancelling a remote invitation leaves the window alone and
   vice versa. A new roster invalidates both kinds of old-version requests.

## Rejoining the original group

Both `POST /group/join` and approved nearby applications accept a locally
departed or verifiably removed replica. The applicant verifies the original
group ID and any change of administrator. The proposal must match the last trusted
roster or verifiably extend it. An ordinary return needs an explicit
removal of the previous member ID. A locally held removal must match the
one in that history. The check runs before sending a redemption.

For a listed identity, the administrator selects the old member ID before
issuing a replacement invitation or after comparing both nearby screens.
The signed invitation or approved nearby proposal carries `replace`. The
applicant stores this target in its proof-signed delivery record. The
issuer uses the target from the invitation or its approved window. A
missing target on a replacement action fails closed. Ordinary endpoints
reject a `target` field. The private issuer performs no further approval.

The two private redemption routes accept an additional `join.return_proof`
for a returning replica. It is an Ed25519 signature by the original proof key
over the domain-separated [rejoin message](../internal/group/rejoin.go).
The message binds the group, roster version, invitation ID or nearby request
nonce, source node, proof key, new membership key, service addresses and
the exact replacement target when present.
For nearby pairing the initial digest covers the application before attaching
this signature. The issuer verifies both the digest and the signature at
redemption. Public keys in a roster cannot substitute for the signature.

The issuer checks active members and signed removals under the same lock as
admission. An old member ID cannot be reused. An accepted return advances
the roster once. The new ID starts without the old signer's confirmations.
The original source and its operation sequence are unchanged. Local pauses
remain bound to the replica proof.

| Condition | Result |
| --- | --- |
| Matching current registration with ordinary invitation or approval | `group_replace_required`. No automatic replacement or second registration. |
| Wrong applicant or obsolete replacement target | `group_replace_target`. Check the original directory and current roster. A stale or consumed invitation can also fail earlier. |
| Different group or unverifiable administrator change | `group_wrong_group`. The original affiliation stays intact. |
| Missing or invalid return signature, or unverifiable affiliation | `group_replica_proof`. No registration. Missing local key material gives `group_unavailable` and preserves the directory. |
| Conflicting node and proof bindings or a known history fork | `source_conflict`. The local conflict record names the peer proof and stays out of invitations and rosters. A blocked returning device reports `rejoin_blocked: true`. |

If the first result never reached the applicant and it explicitly discards
the application, the local record keeps a proof-signed public reference to
the group, issuer, roster version, requested member ID and any prior target.
It discards the callback and the application key. A new administrator may
issue a replacement for the exact residual registration after checking the
pending member ID. The original replica checks the issuer at that version,
the admission and the target, then signs a new application. A known removal
cannot be undone by fetching a receipt.

An uncertain rejoin keeps `previous_group: true` alongside `pending_join`.
A definitive rejection or local cancellation restores the earlier
disconnected state. Only a successful result commits the new membership.
After cancellation or expiry, the administrator can explicitly select
a residual registration for another replacement. The original application
cannot follow a successor automatically. Full directory cloning remains
unsupported.

## Result recovery

The applicant persists the original roster and application keys before
sending the first request. A failed dial or definitive rejection clears the
attempt. An ambiguous response keeps the local state independent with
`pending_join`. Use `/group/recover` without resubmitting the invitation.

1. Dial the saved Tailcat pairing service on its internal port 8423. The
   public server identity survives restarts. Redirects are refused.
2. Send `group_id`, `invitation_id`, `member_id`, `action` (`fetch` or `ack`)
   and a fresh `client_nonce` to `/group/result/challenge`. Verify the
   issuer signature over the query, availability, optional `revoked` indication and server nonce against
   the original roster. An unavailable result cannot satisfy a fetch.
3. Send `nonce`, `member` and `replica` to `/group/result`. The two signatures
   cover the same query and nonce. The nonce is single use, expires in one
   minute and cannot extend the result deadline. A fetch returns the original
   signed roster and directory, member ID, invitation ID, redemption time and issuer seal.
   The issuer attaches a separately signed `removed` proof if this identity
   has since been removed. The original receipt seal and deadline stay
   unchanged. A signed `revoked` indication requires the proof. The recipient
   stores the verified removal with the receipt in one write, without
   enabling sync.
4. After verifying and saving membership, the applicant uses a fresh
   challenge for `ack`. Lost confirmation leaves `ack_pending`. A signed
   response that the result is already gone completes an acknowledgment
   retry. An acknowledgment normally returns 204. If the identity was
   removed, a 200 response carries the removal proof, which also applies
   during an acknowledgment-only retry. Confirmation and expiry leave
   the current roster unchanged.

The retention deadline is exactly 24 hours from successful redemption.
Restart and fetch never extend it. The issuer checks the deadline again
when processing a proof. A missing result (`group_result_gone`) requires
checking registration with the administrator before pairing again.
Possession of a result grants no access to the sync endpoints.

Malformed input returns 400. Stale confirmations, invalid proofs and
unavailable results return 409. Unverifiable storage, an offline issuer and
uncertain redemption outcomes return 503. Re-read `GET /group` after an
uncertain response or an empty `group` event. A pending application must be
resolved or explicitly discarded before creating another group or deleting
the directory.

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
writer aborts the operation. `uninstall --keep-data` stops here. A restart
uses the same directory and verifies peer access against trusted membership.

Deletion is local. It sends no group removal or leave request. The command
checks the selected directory and membership before prompting, after
confirmation and under the exclusive writer lock after shutdown. It reserves
the port and moves the checked directory aside before deletion. `--yes`
skips only the prompt.

Independent replicas without pending joins, verified ended or left groups,
removed members and ordinary members eligible to leave may be deleted.
Unresolved handoffs, incomplete or conflicting succession evidence and
unreadable records block deletion. A release alone changes the displayed
role but cannot retire the pending transfer. A matching signed receipt
delivered directly or via another member completes it. Administrators
must transfer first or explicitly end a group with no other members.

## Sync cycle in the engine

- [Anti-entropy](../internal/sync/engine.go#L131-L258) runs at startup, on
  group changes and every five seconds by default. The engine runs one
  outbound transfer per member and four overall, including immediate
  pushes and verification-only cycles. Up to three of the four can be
  retries of known unavailable peers. Membership has no ten-device cap.
- [Per-member backoff](../internal/sync/engine.go#L470-L504) starts at one
  configured interval and doubles after consecutive failures, capped at
  30 seconds. The first eligible tick after the delay queues the attempt.
  Dial time and waiting for a free slot are additional. Successful contact
  clears the delay. A manual request or group change can request a cycle
  earlier, including after the current attempt finishes.
- A [cycle](../internal/sync/progress.go#L176) uses up to 40 reads,
  including range requests and prefix rechecks, and up to 40 pushes.
  A blocked origin retains its actual vector position. Other eligible
  origins take turns within the same peer slot. Large transfers resume
  on later cycles.
- [Immediate push](../internal/sync/engine.go#L412) starts after a
  successful cycle. Edits that accumulate during a transfer trigger one
  follow-up cycle after success. A single failed push allows one early
  repair on the next edit. A second failure waits for retry. A reported
  local gap triggers one refill from the sender’s log.
- A successful contact counts as online for three intervals unless a later
  attempt fails. No raw transport error or connection address appears in status.

## Peer discovery

The [transport](../internal/netx/tailcat.go) resolves opaque peer labels from
a locally verified signed roster. It never consults old tailnet names, IP
overrides, proxies or HTTP redirects. The first trusted DERP map selection,
service identities, pre-shared keys and per-peer clients persist in
`tailcat.json`. A missing or invalid identity blocks networking for a paired
replica. Keep its original files.

| Listener | Accepted requests | Authorization |
| --- | --- | --- |
| Loopback | Web, local CRUD, events, health, nodes, status, manual sync, group actions, shutdown | Instance binding for writes and group access |
| Pairing | POST redemption, result challenge and result delivery | Current invitation or the original application proofs |
| Verification | `POST /verify/challenge`, `POST /verify` | A one-use challenge tied to the verification client, member signature and administrator-signed roster |
| Sync | `POST /sync/pull`, `POST /sync/push`, `POST /sync/range` | Current roster and the exact sync client key approved during verification |

The [verification exchange](../internal/netx/verify.go) binds both client
keys, group, sender, recipient, roster and challenge. The recipient checks
the actual verification tunnel key and signs a reply bound to the sender’s
nonce. A still-authorized peer with an older version receives the current
roster and must repeat verification. Same-version conflicts and invalid
extensions are refused. See [device removal](#device-removal). Grants expire after one minute and are checked on every
request, including reused connections. The client rechecks after 30 seconds
or a failed connection. Restart clears grants. A failed HTTP transport
on either persistent channel triggers a fresh handshake on the next
discovery pass using the saved keys. A denied HTTP response still follows
the usual authorization rules. The `node` in pull and push
identifies the connected member. An operation or range may name a different
historical origin.

## Local request sizes

Typed list and todo writes, submission envelopes, retries and end requests
share a 2 MiB body limit. Count all bytes read, including JSON whitespace,
escape sequences and any binding fields in the body. A streamed body has
the same limit. Oversized bodies return HTTP 400 before acceptance.

For a mutation, count a second limit of 1 MiB on the normalized, explicitly
supplied business fields in compact UTF-8 JSON. Omitted fields have no
cost. Explicitly empty fields do. Entity and list versions, original
assignment, selection mode and deletion evidence are conditions outside
this budget. An explicit list ID or new list name is part of the business
input. Rejecting either limit leaves the existing submission version,
control journal and business log unchanged.

## Local submission generations

The submission journal belongs to one physical replica. It never participates
in a sync response, vector or operation digest. A generation change requires a
verified, activated replica, active maintenance, a stopped writer, an exclusive
directory lease and explicit consent to losing the ability to verify results.

1. Verify the complete business history and every earlier generation. Bind the
   old journal files, including missing or damaged entries, by identity and
   content. Record the last proven control sequence and the verified steps.
2. Publish the change intent in `generations.json`. The original journal stays
   in place. Until activation, only explicit resumption of this same change
   under the same maintenance witness may proceed.
3. Publish the new generation directory with its authorization, empty journal
   and independent checkpoint, then write its completion record. Recheck the
   old evidence and publish the new active reference. Keep the entire chain.
4. Check new local receipts above the frozen operation boundary. Earlier
   generations remain read-only, including requests with zero accepted steps.
   A missing reference, changed original or stray generation blocks writes.

The instance-bound history response includes `gaps`, one per retired generation.
`after` is a decimal control sequence, independent of the business vector and
submission version. The range after it may be incomplete. An independently
verified successful step does not by itself establish the final outcome.
Use `GET /submissions/{id}?generation={generation}` to disambiguate identical
IDs. Ambiguity and unverifiable history return distinct HTTP 409 errors.
A current-generation lookup with no record returns HTTP 404. None of these
responses authorizes execution. After a change, typed writes also require
explicit replica, generation and digest headers. A complete rollback of all
evidence together may be impossible to detect.
