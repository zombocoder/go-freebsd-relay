# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/), and the project
uses [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.1.0] - 2026-12-06

First release: native control of relayd, combining roadmap milestones
v0.1 and v0.2.

### Added

- imsg transport over `/var/run/relayd.sock` with context cancellation,
  bounded buffers, and rejection of passed file descriptors.
- A cgo shim for ABI profile `freebsd-relayd-7.4.2024.01.15-p3/amd64`,
  with compile-time layout checks in C and Go.
- `Summary`, `Hosts`/`Host`, `Tables`/`Table`, `Relays`/`Relay`,
  `Redirects` and `Statistics`.
- Enable and disable for hosts, tables and redirects, with safe name
  resolution (`ErrAmbiguousReference`).
- `Sessions` and `WalkSessions`, `Poll`, `Reload`, `Load` and
  `SetLogVerbose`.
- Typed errors (`OpError` and sentinels), including `ErrOutcomeUnknown`
  for lost replies.
- GitHub Actions CI (Linux lint/race, FreeBSD 14.5 and 15.1 VMs with
  native, unit and integration tests), issue and PR templates,
  Dependabot, Code of Conduct and funding links.
- Unit, fuzz, sanitizer and integration tests (against a real relayd,
  with pf verification of redirects), plus binary protocol fixtures.

[Unreleased]: https://github.com/zombocoder/go-freebsd-relay/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/zombocoder/go-freebsd-relay/releases/tag/v0.1.0
