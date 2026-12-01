---
id: TASK-27
title: Extract shared NixOS VM test helpers and verify smollm2-360m inference
status: To Do
assignee: []
created_date: '2026-12-01T12:34:00Z'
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
- [ ] #1 Shared offline site VM base helper in nix/tests/ removes duplicated QEMU/air-gap boilerplate across site-a and site-b test nodes while keeping site-a-smoke and e2e-loop passing
- [ ] #2 smollm2-360m-instruct-q8_0.gguf is verified booting and serving deterministic temperature-0 chat completions under llama-cpp in an offline NixOS VM
- [ ] #3 An eval suite verified to pass deterministically on smollm2-360m (either evals/basic.json or a documented v1 smoke suite if needed) is confirmed before wiring the multi-site demo
<!-- AC:END -->
