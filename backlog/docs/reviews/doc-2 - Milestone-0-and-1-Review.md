---
id: doc-2
title: Milestone 0 and 1 Review
type: guide
created_date: '2026-11-30T08:45:00Z'
updated_date: '2026-11-30T08:46:00Z'
---
Milestones `m-0` (Skeleton) and `m-1` (One full loop) are complete and in good shape. The codebase is 3,608 lines across Go and Nix, uses only the Go standard library, passes `golangci-lint` with 0 issues, has 66.5% to 75.8% unit test coverage per package, and runs a real two-VM air-gapped courier loop under NixOS tests.

A few real edge cases turned up in the audit (noted below) that are worth handling as part of `m-2` and `m-3`. None block moving forward.

## What runs today

```mermaid
flowchart LR
    subgraph Hub["Hub (connected)"]
        SiteCfg["nix/sites/site-a.nix"]
        HubCLI["miro build / export"]
        HubState["hub state.json"]
        HubCLI --> HubState
        SiteCfg --> HubCLI
    end

    subgraph Outbound["Courier (host copy)"]
        Bundle["manifest.json + cache/ + models/"]
    end

    subgraph Site["site-a VM (no NICs, no DNS, no NTP)"]
        Inbound["transfer/inbound/"]
        PathUnit["miro-agent.path"]
        Agent["miro-agent reconcile"]
        Models["/var/lib/miro/models/sha256"]
        NixStore["local /nix/store + switch-to-configuration"]
        Llama["llama-cpp 127.0.0.1:8080"]
        StatusOut["transfer/status-out/status.json"]

        Inbound --> PathUnit --> Agent
        Agent --> Models
        Agent --> NixStore
        NixStore --> Llama
        Agent -->|GET /health| Llama
        Agent --> StatusOut
    end

    subgraph Return["Courier (host copy)"]
        StatusDir["status.json"]
    end

    HubCLI --> Bundle --> Inbound
    StatusOut --> StatusDir -->|miro import-status| HubState
```

## Real vs not built yet

Real in `m-0` and `m-1`:

- Static Go binaries (`CGO_ENABLED=0`, zero external dependencies in [go.mod](../../../go.mod)) built with `pkgs.buildGoModule` in [nix/packages.nix](../../../nix/packages.nix).
- Hub CLI in [cmd/miro/hub.go](../../../cmd/miro/hub.go): `build`, `export`, `import-status`, `status` (text and `--json`), persisted in a JSON state file with sequence numbers and pending bundle tracking.
- Outbound bundle layout and verifier in [internal/bundle/bundle.go](../../../internal/bundle/bundle.go): deterministic `manifest.json`, Nix `file://` binary cache closure, content-addressed GGUF weights under `models/<sha256>`, and checksum verification that separates incomplete copies (`ErrIncomplete`) from corrupt files (`ErrCorrupt`) and wrong targets (`ErrSiteMismatch`).
- Offline site agent in [cmd/miro-agent/agent.go](../../../cmd/miro-agent/agent.go) and [nix/modules/agent.nix](../../../nix/modules/agent.nix): `systemd.path` watches `inbound/`, defers incomplete copies, imports the Nix closure and model weights, runs `nix-env --set` plus `switch-to-configuration switch`, probes `http://127.0.0.1:8080/health`, and writes `status.json`.
- Real air-gap enforcement in [nix/sites/site-a.nix](../../../nix/sites/site-a.nix), [nix/modules/agent.nix](../../../nix/modules/agent.nix), and both VM tests ([nix/tests/smoke.nix](../../../nix/tests/smoke.nix), [nix/tests/e2e.nix](../../../nix/tests/e2e.nix)): QEMU runs with `-nic none` and `vlans = []`, `timesyncd` is off, Nix substituters are empty, and tests assert `/sys/class/net` contains only `lo`.
- Real LLM inference on CPU using Qwen2.5-0.5B-Instruct Q4_K_M fetched hub-side only ([nix/models.nix](../../../nix/models.nix)) and served via [nix/modules/inference.nix](../../../nix/modules/inference.nix).

Not built yet (scheduled for later milestones):

