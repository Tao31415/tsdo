# Changelog

All notable changes to this project are documented here. The format is based
on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Fixed

- A terminal that enters read-only protection now blocks existing edit and
  deletion prompts. The deleted-item and device views keep inspection
  available and hide actions that cannot be performed.
- Administrators now see why they must transfer control before leaving
  even when all other members are offline. The CLI directs the last
  administrator to the separate end-group confirmation.

### Added

- The T23 candidate keeps a single full program per platform. Existing
  v0.1.4 full installations retain their asset name. Lite users need to
  manually install full and select the original state directory. Review
  the [migration steps](README.md#move-a-v014-replica-to-tailcat) before
  explicitly converting each offline replica. Candidate acceptance is pending.
- T10 limits outgoing sync to four peers at a time, coalesces bursts of
  edits and backs off separately for each unavailable peer. A restarted
  peer can receive changes again even if it never initiates a connection.
- T22 checks ownership, shutdown, group role and handoff progress before
  deleting a replica. Members can uninstall locally without changing the
  remote roster. `--keep-data` preserves identity and unfinished handoffs.
  After a member restarts, a transfer uses the newly verified connection.

- T20 resumes a disconnected migration after restart. The original request
  can finish within its grant or fetch an existing receipt. Local cancellation
  works offline and identifies a possible remaining registration. After expiry
  both devices can verify again and replace just that identity.

- T21 lets the successor of a rebuilt group verify migrations after the
  founder goes offline. A handoff closes pending reviews and unused grants.
  The original issuer keeps completed receipts until their existing deadline.

- T19 shows the verification and redemption deadlines separately in the
  CLI, TUI and Web. One private entry carries the evidence exchange and
  delivers a grant to the selected replica. Both sides recheck the decision
  before registration. A rejected move never reconnects a detached replica.

- T18 lets a verified member of the immediately preceding group bring
  offline edits into a rebuilt group. Both devices confirm before cutover.
  The CLI, TUI and Web preserve local pause settings and report interruptions.

- T17 adds explicit group rebuilding in the CLI, TUI and Web. A trusted
  member can disconnect from a lost administrator or an interrupted or
  disputed handoff and keep local edits. The old group remains independent.

- T16 lets members relay signed handoff receipts and verify several transfers
  after working offline. Missing history holds the affected peer until repair.
  Conflicting successors stop group sync across restarts. The CLI, TUI and
  Web show both states in English and Chinese.

- T15 administrator transfer in the CLI, TUI and Web. Both devices confirm.
  Reconnection resumes a released transfer, and earlier redemption receipts
  keep their original deadlines.

- T03 ordinary device invitations. Current administrators can issue signed
  five-minute invitations, joining replicas submit them through dedicated
  paste/stdin fields, and the first valid redemption adds exactly one member.
  Unused invitations expire on issuer restart.
- T04 interrupted join recovery in the CLI, TUI and Web. The original
  application can retrieve the signed result across restarts until receipt
  confirmation or 24 hours after redemption. Cleanup retains registration.
- T05 login-free Tailcat pairing, recovery and automatic two-way sync.
  Independent verification and replication listeners check the signed
  roster and client identity. Local editing remains available offline.
  The CLI, TUI and Web show peer availability in English and Chinese.
- T06 direct sync between members while the administrator is offline.
  An approved member can deliver a signed roster to an older peer. Sync
  catches up in batches, preserves relayed origins and stops on detected
  source conflicts. Device views distinguish same-name members, direct
  contacts and operation origins.
- T08 operation-origin history in the CLI, TUI and Web. `tsdo origins`
  and the TUI `o` view expose each operation's own machine snapshot. The Web
  origin marker opens the same read-only history. Legacy account and
  unclassified addresses remain unchanged, while long-lived sync and roster
  tunnel addresses and local public candidates are recorded separately.
- T07 nearby pairing in the CLI, TUI and Web. A five-minute mDNS window
  advertises an ephemeral Tailcat endpoint. Compare both screens and approve
  on the administrator before registration. Private invitations remain
  available when multicast is blocked.
- T14 lets administrators replace a specific listed identity with a private
  invitation or after comparing both nearby screens. The roster advances
  once. Pauses follow the verified directory and confirmations remain
  specific to each membership. Interrupted requests can recover the result.
- T13 re-pairing from the original directory after local departure or
  verified removal. A fresh invitation or approved nearby application
  restores sync under a new member ID. Offline edits keep their original
  sources and sequence numbers. The CLI, TUI and Web explain when an
  existing registration, missing proof or conflict prevents rejoining.
- T12 per-removal confirmations on the administrator in the CLI, TUI
  and Web. Remaining members can relay signed receipts. Confirmations
  show the actual roster version applied, survive restarts and remain
  verifiable after expired invitations and join results are cleared.
- T11 administrator removal and local leave across the CLI, TUI and Web.
  Each replica stops direct access when it receives a verified removal.
  Previously received edits keep their source and can still be relayed.
  Connection failures leave membership unconfirmed. Both states allow
  offline editing and local departure without changing the issuer's roster.
- T09 per-device and global sync pauses in the CLI, TUI and Web. Pauses
  persist on this replica. They stop two-way todo exchange while roster
  verification continues. Lifting the global pause keeps individual pauses.
- Bilingual (English/中文) CLI, TUI and web UI. Language follows the system
  locale (`LANG`/`LC_ALL`/`LC_MESSAGES`) or `TSDO_LANG`, with a `--lang` flag;
  the web UI detects `navigator.language` and offers an in-app 中/EN switch.
- Localized date display: timestamps are rendered in the viewer's local
  timezone (browser for web, host for CLI/TUI); web shows `created_at` and a
  timezone label; `Inbox` is only translated for display.
- TUI: press `A` to create a new list (previously only todo creation had a
  shortcut); the new list is selected automatically.
- Added `js-check` (`node --check`) to the Makefile `check` target and CI.

### Changed

- Due dates are now unified to UTC RFC3339 storage: `YYYY-MM-DD` means UTC
  midnight and RFC3339 offsets are converted to UTC. Locale/timezone remain
  presentation-only and are never stored in the replicated op log.
- List ordering is deterministic: lists with equal `order` and `name` are now
  tie-broken by ID, so duplicate names (e.g. two "Inbox" lists) no longer
  flicker between fetches.
- Fixed a web UI startup error where a few untranslated `t()` calls threw
  `ReferenceError` and prevented any data from loading.

## [0.1.3] - 2026-12-10

### Added

- Documented the prerequisites for first sync on a new device: the `tsdo-`
  hostname prefix (or `TSDO_PEER_PREFIX` on all nodes), at least one reachable
  online peer sharing the sync port, and clocks within 5 minutes. Updated the
  README, Chinese README and protocol doc.

## [0.1.2] - 2026-12-09

### Changed

- Simplified READMEs and moved the Chinese version to
  `docs/README.zh-CN.md`.

## [0.1.1] - 2026-12-09

### Changed

- TUI now uses a responsive two-panel layout (lists / todos) with rounded
  borders, a fixed header/footer and a bounded body height that never exceeds
  the terminal. The nodes view uses the same panel style.
- TUI priority keys are `0`–`3` (P0–P3), matching the web dropdown; the web
  UI now has a priority selector.
- Startup banner was removed after feedback.

### Added

- Origin metadata (Tailscale IP, hostname, account, platform and local
  username) on every op, replicated with the op log and exposed via
  `GET /nodes`; TUI (`n`) and web UI show known machines and each todo's last
  writer.
- Peer sync latency (`rtt_us` / `rtt_ms`) in `/sync/status`, `tsdo status`,
  the TUI header/nodes view and the web footer/nodes panel.
- Advanced sync overrides (`TSDO_PEER_PREFIX`, `TSDO_PEER_HOST`,
  `TSDO_PEER_PORT`, `TSDO_SYNC_BIND`) for hosts sharing a network namespace.

### Fixed

- CLI auto-spawned server failed with `--daemon and --foreground are mutually
  exclusive`; IPv6 peer URLs lacked brackets.

## [0.1.0] - 2026-12-09

### Added

- Initial release: local-first todo lists synced between tailnet peers.
- Append-only operation log with HLC field-level last-writer-wins and vector
  clock anti-entropy; immediate push on local changes.
- Two-process architecture: a background server owns state, CLI/TUI/web UI
  processes attach to its local API.
- CLI for add/list/done/edit/delete/restore and list management; terminal UI
  with live updates; embedded web UI with SSE.
- Two build variants: embedded `tsnet` (full) and system `tailscaled` via
  LocalAPI (`lite` build tag).
- Commands: `version`, `info`, `doctor`, `status`, `sync`, `login`, `web`,
  `stop`, `update`, `uninstall`.
- Bilingual README (English default, 中文), architecture/protocol docs,
  `install.sh`, Makefile and GitHub CI/release workflows.
