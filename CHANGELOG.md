# Changelog

All notable changes to this project are documented here. The format is based
on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## [Unreleased]

### Changed

- TUI now uses a responsive two-panel layout (lists / todos) with rounded
  borders, a fixed header/footer and a bounded body height that never exceeds
  the terminal. The nodes view uses the same panel style.

### Added

- Origin metadata (Tailscale IP, hostname, account, platform and local
  username) on every op, replicated with the op log and exposed via
  `GET /nodes`; TUI (`n`) and web UI show known machines and each todo's last
  writer.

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
