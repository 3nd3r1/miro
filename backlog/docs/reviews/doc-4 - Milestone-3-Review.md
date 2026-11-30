---
id: doc-4
title: Milestone 3 Review
type: guide
created_date: '2026-11-30T13:44:00Z'
updated_date: '2026-11-30T13:44:00Z'
---
Milestone `m-3` (Rollback) is complete. All four tasks (`TASK-15` through `TASK-18`) passed. The repo still has zero external Go dependencies in [go.mod](../../../go.mod), passes `golangci-lint` with 0 issues, has 73.7% to 74.7% unit test coverage per package, and passes `nix flake check` with the signed + rollback two-VM `e2e-loop` completing in 152.12 seconds.

## What changed in m-3

- [cmd/miro-agent/state.go](../../../cmd/miro-agent/state.go) and [cmd/miro-agent/agent.go](../../../cmd/miro-agent/agent.go):
  - Persists `PendingRollout` (previous known-good system path, generation, model SHA-256, and target bundle metadata) to disk before `activateSystem` runs, falling back to `/run/current-system` when the system profile symlink is unavailable on first run.
  - Recovers unfinished `PendingRollout` records on startup by probing target health and either committing or rolling back to the recorded previous system.
  - Gates bundle commit on per-bundle `waitForHealth` after activation; activation or health-check failures automatically roll back the NixOS system profile and generation, confirm recovery health, keep `last_applied_sequence` unchanged, record `rolled_back` (or `rollback_failed`) with the failure reason, and emit a signed status bundle.
  - Tracks failed bundles in `AgentState.FailedBundles` so reruns with a broken bundle still in `inbound/` do not flap, while newer higher-sequence bundles apply normally.
- [cmd/miro/hub.go](../../../cmd/miro/hub.go):
  - `miro import-status` clears exported bundles from `pending_bundles` on terminal rollout outcomes (`rolled_back`, `rollback_failed`, `failed`, `rejected`) as well as `sequence <= last_applied_sequence`.
  - `miro status` text output displays a `rollout:` line with the latest non-applied outcome and reason while preserving full `rollout_events` in `--json`.
- [nix/tests/e2e.nix](../../../nix/tests/e2e.nix):
  - Adds `site_a_v3_broken` (missing model SHA-256 so `llama-cpp` fails health checks within the 25s timeout) and verifies signed seq=2 delivery, automatic rollback to healthy v2 serving `/health` and `/v1/chat/completions`, no-flap `miro-agent.service` rerun, signed status return to hub, and `miro status` displaying desired seq=2, actual seq=1 healthy, pending none, and the rollback reason.

## Verification

Commands run on commit `cfa995d`:

```sh
nix-shell --run "make check"
nix-shell --run "go test -cover ./..."
nix flake check --print-build-logs
```

Results:

- `golangci-lint run ./...`: 0 issues.
- Unit tests: `cmd/miro` 73.7%, `cmd/miro-agent` 74.4%, `internal/bundle` 74.7%, `internal/status` 74.6%.
- `nix flake check`: `site-a-smoke` and `e2e-loop` both passed (`e2e-loop` test script completed in 152.12s).

## Still not built yet

- Deterministic eval gate runner and rollback on eval failure (`m-4`).
- Multi-site fleet and `miro serve` dashboard (`m-5`).
- Full multi-site demo E2E scenario (`m-6`) and docs (`m-7`).
- Generation and model GC.
