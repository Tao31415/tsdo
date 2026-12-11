# Changelog

All notable changes to this project are documented here. The format is based
on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Added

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
