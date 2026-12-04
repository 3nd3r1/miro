# Miro architecture

Miro delivers NixOS system closures, GGUF model weights, and eval suites from a connected hub to air-gapped NixOS sites over a one-way directory copy, then returns signed status bundles back to the hub.

## Delivery loop

Sites have no network interfaces, no DNS, no NTP, and no Nix substituters (`nix/sites/common.nix`, `nix/modules/agent.nix`). Everything a site needs travels in a self-contained bundle directory.

```mermaid
flowchart LR
  subgraph Hub ["Connected hub (cmd/miro)"]
    H1["miro build / miro export"]
    H2["Hub state JSON"]
    H3["miro import-status"]
    H4["miro status / miro serve"]
    H1 --> H2
    H3 --> H2
    H2 --> H4
  end

  subgraph Courier ["Courier (directory copy)"]
    C1["Outbound bundle<br/>manifest.json + manifest.sig<br/>cache/ + models/ + eval/"]
    C2["Status bundle<br/>status.json + status.sig"]
  end

  subgraph Site ["Air-gapped site (cmd/miro-agent)"]
    S1["/var/lib/miro/transfer/inbound/"]
    S2["miro-agent.path -> miro-agent.service"]
    S3["/nix/store + /var/lib/miro/models/"]
    S4["llama-cpp.service (127.0.0.1:8080)"]
    S5["/var/lib/miro/transfer/status-out/"]
    S1 --> S2
    S2 --> S3
    S3 --> S4
    S2 --> S4
    S2 --> S5
  end

  H1 --> C1
  C1 --> S1
  S5 --> C2
  C2 --> H3
```

## Bundle and status layout

Outbound bundle (`internal/bundle/bundle.go`, `internal/bundle/signing.go`):

- `manifest.json`: bundle ID, site ID, monotonic sequence number, target NixOS system path, optional base system path, model list (`sha256` and byte size), cache file checksums, optional eval suite checksum, and an informational `created_at` timestamp.
- `manifest.sig`: detached ed25519 signature over `manifest.json`, signed with the hub private key.
- `cache/`: Nix binary cache produced by `nix copy --to file://...` and signed with the hub binary cache key.
- `models/<sha256>`: content-addressed GGUF weights kept outside `/nix/store`.
- `eval/<suite>.json`: optional deterministic eval suite (`internal/eval/eval.go`).

Status bundle (`internal/status/status.go`):

- `status.json`: site ID, last applied sequence, current system path and generation, current model SHA-256, inference health, last eval result, recent rollout events, and a tail of agent log lines.
- `status.sig`: detached ed25519 signature over `status.json`, signed with that site's private key.

## Trust boundaries and anti-replay

Two independent signature checks protect every site:

1. Manifest signature: `miro-agent` checks `manifest.sig` against the site's pinned `hub.pub` before trusting any manifest field or file checksum (`internal/bundle/signing.go`).
2. Nix store signatures: `nix/modules/agent.nix` forces `require-sigs = true`, empties `substituters` and `trusted-substituters`, and pins `trusted-public-keys` to the hub binary cache key. Unsigned or tampered NARs fail `nix copy`.

Ordering never uses wall-clock time because offline sites run with `services.timesyncd.enable = false`. Each outbound bundle carries a strictly increasing `sequence` integer. A bundle with `sequence <= last_applied_sequence` is rejected as a replay unless it is the exact bundle already recorded in `active_applied` and still sitting in `inbound/`.

Partial transfers are handled without a transport protocol. `bundle.VerifySigned` classifies missing or empty `manifest.json`, truncated `manifest.json` without `manifest.sig`, missing files, and files smaller than their manifest size as `ErrIncomplete`. The agent defers incomplete bundles without recording a rejection. Oversized files and SHA-256 mismatches fail immediately as `ErrCorrupt`.

On the return trip, `miro import-status` verifies `status.sig` against the site's public key (`--site-key` or `<site>.pub` under `--site-keys-dir`) before updating hub state (`cmd/miro/hub.go`).

## Site agent state machine

`miro-agent.path` watches `/var/lib/miro/transfer/inbound` with `PathModified` and runs `miro-agent reconcile` as a oneshot service (`nix/modules/agent.nix`). State persists across runs and reboots in `/var/lib/miro/agent-state.json` (`cmd/miro-agent/state.go`).

