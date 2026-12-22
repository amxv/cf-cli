---
title: Changelog
description: "Release notes for cf-cli."
order: 99
category: Reference
summary: Version-by-version changes for the Cloudflare CLI.
---

This changelog tracks code and product changes in cf-cli. It intentionally skips docs-site-only updates.

## 0.1.3 — 2026-12-22

### Security

- `cf doctor` no longer prints the R2 secret access key in full. Every secret is now masked, and short ones are hidden completely.
- Errors from Logpush setup no longer repeat the R2 secret access key when Cloudflare quotes the request back.
- Logpush destination URLs hide every parameter except the account ID.

If you ran `cf doctor` with an earlier version where its output was saved or shared, replace that R2 key.

### DNS

- Added `cf dns create`, which always inserts a new record and never overwrites one.
- Added `cf dns srv` for SRV records, plus `--weight` and `--port` on `create`, `set`, and `update`.
- Added `--dry-run` to the DNS write commands to print the payload without calling Cloudflare.
- Added `--json` to `cf dns list` and `cf dns get`.
- Changed TXT and MX writes to update only an exact match: the same content for TXT, or the same priority and mail server for MX. A different value is now added alongside existing records instead of overwriting the first one.
- MX, TXT, and SRV records are always created DNS-only, and MX records accept priority 0.
- DNS commands now reject extra arguments and malformed priorities instead of ignoring them.

### Internal

- Moved the Go entrypoint to `cmd/cf`; build from source with `go build -o cf ./cmd/cf`.
- Updated Cobra to 1.10.2 and release builds to Go 1.26.
- Changed the license to Apache 2.0.

## 0.1.2 — 2026-06-24

- Changed the installer to fetch the latest release binary by default.
- Documented the release-based installation path.

## 0.1.1 — 2026-06-24

- Fixed release workflow permissions so published builds can complete correctly.

## 0.1.0 — 2026-06-24

- Imported the original Cloudflare CLI foundation.
- Added agent-friendly Cloudflare DNS automation.
- Added DNS list, get, delete, and shortcut commands.
- Added generic Cloudflare API token minting.
- Added Workers log control and recent-log workflows.
- Added R2 token helpers and logpush bootstrap helpers.
- Improved Workers log setup and R2 handling.
- Required explicit Cloudflare profile selection.
- Added a local Cloudflare profile registry.
- Added Wrangler auth switching commands.
- Reorganized the CLI into top-level product areas.
- Added a built-in CLI skill guide.
- Made `wrangler add` fail fast and show progress.
- Prepared the repository for OSS usage.
- Renamed the module and product to cf-cli.
