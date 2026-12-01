---
id: doc-7
title: Milestone 6 Review
type: guide
created_date: '2026-12-01T12:58:00Z'
updated_date: '2026-12-01T12:59:00Z'
---
Milestone `m-6` (E2E test) is complete. Both tasks (`TASK-27` and `TASK-28`) passed. `make check` passes with 0 lint issues, and `nix flake check` passes all three NixOS VM checks (`site-a-smoke`, `e2e-loop`, and `e2e-demo`), with the 3-VM `e2e-demo` test completing in 279.93 seconds and leaving zero staging courier bundles in `$out`.

## What changed in m-6

- [nix/tests/common.nix](../../../nix/tests/common.nix), [nix/tests/smoke.nix](../../../nix/tests/smoke.nix), and [nix/tests/e2e.nix](../../../nix/tests/e2e.nix):
  - Extracted shared NixOS VM test helpers (`mkOfflineSite` and `mkHub`) into `nix/tests/common.nix` to remove duplicated QEMU/air-gap boilerplate across `smoke.nix`, `e2e.nix`, and `demo.nix`.
- [evals/smoke-v1.json](../../../evals/smoke-v1.json):
  - Verified `smollm2-360m-instruct-q8_0.gguf` under `llama-cpp` in an offline `site-b` VM at temperature 0. `evals/basic.json` failed `simple-math` because `smollm2-360m` refuses arithmetic prompts, so added `evals/smoke-v1.json` (factual `capital-france` and `capital-japan` prompts) and verified 2/2 deterministic pass (`'Paris'`, `'Tokyo'`).
- [nix/tests/demo.nix](../../../nix/tests/demo.nix) and [flake.nix](../../../flake.nix):
  - Added a 3-VM `nixosTest` (`hub`, air-gapped `site_a`, air-gapped `site_b`) wired as `checks.x86_64-linux.e2e-demo`.
  - Verifies both sites have `lo`-only networking, `require-sigs = true`, hub-only Nix trust, and distinct per-site ed25519 keys.
  - Establishes baseline v1 (`smollm2-360m`, `seq=1`, `evals/smoke-v1.json`) on both sites, then targets both at v2 (`qwen25-05b`, `seq=2`) where `site-a` passes `evals/basic.json` and commits v2 while `site-b` fails `evals/failing.json` and automatically rolls back to healthy v1.
  - Verifies `miro import-status --site-keys-dir` and `miro serve` (`/` per-site HTML cards and `/api/status` JSON) reflect `site-a` `In Sync` on v2 (`Healthy`) and `site-b` `Rolled Back` on v1 (`Healthy`, with eval-failure reason and zero pending bundles).
  - Replays the validly-signed `seq=1` bundle to `site-a`, confirming `site-a` stays on v2 and the rejected rollout event appears on the hub dashboard.
  - Removes all staging courier directories from `$out`.

## Verification

Commands run on commit `c53a95d`:

```sh
nix-shell --run "make check"
nix build .#checks.x86_64-linux.e2e-demo -L --no-link
nix flake check
ls -la "$(nix path-info .#checks.x86_64-linux.e2e-demo)"
```

Results:

- `golangci-lint run ./...`: 0 issues; all Go unit tests pass.
- `e2e-demo`: passed in 279.93s; `$out` is empty (no leftover courier bundles).
- `nix flake check`: `site-a-smoke`, `e2e-loop`, and `e2e-demo` all passed.

## Still not built yet

- Architecture doc with mermaid diagram, quickstart, and air-gap gotchas (`m-7`).
- Generation and model GC.