```mermaid
flowchart TD
  Start["Load agent-state.json"] --> Recover{"pending_rollout<br/>present?"}
  Recover -- Yes --> RecGate["Check /health and eval gate"]
  RecGate -- Pass --> RecCommit["Commit pending_rollout"]
  RecGate -- Fail --> RecRB["Roll back to previous_system"]
  Recover -- No --> Scan["Scan inbound/"]
  RecCommit --> Scan
  RecRB --> Scan

  Scan --> Classify["Verify manifest.sig, site ID, checksums"]
  Classify -- ErrIncomplete --> Defer["Defer until next trigger"]
  Classify -- Bad sig / corrupt / wrong site --> Reject["Record rejection event"]
  Classify -- Valid --> Seq{"sequence ><br/>last_applied?"}
  Seq -- "No (not active_applied)" --> Reject
  Seq -- "Yes (not in failed_bundles)" --> Install["Copy models to /var/lib/miro/models/<sha256><br/>nix copy --from file://cache"]

  Install --> Persist["Persist pending_rollout<br/>(save previous system, gen, model)"]
  Persist --> Activate["nix-env --set + switch-to-configuration switch<br/>systemctl start llama-cpp.service"]
  Activate --> Health{"GET /health<br/>within timeout?"}
  Health -- Fail --> Rollback["Activate previous_system<br/>verify previous /health<br/>record failed_bundles"]
  Health -- Pass --> Eval{"Eval suite<br/>passes at temp 0?"}
  Eval -- Fail --> Rollback
  Eval -- Pass --> Commit["Advance last_applied_sequence<br/>clear pending_rollout"]

  Commit --> Report["Save state and write signed status bundle"]
  Rollback --> Report
  Reject --> Report
```

Key details in `cmd/miro-agent/agent.go`:

- `pending_rollout` is written to disk before `switch-to-configuration switch` runs. If the agent crashes or the machine reboots mid-rollout, the next run finishes the health and eval check or rolls back to `previous_system`.
- Failed bundles are recorded in `failed_bundles` keyed by directory name and bundle ID so later triggers do not retry and flap the same broken bundle.
- Eval suites run at temperature 0 against `POST /v1/chat/completions` (`internal/eval/eval.go`). Each case checks a substring or regex and the suite passes when the pass rate meets `pass_threshold`.

## Air-gap gotchas

Problems hit while building `m-0` through `m-6` and how the repo handles them:

- Generation switches can kill the agent mid-rollout. `miro-agent.service` sets `restartIfChanged = false` and `stopIfChanged = false` in `nix/modules/agent.nix` so `switch-to-configuration switch` does not interrupt an in-flight health check or rollback.
- Fresh sites boot before any GGUF weights exist. `llama-cpp.service` sets `unitConfig.ConditionPathExists` on `/var/lib/miro/models/<sha256>` in `nix/modules/inference.nix`, so boot succeeds without a model and `miro-agent` starts `llama-cpp.service` explicitly after copying weights and switching.
- Large closures and weights exhaust tmpfs in NixOS VM tests. `nix/tests/common.nix` sets `writableStore = true` and `writableStoreUseTmpfs = false` so `nix copy` writes to disk instead of RAM. `nix/tests/demo.nix` also deletes staging courier directories from `$out` after the test so checks do not leave copied bundles in the Nix store.
- Small quantized models are brittle even at temperature 0. `smollm2-360m-instruct-q8_0.gguf` refused arithmetic prompts in `evals/basic.json`, so v1 baseline tests use factual prompts in `evals/smoke-v1.json`.
- Disabling DHCP alone still leaves a virtual NIC attached. `nix/tests/common.nix` sets `vlans = []` and `qemu.networkingOptions = [ "-nic none" ]` so offline site VMs only see `lo`.

## Real vs simulated

Real in this repo:

- Signed Nix binary cache export and offline `nix copy` with `require-sigs = true`.
- Live NixOS generation switching and automatic rollback via `switch-to-configuration switch`.
- Local CPU inference with `llama-cpp` serving GGUF models from `/var/lib/miro/models/<sha256>`.
- Bidirectional ed25519 signing, sequence anti-replay, partial-copy deferral, and temperature-0 eval gates.
- Hub CLI (`cmd/miro/`) and live-reloading HTML/JSON dashboard (`miro serve`).
- Multi-VM air-gapped E2E tests (`site-a-smoke`, `e2e-loop`, `e2e-demo`) under `nix flake check`.

Simulated or dev-only:

- Courier transport. The NixOS VM tests move bundles with `copy_from_vm` and `copy_from_host` instead of physical media.
- Cryptographic keys. Keys under `keys/dev/` are committed for local testing and marked insecure in `keys/dev/README.md`.
- Inference hardware. Tests run small CPU-only GGUF models (`nix/models.nix`).

Not built yet:

- Automatic garbage collection of old NixOS generations and unused files under `/var/lib/miro/models/`.
