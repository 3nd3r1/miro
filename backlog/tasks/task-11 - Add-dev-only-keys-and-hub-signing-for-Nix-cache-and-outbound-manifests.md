---
id: TASK-11
title: Add dev-only keys and hub signing for Nix cache and outbound manifests
status: Done
assignee:
  - '@agy'
created_date: '2026-11-27T12:51:00Z'
updated_date: '2026-11-30T13:02:00Z'
labels: []
milestone: m-2
dependencies:
  - TASK-10
priority: high
type: feature
ordinal: 2000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
To sign outbound deliveries and verify returning site reports in development and VM tests, the repo needs clearly marked dev-only keys under keys/dev/ and hub CLI support to sign Nix binary cache paths and manifest.sig on export while verifying status.sig on import.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `keys/dev/` contains dev-only Nix binary cache keypair, hub ed25519 keypair, and `site-a` ed25519 keypair with a README clearly marking them insecure and dev-only
- [x] #2 `miro export` signs exported Nix binary cache store paths with the hub Nix signing key and writes `manifest.sig` with the hub ed25519 private key
- [x] #3 `miro import-status` verifies `status.sig` against the configured site ed25519 public key and rejects unsigned, tampered, or unknown-key status bundles without modifying hub state
- [x] #4 Go unit tests cover signed export assembly, signed status import, and rejection of unsigned, tampered, or wrong-key status bundles, and `make check` and `nix build .#miro` pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Generate dev-only Nix binary cache keypair (miro-dev-1), hub ed25519 keypair, and site-a ed25519 keypair under keys/dev/ with a README clearly marking them insecure and dev-only.
2. Update miro export to require hub ed25519 private key (--hub-key / MIRO_HUB_KEY) and Nix signing key (--nix-key / MIRO_NIX_KEY), signing exported binary cache paths via file://...?secret-key= and writing manifest.sig.
3. Update miro import-status to verify status.sig against the configured site public key (--site-key or --site-keys-dir) and reject unsigned, tampered, or unknown-key status bundles without modifying hub state.
4. Update and expand Go unit tests in cmd/miro, then verify with make check and nix build .#miro.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Generated dev-only keys under keys/dev/ (miro-dev-1 Nix cache keypair, hub and site-a ed25519 keypairs, README). Updated miro export to sign Nix cache via secret-key= and write manifest.sig, and miro import-status to verify status.sig via --site-key or --site-keys-dir without mutating state on rejection. Verified with make check and nix build .#miro.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added insecure dev-only keypairs under keys/dev/ and wired signing/verification into miro export (--hub-key, --nix-key) and miro import-status (--site-key, --site-keys-dir). Verified with Go unit tests, golangci-lint (0 issues), and nix build .#miro.
<!-- SECTION:FINAL_SUMMARY:END -->