- Signatures and anti-replay (`m-2`): bundles and status reports are unsigned, `nix copy` runs with `--no-check-sigs`, and `require-sigs = false` is set in [nix/modules/agent.nix](../../../nix/modules/agent.nix#L91).
- Rollback on failure (`m-3`): if health checks fail after switching generations, the agent reports `healthy: false` rather than rolling back.
- Eval gate (`m-4`): no eval suite runs against `/v1/chat/completions` inside the agent yet (only the test script calls chat completions to verify llama.cpp works).
- Multi-site fleet and `miro serve` dashboard (`m-5`).
- Generation and model GC (step 8 in [PROJECT.md](../../../PROJECT.md#L63)).

## Codebase map

| Area | Files | Lines | Role |
| --- | --- | --- | --- |
| Bundle format | [bundle.go](../../../internal/bundle/bundle.go), [bundle_test.go](../../../internal/bundle/bundle_test.go) | 608 | Manifest schema, deterministic write, checksum and partial-copy checks |
| Status format | [status.go](../../../internal/status/status.go), [status_test.go](../../../internal/status/status_test.go) | 234 | Status bundle schema and atomic read/write |
| Hub CLI | [main.go](../../../cmd/miro/main.go), [hub.go](../../../cmd/miro/hub.go), [state.go](../../../cmd/miro/state.go) (+ tests) | 1,095 | `build`, `export`, `import-status`, `status` |
| Site agent | [main.go](../../../cmd/miro-agent/main.go), [agent.go](../../../cmd/miro-agent/agent.go), [state.go](../../../cmd/miro-agent/state.go) (+ tests) | 1,097 | `reconcile` loop, Nix activation, health polling, state persistence |
| Nix modules | [agent.nix](../../../nix/modules/agent.nix), [inference.nix](../../../nix/modules/inference.nix), [site-a.nix](../../../nix/sites/site-a.nix) | 265 | NixOS modules and site config |
| Packaging & tests | [flake.nix](../../../flake.nix), [packages.nix](../../../nix/packages.nix), [models.nix](../../../nix/models.nix), [smoke.nix](../../../nix/tests/smoke.nix), [e2e.nix](../../../nix/tests/e2e.nix) | 359 | Packages, model metadata, QEMU VM tests |

## How to test it yourself

1. Fast local check (lint + Go unit tests, takes ~3 seconds):

```sh
nix-shell --run "make check"
```

Expected output: `0 issues.` from `golangci-lint` and `ok` for `cmd/miro`, `cmd/miro-agent`, `internal/bundle`, and `internal/status`.

2. Inspect the Nix flake outputs:

```sh
nix flake show
```

Shows packages `miro` and `miro-agent`, `nixosConfigurations.site-a`, modules `agent` and `inference`, and checks `site-a-smoke` and `e2e-loop`.

3. Watch the live two-VM courier loop test (downloads the 469 MB Qwen GGUF on first run if not already in your Nix store, then boots `hub` and `site_a` in QEMU):

```sh
nix build .#checks.x86_64-linux.e2e-loop -L
```

What to look for in the logs:

- `site_a` boots on `v1` with only `lo` in `/sys/class/net`.
- `hub` exports `site-a-seq-0001`.
- Courier copies `cache/` and `manifest.json` without `models/` and `miro-agent` logs `deferring incomplete bundle`.
- Courier moves `models/` into place, `miro-agent.path` triggers `miro-agent.service`, and `site_a` switches to `v2` and answers `/v1/chat/completions`.
- Courier copies `status-out/` back to `hub`, and `miro status` prints `desired: seq=1`, `actual: seq=1 ... health=healthy (ok)`, `pending: none`.

4. Run all flake checks together:

```sh
nix flake check
```

## Code quality audit

Checked with `nix-shell --run "make check"` and `nix-shell --run "go test -v -cover ./..."`:

- `golangci-lint run ./...`: 0 issues under [.golangci.yml](../../../.golangci.yml) (enforces function length <= 60 lines / 40 statements, cognitive complexity <= 20, nesting <= 4, duplication <= 120, `errorlint`, `gocritic`).
- Unit test coverage: `internal/bundle` 75.8%, `internal/status` 72.2%, `cmd/miro` 71.5%, `cmd/miro-agent` 66.5%.

What is working well:

- Clean separation between domain packages (`internal/bundle`, `internal/status`) and binaries (`cmd/miro`, `cmd/miro-agent`), with `Runner` and `HealthChecker` interfaces making the binaries easy to test without root or Nix.
- Atomic temp-file write + `Chmod` + `Sync` + `Close` + `Rename` used consistently for manifests, status bundles, state JSON, and model files.
- `restartIfChanged = false` and `stopIfChanged = false` on `miro-agent.service` in [nix/modules/agent.nix](../../../nix/modules/agent.nix#L116-L117) prevent `switch-to-configuration` from killing the agent mid-reconciliation.
- Nix module assertions catch misconfigurations at evaluation time (empty `siteId`, `modelsDir` inside `/nix/store`, empty `modelSha256`).

Findings worth addressing as we build `m-2` and `m-3`:

1. `systemd.paths` watches only the top level of `inbound/` ([nix/modules/agent.nix](../../../nix/modules/agent.nix#L146-L150)).
   `PathModified=/var/lib/miro/transfer/inbound` does not fire on writes inside subdirectories like `inbound/site-a-seq-0002/models/<sha>`. You can see this workaround in [nix/tests/e2e.nix](../../../nix/tests/e2e.nix#L143-L145). If a courier copies into a subdirectory incrementally and the first pass defers the bundle as incomplete, nothing re-triggers `miro-agent.service` when the remaining files finish copying. A lightweight fallback systemd timer (or requiring couriers to move finished directories atomically) closes this gap.

2. Agent state is persisted only after the entire apply loop finishes ([cmd/miro-agent/agent.go](../../../cmd/miro-agent/agent.go#L135-L153)).
   If a run applies two bundles or loses power right after `switch-to-configuration`, `LastAppliedSequence` is not yet on disk. Saving `AgentState` after each bundle (and persisting pending-rollout state before activation for `m-3` rollback) will make crash recovery solid.

3. Replay handling needs to separate already-applied bundles sitting in `inbound/` from true replays ([cmd/miro-agent/agent.go](../../../cmd/miro-agent/agent.go#L135-L138)).
   Right now `cand.manifest.Sequence <= st.LastAppliedSequence` silently skips. For `m-2` (`TASK-12`), a previously unseen or re-delivered older bundle needs to be rejected and recorded in status, while an idempotent re-scan of the bundle we already applied in `inbound/` should not spam rejections.

4. `miro export` does not reject or clean an existing non-empty output directory ([cmd/miro/hub.go](../../../cmd/miro/hub.go#L160-L185)).
   Exporting into a directory that already has old files under `cache/` will include those stale files in `ScanCacheDir` and `manifest.json`. Failing when `outdir` already exists (or writing to a staging directory) prevents accidental cross-bundle mixups.

5. `miro import-status` unconditionally overwrites `site.Actual` ([cmd/miro/hub.go](../../../cmd/miro/hub.go#L268-L279)).
   If a courier delivers an older status bundle after a newer one was already imported, hub state would regress. Checking `sb.LastAppliedSequence` (or rejecting older sequence numbers unless forced) is a small, worthwhile safeguard.

6. Small helper duplication across packages.
   `writeFileAtomic` appears 4 times ([bundle.go](../../../internal/bundle/bundle.go#L293), [status.go](../../../internal/status/status.go#L106), [cmd/miro/state.go](../../../cmd/miro/state.go#L101), [cmd/miro-agent/state.go](../../../cmd/miro-agent/state.go#L81)), and `ExecRunner` and `copyFileAtomic`/`copyModelAtomic` appear in both `cmd/miro` and `cmd/miro-agent`. Fine at current size, worth folding into a tiny `internal/fsutil` or similar if we touch those helpers again.

7. Minor unit test gaps in `cmd/miro-agent`.
   [cmd/miro-agent/agent_test.go](../../../cmd/miro-agent/agent_test.go) does not yet exercise `waitForHealth` retry/timeout failure paths, `activateSystem` error handling, or multi-bundle sequence sorting. These are natural to add in `m-2` and `m-3`.
