---
id: TASK-23
title: Add second GGUF model and multi-site fleet NixOS configs
status: Done
assignee:
  - '@agy'
created_date: '2026-12-01T10:56:00Z'
updated_date: '2026-12-01T11:01:00Z'
labels: []
milestone: m-5
dependencies: []
priority: high
type: feature
ordinal: 10000
---

## Description

<!-- SECTION:DESCRIPTION:BEGIN -->
Miro currently defines only one offline site (site-a) and one GGUF model (qwen25-05b). Milestone m-5 needs a multi-site fleet of 2 to 3 air-gapped NixOS sites on different models and versions so the hub CLI, dashboard, and upcoming demo E2E test can manage heterogeneous sites with distinct keys and inference settings.
<!-- SECTION:DESCRIPTION:END -->

## Acceptance Criteria
<!-- AC:BEGIN -->
- [x] #1 nix/models.nix defines a second small CPU-friendly GGUF model via hub-side fetchurl (never referenced inside site NixOS closures)
- [x] #2 keys/dev/ includes dev-only ed25519 keypairs for site-b and site-c, documented as insecure in keys/dev/README.md
- [x] #3 nix/sites/ defines air-gapped NixOS configurations for site-a, site-b, and site-c on distinct models and/or inference versions, wired into flake.nix nixosConfigurations
- [x] #4 All three nixosConfigurations (site-a, site-b, site-c) build cleanly with nix build without referencing model files in /nix/store
<!-- AC:END -->

## Implementation Plan

<!-- SECTION:PLAN:BEGIN -->
1. Add smollm2-360m (HuggingFaceTB/SmolLM2-360M-Instruct-GGUF, smollm2-360m-instruct-q8_0.gguf) to nix/models.nix with pinned revision, exact byte size, and SHA-256 via hub-side fetchurl.
2. Generate dev-only ed25519 keypairs for site-b and site-c under keys/dev/ (site-b.key/pub, site-c.key/pub) and document them in keys/dev/README.md.
3. Add nix/sites/common.nix for shared air-gapped site defaults, keep nix/sites/site-a.nix on qwen25-05b, and add nix/sites/site-b.nix (smollm2-360m) and nix/sites/site-c.nix (qwen25-05b with distinct ctx-size/release tag), wiring site-a, site-b, and site-c into flake.nix nixosConfigurations.
4. Verify nix build of site-a, site-b, and site-c toplevel closures and confirm no model file paths appear in their runtime closure references.
<!-- SECTION:PLAN:END -->

## Implementation Notes

<!-- SECTION:NOTES:BEGIN -->
Verified smollm2-360m fetchurl (386404992 bytes, sha256 48ab3034d0dd401fbc721eb1df3217902fee7dab9078992d66431f09b7750201), TestDevKeysLoadCleanly for hub/site-a/site-b/site-c, nix build of site-a/site-b/site-c toplevel closures with zero .gguf store references, and make check (0 lint issues, all unit tests pass).
<!-- SECTION:NOTES:END -->

## Final Summary

<!-- SECTION:FINAL_SUMMARY:BEGIN -->
Added smollm2-360m (SmolLM2-360M-Instruct Q8_0) to nix/models.nix, generated dev-only ed25519 keypairs for site-b and site-c under keys/dev/ (documented in keys/dev/README.md and validated in TestDevKeysLoadCleanly), extracted shared offline site defaults into nix/sites/common.nix, and added site-b and site-c NixOS configurations wired into flake.nix nixosConfigurations. Verified all three site closures build cleanly without pulling GGUF weights into /nix/store and make check passes.
<!-- SECTION:FINAL_SUMMARY:END -->
