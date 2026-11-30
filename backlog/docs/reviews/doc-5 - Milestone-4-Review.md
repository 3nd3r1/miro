---
id: doc-5
title: Milestone 4 Review
type: guide
created_date: '2026-11-30T14:40:00Z'
updated_date: '2026-11-30T14:41:00Z'
---
Milestone `m-4` (Eval gate) is complete. All four tasks (`TASK-19` through `TASK-22`) passed. The repo still has zero external Go dependencies in [go.mod](../../../go.mod), passes `golangci-lint` with 0 issues, has 74.6% to 86.9% unit test coverage per package, and passes `nix flake check` with the two-VM `e2e-loop` completing in 217.18 seconds.

## What changed in m-4

- [internal/eval/eval.go](../../../internal/eval/eval.go) and [evals/](../../../evals/basic.json):
  - Added stdlib-only JSON eval suite schema (`Suite`, `Case`, `Result`, `CaseResult`), validation, and `HTTPRunner` posting to `/v1/chat/completions` with `temperature: 0` and evaluating substring (`contains`) and regex (`regex`) expectations against `pass_threshold`.
  - Added deterministic sample suites `evals/basic.json` (`capital-france` + `simple-math`) and `evals/failing.json`.
- [internal/bundle/bundle.go](../../../internal/bundle/bundle.go), [internal/status/status.go](../../../internal/status/status.go), and [cmd/miro/](../../../cmd/miro/hub.go):
  - Added optional checksummed `eval_file` to `bundle.Manifest` and verification in `bundle.Verify` (catching missing/truncated suites as `ErrIncomplete` and tampered suites as `ErrCorrupt`).
  - Added `EvalResult` to `status.Bundle` and hub `ActualState`, `--eval <path>` flag to `miro export`, and an `eval:` summary line in `miro status` text output while preserving full `eval_result` in `--json`.
- [cmd/miro-agent/agent.go](../../../cmd/miro-agent/agent.go), [cmd/miro-agent/state.go](../../../cmd/miro-agent/state.go), and [nix/modules/agent.nix](../../../nix/modules/agent.nix):
  - Wired eval gate execution after `waitForHealth` succeeds and before committing (and during crash recovery when present), with automatic rollback on eval failure or error, per-case failure logging, persisted `LastEvalResult`, and no-flap tracking.
  - Exposed `miro.agent.inferenceUrl` and `miro.agent.evalTimeout` NixOS module options.
- [nix/tests/e2e.nix](../../../nix/tests/e2e.nix):
  - Runs `evals/basic.json` on `seq=1` (`site_a_v2`) and verifies passing eval commit + hub status display.
  - Runs `evals/failing.json` on `seq=3` (`site_a_v4_bad_eval`, healthy server) and verifies eval-gate failure triggers automatic rollback to `v2`, no-flap `miro-agent.service` rerun, and hub status showing failing eval summary, rollback reason, and `pending: none`.

## Verification

Commands run on commit `3ecc25d`:

```sh
nix-shell --run "make check"
nix-shell --run "go test -cover ./..."
nix flake check --print-build-logs
```

Results:

- `golangci-lint run ./...`: 0 issues.
- Unit tests: `cmd/miro` 74.7%, `cmd/miro-agent` 74.7%, `internal/bundle` 75.7%, `internal/eval` 86.9%, `internal/status` 74.6%.
- `nix flake check`: `site-a-smoke` and `e2e-loop` both passed (`e2e-loop` test script completed in 217.18s).

## Still not built yet

- Multi-site fleet (`site-b` / `site-c`) and `miro serve` dashboard (`m-5`).
- Full multi-site demo E2E scenario (`m-6`) and docs (`m-7`).
- Generation and model GC.
