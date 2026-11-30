---
id: TASK-10
title: Add ed25519 signing and verification to bundle and status packages
status: Done
assignee:
  - '@agy'
created_date: '2026-11-27T12:51:00Z'
updated_date: '2026-11-30T12:58:00Z'
labels: []
milestone: m-2
dependencies: []
priority: high
type: feature
ordinal: 1000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Air-gapped bundles cross untrusted transfer media in both directions. Both internal/bundle and internal/status need standard-library ed25519 signing and verification primitives so sites reject unsigned, tampered, or unknown-key outbound manifests and the hub rejects unsigned or forged status bundles before mutating state.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Provide stdlib `crypto/ed25519` key generation, read, and write helpers without adding non-stdlib dependencies
- [x] #2 `internal/bundle` signs `manifest.json` into `manifest.sig` and verifies `manifest.sig` against a trusted hub public key, returning distinct errors for missing/unsigned, invalid signature, and unknown key
- [x] #3 `internal/status` signs `status.json` into `status.sig` and verifies `status.sig` against a trusted site public key on read
- [x] #4 Go unit tests cover valid signing/verification, missing signatures, tampered payloads, and wrong public keys, and `make check` passes
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add stdlib crypto/ed25519 key generation, PEM read/write, fingerprint, and JSON signature envelope sign/verify helpers in internal/bundle/signing.go.
2. Add manifest.sig signing (WriteSignedManifest / SignManifest) and trusted-key verification (VerifySigned / VerifyManifestSignature) in internal/bundle returning distinct errors ErrUnsigned, ErrInvalidSignature, and ErrUnknownKey.
3. Add status.sig signing (WriteSignedDir / SignFile) and trusted-key verification (ReadVerifiedDir / ReadVerifiedFile) in internal/status reusing the bundle ed25519 helpers and sentinel errors.
4. Add unit tests covering key round-trip, valid signing/verification, missing signatures, tampered payloads, and unknown/wrong public keys; run make check.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added stdlib ed25519 keygen/PEM I/O and detached JSON signature verification to internal/bundle and internal/status. Verified with nix-shell --run 'make check' (0 lint issues, all tests passing).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added stdlib crypto/ed25519 keypair helpers (PKCS#8/PKIX PEM) and detached signature signing/verification in internal/bundle (manifest.sig) and internal/status (status.sig), returning distinct ErrUnsigned, ErrInvalidSignature, and ErrUnknownKey errors. Verified with make check.
<!-- SECTION:FINAL_SUMMARY:END -->
