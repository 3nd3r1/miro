---
id: TASK-28
title: Add multi-site demo scenario nixosTest (e2e-demo) under nix flake check
status: Done
assignee:
  - '@agy'
created_date: '2026-12-01T12:35:00Z'
updated_date: '2026-12-01T12:57:00Z'
labels: []
milestone: m-6
dependencies:
  - TASK-27
priority: high
type: feature
ordinal: 15000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Milestone m-6 requires a NixOS VM test under nix flake check running the full multi-site demo scenario from PROJECT.md: a hub VM targeting two air-gapped site VMs (site-a and site-b) at model v2 where site-a passes the eval gate, site-b fails the eval gate and rolls back to v1, the hub dashboard reflects both sites accurately, and a replayed older bundle is rejected on site-a.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 nix/tests/demo.nix defines a 3-VM nixosTest (hub, air-gapped site-a, air-gapped site-b) wired as checks.x86_64-linux.e2e-demo in flake.nix, verifying both sites have lo-only networking, require-sigs = true, and distinct per-site ed25519 keys
- [x] #2 Test establishes baseline v1 (smollm2-360m) on site-a and site-b via signed seq=1 bundles, then targets both at v2 (qwen25-05b, seq=2) where site-a passes eval and commits v2 while site-b fails eval and automatically rolls back to healthy v1
- [x] #3 Courier carries signed status bundles from both sites to hub; miro import-status verifies each via --site-keys-dir and miro serve (/ HTML and /api/status JSON) shows site-a In Sync on v2 (Healthy) and site-b Rolled Back on v1 (Healthy, with eval-failure reason and zero pending bundles)
- [x] #4 Replaying the older validly-signed seq=1 bundle to site-a is rejected without leaving v2, and returning updated status shows the rejected rollout event on the hub dashboard
- [x] #5 make check and nix flake check (site-a-smoke, e2e-loop, e2e-demo) pass cleanly with staging courier bundles removed from $out
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Create nix/tests/demo.nix using nix/tests/common.nix with 3 booted VMs (hub, air-gapped site-a, air-gapped site-b) and 4 target generation closures (v1 smollm2-360m and v2 qwen25-05b for each site).
2. Wire checks.x86_64-linux.e2e-demo in flake.nix.
3. Implement the full demo scenario in demo.nix: verify air-gap/require-sigs/distinct keys, deliver v1 (seq=1, smoke-v1) to both sites, deliver v2 (seq=2) with basic.json to site-a (passes) and failing.json to site-b (rolls back to healthy v1), verify hub import-status and miro serve (/ HTML and /api/status JSON) per-site state, replay seq=1 to site-a and verify rejection on site-a and hub dashboard, and clean up courier staging from $out.
4. Run make check and nix flake check (site-a-smoke, e2e-loop, e2e-demo) to verify everything passes.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added nix/tests/demo.nix and wired checks.x86_64-linux.e2e-demo in flake.nix. The 3-VM nixosTest (hub, air-gapped site-a, air-gapped site-b) verifies lo-only networking, require-sigs = true, and distinct per-site ed25519 keys; establishes baseline v1 (smollm2-360m, seq=1, smoke-v1) on both sites; rolls out v2 (qwen25-05b, seq=2) where site-a passes evals/basic.json and commits v2 while site-b fails evals/failing.json and automatically rolls back to healthy v1; verifies miro import-status --site-keys-dir and miro serve (/ HTML per-site cards and /api/status JSON); replays the validly-signed seq=1 bundle to site-a and verifies rejection on both site-a and hub dashboard; and removes all staging courier bundles from $out. Verified with make check and nix flake check (site-a-smoke, e2e-loop, e2e-demo).
<!-- SECTION:FINAL_SUMMARY:END -->
