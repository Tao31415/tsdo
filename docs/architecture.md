# Architecture

T16 runs a local service per replica. One-time pairing, roster exchange
and operation replication each have their own Tailcat listener. A
[nearby window](#nearby-pairing) adds a temporary listener on demand. Released v0.1.4
uses Tailscale.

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
  |  group: replica proof + roster + join recovery                |
  |  api: Web, CRUD, SSE, group management, status, shutdown     |
  |  netx: Tailcat pairing, verification, authorized sync         |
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
| `internal/group` | Serialized group creation, signed multi-member records, one-time invitations, result retention, recovery and public status |
| `internal/netx` | Local metadata, private Tailcat identities, peer verification and transport |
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

## Replication engine

The engine starts with the local API. A background cycle starts group
listeners independently of loopback startup. Offline editing never waits for
relay discovery. Pairing and recovery use a dedicated, time-bounded client.

1. When B missed the admission of C, C contacts B using the verification
   address in the signed directory. B checks the extension against its
   trusted administrator. Saving the roster wakes the engine and refreshes
   local clients. A can stay offline throughout this exchange.
2. The engine schedules up to four member cycles concurrently. Each cycle
   compares vector clocks and overlapping log prefixes, pulls missing pages
   and pushes back operations the peer lacks. [Gap repair](protocol.md#vector-clocks)
   reads the sender's log. After a successful cycle `OnLocalOp` can push
   subsequent edits immediately.
3. [`core.ReceiveOps`](../internal/core/core.go#L241-L357) checks the entire
   batch for conflicting versions of a sequence before writing. Matching
   copies are idempotent. Early arrivals wait in memory until their gap
   closes. A detected conflict blocks the affected direct peer while other
   members and local editing remain available.

The signed member ID identifies a contact. `/group` includes idle members,
`/sync/status` tracks direct contact by member ID and `/nodes` aggregates
the original writers from the log. A forwarded writer has no authority
by virtue of appearing in history.

## Administrator transfer

The [local handler](../internal/api/group.go) verifies the selected peer
over a fresh Tailcat verification connection before starting or accepting.
The [store](../internal/group/handoff.go) then rechecks the displayed
group, roster version, full member ID and request under the same lock as
admissions and removals. Preparation closes the nearby window, invalidates
unused invitations and freezes membership changes. It does not pause
operation replication. Only the two participants exchange pending decisions.

| Durable state | Who can change membership | Recovery |
| --- | --- | --- |
| A has offered, B has yet to decide or its decision is in transit | Neither | A can still cancel. A processes a decline by closing the request. |
| A has written the release | Neither | Both directories must be retained. Reconnection resends the same release. |
| B has written its receipt and new roster | B | A remains unable to administer or leave until it verifies the matching succession. |

Each participant persists the last sequence for its counterpart on this
roster. A stale verification reply cannot clear consent or reopen a canceled
offer. Accepted transfers take one roster version without reordering members.
Historical removals retain their original signer. Verification continues
while the user pauses todo exchange.

[Succession checks](../internal/group/succession.go) keep the last verified
roster in place during an incomplete exchange. A signed suffix is associated
with its sender locally. A verified fork retains the competing receipt and,
when both branches are ahead of local trust, the signed public roster needed
to verify it. The local API exposes only status flags. User pauses remain
independent. The store cancels affected data leases under its lock and
notifies the engine and UI after unlocking. Verification can still relay
evidence. See [handoff history](protocol.md#handoff-history).

[Result delivery](../internal/group/result.go) stays with the original
issuer. A lost final reply can be reconciled by a signed response that
the result is gone. The successor can explicitly replace a stranded
registration after the applicant discards an unresolved first redemption.
The local replica retains a proof-signed public reference to that attempt.
It must prove possession again for the exact replacement. See the
[protocol](protocol.md#administrator-transfer).

## Device removal and local departure

[Membership](../internal/group/revoke.go) and the log advance independently.
The administrator removes one member and its private directory entry in
the same write. A retained, individually signed removal binds that identity
to its admission and removal versions. Remaining members can forward a
newer signed roster even when the recipient missed intermediate versions.
An old member can receive only its own removal through verification.

Each transfer has a cancellable lease. The [engine](../internal/sync/engine.go)
orders the final local merge against membership changes under the store
lock. The [transport](../internal/netx/verify.go) invalidates grants, closes
idle and active TCP connections and interrupts outbound work after the
lock is released. Detached routes have a short grace period for TCP close
packets. The application has already stopped using them. A signed removal
affects the direct peer. Operations previously received from it remain in
the log and can be relayed with the same source sequence numbers.

A local departure signs the last affiliation, including any removal proof,
then discards the member key, private peer directory and pending delivery.
The signed roster and independent replica proof remain available for
future identity checks. The replica starts independently after a restart.
See the [local and verification protocols](protocol.md#device-removal).

## Returning to the original group

[Re-pairing](../internal/group/rejoin.go) uses the same admission path for
an invitation and an approved nearby application. A returning directory
checks the original administrator and signed roster ancestry. Ordinary
admission requires a verified removal of the previous identity. If it is
still listed, the administrator can select the exact old ID when issuing a
private invitation or approving a nearby request. The original proof key
signs the application including this target. It cannot open a replication
channel on its own.

[Replacement](../internal/group/revoke.go) stages the old identity's
removal, drops its directory entry and confirmations, then appends the new
member in admission order. The issuer publishes the signed roster and
receipt together. Both changes occupy the same version. Verification
reconstructs each admission, including a successor that has since been
removed, and checks that a replacement preserves the node and replica
proof. [Confirmation history](../internal/group/ack.go) commits to both
facts at that version. Only members admitted earlier can confirm it.

While the result is uncertain, the [local application](../internal/group/join.go)
preserves the disconnected affiliation in the same atomic record. A rejection
or cancellation restores it. Successful admission keeps local pause choices,
discards the old membership material and leaves the operation log untouched.
A signed local record of detected peer conflicts survives removal, departure
and restart. A new application cannot clear that record. See the
[rejoin protocol](protocol.md#rejoining-the-original-group).

## Confirming a removal

The [group store](../internal/group/ack.go) signs a member's confirmation
only when preparing a presentation from the persisted roster. While any
new removal is disconnecting old links outside the store lock, other
presentations can carry existing receipts but cannot sign new ones.
A restart drops all old links. The next presentation can safely complete
a missing receipt. Each member saves its own receipt before sending it.

A [verification exchange](../internal/group/sync.go) can carry another
member's original signature. The administrator checks it against the
exact removal and membership history through the reported version.
Only the group record retains these receipts. The log, ordinary invitations
and expiring redemption results do not carry them. Removing a signer
retires that member's progress while preserving admission and removal
evidence for other members' earlier receipts. See the
[wire and local views](protocol.md#roster-confirmations).

## Local sync pauses

The [group store](../internal/group/pause.go) saves a signed local preference
in `group.json`, separately from the shared roster. The global flag and the
set of paused replica proofs survive roster updates and receipt confirmation.
Only the member ID selected from the current roster can change a peer setting.
A forwarded operation retains its original author regardless of the setting.

The engine reserves a transfer for each outbound cycle or immediate push.
The sync listener does the same for each authenticated inbound request before
reading the body. Pausing closes admission, cancels matching work and waits
for it to finish outside the membership lock. A blocked request cannot resume
after the user lifts the pause. Periodic [roster verification](../internal/netx/verify.go)
continues over its own tunnel, even when both replicas pause all transfers.
See the [local API](protocol.md#sync-pauses).

## Build variants

Both build tags use Tailcat. The full and lite names remain for the
existing updater and packaging until T23. Neither contacts a system
daemon or initializes tsnet. Old peer overrides cannot select destinations.

## State layout

```
<state-dir>/
  state.json        node ID and creation time
  ops/              append-only log, one file per node
  logs/server.log   detached server output
  tsnet/            legacy state left untouched during startup and edits
  group.json        group state, local pauses, pending delivery or retained results
  group/replica.key private proof for this original replica
  tailcat.json      private service and per-peer client keys, PSKs, port and DERP region
  start.lock        transient spawn coordination
  server.lock       per-start routing ID and lifetime OS lock
  remove.lock/      transient exclusion during directory removal
```

## Group records and permissions

On explicit creation the daemon generates an Ed25519
proof key and a separate member key, signs the initial version 1 roster
and binds it to this replica's operation origin. A successful ordinary
redemption publishes a version 2 or later roster with one public proof and
member identity per replica. The public status contains the group ID, version,
role and public member identifiers. The operation origin, proof and local
routing ID each have distinct purposes. None of them alone grants authority.

The [record reader](../internal/group/record.go) verifies the format,
origin, signature and local keys before exposing membership. The first
save installs the proof before publishing the roster. Later changes replace
only the roster file. A partial pair, a symlink or an unknown record blocks
group actions and deletion. A recognized end record retains the proof and
drops the former member's signing seed. A new group gets a fresh ID and
member key. Losing both records is indistinguishable from an old standalone
directory. Full directory cloning and rollback are unsupported.

The [loopback router](../internal/api/api.go) applies
[instance binding](protocol.md#local-instance-binding). The
[transport](../internal/netx/tailcat.go) stores a distinct key pair and
pre-shared key for each persistent service. Outbound verification and sync clients
also get distinct keys per peer. Reusing a listener identity as a client
can displace its registration on the same relay.

The administrator signs a commitment per member to its two private
addresses and tunnel port. [Membership verification](../internal/group/sync.go)
checks the signed directory against the trusted administrator, local member
key, replica proof and stored service addresses. Each request binds a
fresh challenge, recipient and both client keys to a member signature.
The roster must match or preserve the verified admission, removal and
administrator history. An older
verified member must obtain the current roster and repeat verification.

The [authorization check](../internal/netx/verify.go) compares the WireGuard
peer key to the grant and re-reads the signed local roster on each sync
request. Verification and pairing have no routes to the operation log.
The [integration tests](../internal/netx/tailcat_test.go) exercise all
three services through a private relay.

## Nearby pairing

The [discovery service](../internal/discovery/mdns.go) opens IPv4 mDNS sockets
only during a scan or a window. It emits PTR, SRV and TXT records for a
temporary Tailcat endpoint. A local browse returns opaque IDs. No API accepts
an arbitrary LAN destination. The optional `TSDO_MDNS_INTERFACE` restricts
discovery to one named adapter. Tests use loopback.

A [disposable Tailcat service](../internal/netx/nearby.go) accepts only an
application commitment and checks from the same WireGuard client. This
public service uses new keys and no shared secret. It cannot serve the
operation log or issue an ordinary invitation. Approval is local to the
administrator. On approval the selected client learns the private pairing
endpoint and signed public roster. The applicant checks the relay against
its own map before sending private service addresses over the pairing tunnel.
The permanent services keep their distinct keys and pre-shared secrets.

The [group store](../internal/group/nearby.go) serializes expiry, cancellation,
approval and the final roster write. Only a matching request may proceed.
The [local and tunnel handlers](../internal/api/nearby.go) use the existing
durable join and receipt protocol. Closing the window withdraws its mDNS
record and retires the disposable service. Reconnection never reopens it.

## Ordinary invitation flow

[Replacement invitations](protocol.md#rejoining-the-original-group) use
the same flow with a mandatory target selected before issuance.

The [group handlers](../internal/api/group.go) accept one JSON object with no
extra or repeated fields. [Unused invitations](../internal/group/invite.go)
exist as hashes in the issuing process only. Old development copies of
`invitations.json` are ignored. Restart, cancellation or a roster change
invalidates unused invitations.

1. The [applicant](../internal/group/join.go) validates the signed invitation.
   It saves a proof-signed standalone record (format 3) with the original
   signed roster, issuer address, invitation ID and a fresh member seed before
   sending any request. The invitation secret is omitted. The separate
   replica proof survives a rejected or explicitly abandoned application.
2. Under one mutex the issuer checks the roster version, active invitation,
   expiry, origin and both identities. One atomic replacement of `group.json`
   publishes the next signed roster and [receipt](../internal/group/result.go).
   The version change consumes the invitation. Later roster changes retain earlier
   unconfirmed receipts with their original timestamps and roster versions.
3. The applicant verifies the issuer, exact roster change and application.
   A single write installs membership (format 2) with a pending acknowledgment.
   Only then does it confirm receipt. A restart resumes either retrieval or
   confirmation. Neither path redeems the invitation a second time.
4. The [delivery protocol](protocol.md#result-recovery) verifies possession of
   both local keys on a fresh challenge. Confirmation or 24 hours from
   redemption removes only that result. The daemon sweeps on startup and at
   the next deadline. Delivery also checks expiry under the group lock.

A sole administrator must confirm the displayed group and version before
ending the group. A multi-member administrator cannot end it directly.
Unresolved applications block deletion until resolved or explicitly
discarded. Delivery does not authorize sync. T05 checks both members
against a trusted current roster before any exchange of operations.


`Core.Origins` reads operation records directly for historical source details.
