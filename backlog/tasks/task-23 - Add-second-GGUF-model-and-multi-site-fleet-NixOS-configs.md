---
id: TASK-23
title: Add second GGUF model and multi-site fleet NixOS configs
status: To Do
assignee: []
created_date: '2026-12-01T10:56:00Z'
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
- [ ] #1 nix/models.nix defines a second small CPU-friendly GGUF model via hub-side fetchurl (never referenced inside site NixOS closures)
- [ ] #2 keys/dev/ includes dev-only ed25519 keypairs for site-b and site-c, documented as insecure in keys/dev/README.md
- [ ] #3 nix/sites/ defines air-gapped NixOS configurations for site-a, site-b, and site-c on distinct models and/or inference versions, wired into flake.nix nixosConfigurations
- [ ] #4 All three nixosConfigurations (site-a, site-b, site-c) build cleanly with nix build without referencing model files in /nix/store
<!-- AC:END -->
