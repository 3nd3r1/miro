---
id: doc-6
title: Milestone 5 Review
type: guide
created_date: '2026-12-01T11:16:00Z'
updated_date: '2026-12-01T11:16:00Z'
---
Milestone `m-5` (Fleet and dashboard) is complete. All four tasks (`TASK-23` through `TASK-26`) passed. The repo still has zero external Go dependencies in [go.mod](../../../go.mod), passes `golangci-lint` with 0 issues, has 74.6% to 86.9% unit test coverage per package, builds all three offline site NixOS configurations (`site-a`, `site-b`, `site-c`) with zero GGUF files in `/nix/store`, and passes `nix flake check` with `e2e-loop` completing in 247.82 seconds.

## What changed in m-5

- [nix/models.nix](../../../nix/models.nix), [keys/dev/](../../../keys/dev/README.md), [nix/sites/](../../../nix/sites/common.nix), and [flake.nix](../../../flake.nix):
  - Added a second small CPU-friendly GGUF model (`smollm2-360m`, `SmolLM2-360M-Instruct` Q8_0, 386404992 bytes) fetched hub-side via pinned `pkgs.fetchurl`.
  - Generated dev-only ed25519 keypairs for `site-b` and `site-c` under `keys/dev/` (clearly marked insecure) and validated all dev keypairs in `TestDevKeysLoadCleanly`.
  - Extracted shared air-gapped site defaults into `nix/sites/common.nix` and wired three distinct fleet configurations into `flake.nix`: `site-a` (`qwen25-05b`, `ctx-size=2048`), `site-b` (`smollm2-360m`, `ctx-size=1024`), and `site-c` (`qwen25-05b`, `ctx-size=4096`).
- [cmd/miro/state.go](../../../cmd/miro/state.go), [cmd/miro/hub.go](../../../cmd/miro/hub.go), and [cmd/miro/hub_test.go](../../../cmd/miro/hub_test.go):
  - Added backwards-compatible `omitempty` `model_name` and `eval_suite` fields to `DesiredState` and `ExportedBundle`, plus a shared `SiteSyncStatus` classifier (`in_sync`, `rolled_back`, `failed`, `unhealthy`, `pending`, `drifted`, `reported`, `unknown`).
  - Enriched `miro status` output with model display names, eval suite names, and `contact:` import timestamps while keeping existing text/JSON consumers compatible.
  - Added 3-site fleet unit tests covering distinct per-site keys via `--site-keys-dir`, cross-site key rejection, mixed states, and legacy `state.json` loading.
- [cmd/miro/serve.go](../../../cmd/miro/serve.go), [cmd/miro/dashboard.html](../../../cmd/miro/dashboard.html), [cmd/miro/main.go](../../../cmd/miro/main.go), and [cmd/miro/serve_test.go](../../../cmd/miro/serve_test.go):
  - Implemented `miro serve [--state <path>] [--listen <addr>]` using stdlib `net/http` and embedded `html/template` with self-contained CSS (zero external JS/CSS/fonts).
  - Reloads `state.json` on each request and renders fleet summary counts plus sorted per-site cards showing desired vs actual versions, sync/drift and health badges, last contact sequence and import time, eval gate summary and case details, newest-first rollout history, pending bundles, and collapsible agent log tail.
  - Added `GET /api/status` (JSON `HubState`), `GET /healthz`, graceful context/SIGTERM shutdown, and full `httptest` coverage.
- [nix/tests/e2e.nix](../../../nix/tests/e2e.nix):
  - Runs `miro serve` on the hub VM via `systemd-run`, verifies `/healthz`, live HTML reload at `/` across both `In Sync` (`basic-smoke` passed) and `Rolled Back` (`failing-gate` eval rollback + health rollback + replay rejection) transitions, `/api/status` JSON parity, and clean `systemctl stop`.

## Verification

Commands run on commit `fb87333`:

```sh
nix-shell --run "make check"
nix-shell --run "go test -cover ./..."
for s in site-a site-b site-c; do nix build --no-link ".#nixosConfigurations.${s}.config.system.build.toplevel"; done
nix flake check --print-build-logs
```

Results:

- `golangci-lint run ./...`: 0 issues.
- Unit tests: `cmd/miro` 78.3%, `cmd/miro-agent` 74.7%, `internal/bundle` 75.7%, `internal/eval` 86.9%, `internal/status` 74.6%.
- `nix build` for `site-a`, `site-b`, `site-c`: all three built with zero `.gguf` references in runtime store closures.
- `nix flake check`: `site-a-smoke` and `e2e-loop` both passed (`e2e-loop` test script completed in 247.82s).

## Still not built yet

- Multi-site demo E2E test (`hub` + `site-a` + `site-b` upgrading simultaneously, `site-a` passing and `site-b` rolling back, dashboard verifying both, plus replay rejection on `site-a`) (`m-6`).
- Architecture doc, quickstart, and air-gap gotchas (`m-7`).
- Generation and model GC.
