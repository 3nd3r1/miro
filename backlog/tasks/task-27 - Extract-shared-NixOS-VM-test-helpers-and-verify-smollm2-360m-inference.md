---
id: TASK-27
title: Extract shared NixOS VM test helpers and verify smollm2-360m inference
status: Done
assignee:
  - '@agy'
created_date: '2026-12-01T12:34:00Z'
updated_date: '2026-12-01T12:48:00Z'
labels: []
milestone: m-6
dependencies: []
priority: high
type: feature
ordinal: 14000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
The upcoming multi-site demo E2E test (e2e-demo) needs both site-a and site-b running offline VMs with smollm2-360m (v1) and qwen25-05b (v2). Today nix/tests/e2e.nix inlines all site-a VM configuration, and smollm2-360m has not yet been booted and evaluated under llama-cpp in an offline NixOS VM.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 Shared offline site VM base helper in nix/tests/ removes duplicated QEMU/air-gap boilerplate across site-a and site-b test nodes while keeping site-a-smoke and e2e-loop passing
- [x] #2 smollm2-360m-instruct-q8_0.gguf is verified booting and serving deterministic temperature-0 chat completions under llama-cpp in an offline NixOS VM
- [x] #3 An eval suite verified to pass deterministically on smollm2-360m (either evals/basic.json or a documented v1 smoke suite if needed) is confirmed before wiring the multi-site demo
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Extract shared NixOS VM test helpers (mkOfflineSite and mkHub) into nix/tests/common.nix to remove duplicated QEMU/air-gap boilerplate.
2. Refactor nix/tests/smoke.nix and nix/tests/e2e.nix to use nix/tests/common.nix.
3. Verify smollm2-360m-instruct-q8_0.gguf booting and serving deterministic temperature-0 chat completions under llama-cpp in an offline site-b NixOS VM, and test evals/basic.json cases against it (adding a documented v1 eval suite only if basic.json fails on smollm2-360m).
4. Run nix flake check to confirm site-a-smoke and e2e-loop remain green.
<!-- SECTION:PLAN:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Extracted shared NixOS VM test helpers (mkOfflineSite and mkHub) into nix/tests/common.nix and refactored nix/tests/smoke.nix and nix/tests/e2e.nix to use them. Verified smollm2-360m-instruct-q8_0.gguf in an offline site-b NixOS VM under llama-cpp at temperature 0: evals/basic.json failed simple-math (model refuses arithmetic), so added evals/smoke-v1.json (capital-france and capital-japan) and verified 2/2 deterministic pass ('Paris', 'Tokyo'). Confirmed make check and nix flake check (site-a-smoke, e2e-loop) pass.
<!-- SECTION:FINAL_SUMMARY:END -->
