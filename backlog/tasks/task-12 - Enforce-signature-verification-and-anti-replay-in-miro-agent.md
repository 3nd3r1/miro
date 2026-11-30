---
id: TASK-12
title: Enforce signature verification and anti-replay in miro-agent
status: Done
assignee:
  - '@agy'
created_date: '2026-11-27T12:51:00Z'
updated_date: '2026-11-30T13:05:00Z'
labels: []
milestone: m-2
dependencies:
  - TASK-10
priority: high
type: feature
ordinal: 3000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Offline sites cannot trust wall-clock time or reach external key servers. The site agent must verify hub ed25519 manifest signatures before importing or activating anything, rely on Nix signature enforcement during closure import, reject replayed or stale sequence numbers, sign outbound status bundles with its site key, and report every rejection back to the hub.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 `miro-agent` verifies `manifest.sig` against the configured hub ed25519 public key and rejects unsigned, invalid-signature, or unknown-key bundles without installing models or importing closures
- [x] #2 `miro-agent` imports Nix closures with `nix copy --from` without `--no-check-sigs` so Nix enforces `require-sigs = true` against site trusted public keys
- [x] #3 `miro-agent` rejects replayed or stale bundles whose sequence number is at or below `last_applied_sequence` (while keeping re-runs idempotent for the already-applied bundle) and records every rejection as a rollout event
- [x] #4 `miro-agent` signs `status.json` into `status.sig` with the site ed25519 private key when writing `status-out/`
- [x] #5 Go unit tests cover unsigned, bad-signature, unknown-key, and replay rejection reporting plus signed status emission, and `make check` and `nix build .#miro-agent` pass
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add --hub-pub-key (MIRO_HUB_PUB_KEY) and --site-key (MIRO_SITE_KEY) flags/config to miro-agent and load both keys up front in Reconcile.
2. Switch bundle verification in classifyCandidates to bundle.VerifySigned so unsigned, invalid-signature, and unknown-key bundles are rejected and reported without installing models or importing closures.
3. Remove --no-check-sigs from importClosure so nix copy --from enforces site Nix require-sigs.
4. Track active applied bundles in AgentState so already-applied bundles still in inbound/ remain idempotent while replayed/stale bundles (seq <= last_applied_sequence) are rejected and recorded as rollout events.
5. Sign status-out/ using status.WriteSignedDir with the site private key, update and expand cmd/miro-agent unit tests, and verify with make check and nix build .#miro-agent.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Added --hub-pub-key and --site-key to miro-agent, switched to bundle.VerifySigned, removed --no-check-sigs from nix copy --from, enforced monotonic sequence anti-replay with idempotent ActiveApplied tracking, and signed status-out/ with status.WriteSignedDir. Verified with make check and nix build .#miro-agent.
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Enforced hub manifest signature verification, Nix store signature verification (no --no-check-sigs), monotonic sequence anti-replay with idempotent handling for already-applied bundles, and site-signed status bundles in miro-agent. Verified with unit tests, golangci-lint (0 issues), and nix build .#miro-agent.
<!-- SECTION:FINAL_SUMMARY:END -->
