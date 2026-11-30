---
id: TASK-14
title: Verify signed delivery and rejection cases in e2e NixOS VM test
status: Done
assignee:
  - '@agy'
created_date: '2026-11-27T12:51:00Z'
updated_date: '2026-11-30T13:10:00Z'
labels: []
milestone: m-2
dependencies:
  - TASK-11
  - TASK-13
priority: high
type: feature
ordinal: 5000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone 2 is only proven when the full air-gapped VM test exercises real Nix binary cache signature enforcement (require-sigs = true), bidirectional ed25519 signatures, and rejection of tampered, untrusted, and replayed bundles.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `nix/tests/e2e.nix` exports a signed bundle from `hub` (signed Nix cache and `manifest.sig`), delivers it to offline `site-a` with `require-sigs = true`, activates `v2`, and imports the site-signed status bundle (`status.json` + `status.sig`) on `hub`
- [x] #2 The test delivers a tampered/bad-signature bundle and a replayed older-sequence bundle to `site-a`, verifying neither alters the active generation and both rejections appear in the signed status bundle returned to `hub`
- [x] #3 The test verifies `miro import-status` rejects a tampered status bundle without overwriting valid hub state
- [x] #4 `nix flake check` and `make check` pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Wire keys/dev/ into hub VM in nix/tests/e2e.nix and assert site_a runs with require-sigs = true and only the hub Nix public key.
2. Update hub export and import-status commands in nix/tests/e2e.nix to sign Nix cache and manifest.sig with dev keys and verify returning status.sig.
3. Add test stages delivering a tampered/bad-signature bundle and a replayed bundle to site_a, confirming generation stays on v2 and both rejections appear in the signed status returned to hub.
4. Add a test stage verifying miro import-status rejects a tampered status bundle without mutating hub state.
5. Run make check and nix flake check to verify all Go and NixOS VM tests pass.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Updated nix/tests/e2e.nix to test signed hub export (Nix cache + manifest.sig), site-a require-sigs = true with hub-only Nix key, partial-copy deferral, v2 activation, signed status import, tampered manifest rejection, replayed sequence rejection, and hub rejection of tampered status without state mutation. Verified with make check (0 lint issues, all unit tests passing) and nix flake check -L (all checks passed, e2e-loop finished in 59.35s).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Verified full signed air-gapped delivery loop and rejection paths (tampered manifest, replayed sequence, tampered status) in nix/tests/e2e.nix under nix flake check and make check.
<!-- SECTION:FINAL_SUMMARY:END -->
