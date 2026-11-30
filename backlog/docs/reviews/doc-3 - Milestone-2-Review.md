---
id: doc-3
title: Milestone 2 Review
type: guide
created_date: '2026-11-30T13:10:00Z'
updated_date: '2026-11-30T13:11:00Z'
---
Milestone `m-2` (Signing and anti-replay) is complete. All five tasks (`TASK-10` through `TASK-14`) passed. The codebase is 4,961 lines across Go and Nix, still has zero external Go dependencies in [go.mod](../../../go.mod), passes `golangci-lint` with 0 issues, has 68.9% to 74.7% unit test coverage per package, and passes `nix flake check` with the signed two-VM `e2e-loop` completing in 59.35 seconds.

## What changed in m-2

```mermaid
flowchart LR
    subgraph Hub["Hub"]
        Export["miro export --hub-key --nix-key"]
        Import["miro import-status --site-keys-dir"]
    end

    subgraph Outbound["Outbound bundle"]
        Cache["cache/ (Sig: miro-dev-1)"]
        Manifest["manifest.json + manifest.sig"]
        Models["models/sha256"]
    end

    subgraph Site["site-a (require-sigs = true, hub key only)"]
        VerifySig["VerifySigned(hub.pub)"]
        Replay["Sequence > last_applied_sequence"]
        NixCopy["nix copy --from (no --no-check-sigs)"]
        StatusSign["status.json + status.sig (site-a.key)"]

        VerifySig -->|bad sig / unsigned / unknown key| StatusSign
        VerifySig -->|ok| Replay
        Replay -->|stale / replay| StatusSign
        Replay -->|new| NixCopy --> StatusSign
    end

    Export --> Cache & Manifest & Models
    Cache & Manifest & Models --> VerifySig
    StatusSign -->|verify with site-a.pub| Import
```

- [internal/bundle/signing.go](../../../internal/bundle/signing.go): stdlib `crypto/ed25519` keypair generation, PKCS#8/PKIX PEM read and write, SHA-256 public key fingerprints, detached JSON signature files (`manifest.sig`), and `VerifySigned` returning distinct `ErrUnsigned`, `ErrInvalidSignature`, and `ErrUnknownKey` errors.
- [internal/status/status.go](../../../internal/status/status.go): `WriteSignedDir`, `ReadVerifiedDir`, and `ReadVerifiedFile` signing and verifying `status.sig` against the site public key.
- [keys/dev/](../../../keys/dev/README.md): dev-only `miro-dev-1` Nix binary cache keypair plus `hub` and `site-a` ed25519 keypairs, marked insecure in `keys/dev/README.md`.
- [cmd/miro/hub.go](../../../cmd/miro/hub.go): `miro export` requires `--hub-key` and `--nix-key`, signs Nix cache paths via `file://...?secret-key=`, and writes `manifest.sig`. `miro import-status` requires `--site-key` or `--site-keys-dir` and verifies `status.sig` before touching hub state.
- [cmd/miro-agent/agent.go](../../../cmd/miro-agent/agent.go) and [cmd/miro-agent/state.go](../../../cmd/miro-agent/state.go): `miro-agent` requires `--hub-pub-key` and `--site-key`, verifies `manifest.sig` before installing models or importing closures, runs `nix copy --from` without `--no-check-sigs`, rejects replayed/stale sequences (`<= last_applied_sequence`) while keeping already-applied bundles in `inbound/` idempotent via `ActiveApplied`, saves state after each applied bundle, and signs `status-out/` with `status.WriteSignedDir`.
- [nix/modules/agent.nix](../../../nix/modules/agent.nix) and [nix/sites/site-a.nix](../../../nix/sites/site-a.nix): force `nix.settings.require-sigs = true`, `substituters = []`, and `trusted-public-keys` to only the configured hub key(s), and pass `--hub-pub-key` and `--site-key` to `miro-agent.service`.
- [nix/tests/e2e.nix](../../../nix/tests/e2e.nix): verifies `require-sigs = true` and hub-only `trusted-public-keys` on `site_a`, signed export and v2 activation, tampered manifest rejection, replayed sequence rejection, return of both rejections in signed status, and hub rejection of a tampered status bundle without mutating hub state.

## Verification

Commands run on commit `a338037`:

```sh
nix-shell --run "make check"
nix-shell --run "go test -cover ./..."
nix flake check -L
```

Results:

- `golangci-lint run ./...`: 0 issues.
- Unit tests: `cmd/miro` 72.0%, `cmd/miro-agent` 68.9%, `internal/bundle` 74.7%, `internal/status` 74.6%.
- `nix flake check -L`: `site-a-smoke` and `e2e-loop` both passed (`e2e-loop` VM test script completed in 59.35s).

## Still not built yet

- Rollback on health check failure (`m-3`).
- Eval gate runner and rollback on eval failure (`m-4`).
- Multi-site fleet and `miro serve` dashboard (`m-5`).
- Generation and model GC.

## Carry-forward notes for m-3

- Audit findings #2 (per-bundle state persistence) and #3 (anti-replay vs idempotent re-run) from [doc-2](doc-2%20-%20Milestone-0-and-1-Review.md) are now resolved.
- Audit finding #1 (`systemd.paths` watching only top-level `inbound/`), #4 (`miro export` into non-empty `outdir`), and #5 (`miro import-status` sequence regression guard) remain open as minor follow-ups.
- `m-3` will need to persist a pending-rollout record before `switch-to-configuration` and add rollback-on-unhealthy plus unit tests for `waitForHealth` timeout/failure paths.
