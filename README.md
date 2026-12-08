<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/logo-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/assets/logo.svg">
    <img src="docs/assets/logo.svg" alt="miro" width="260">
  </picture>
</p>

<p align="center">Deliver NixOS systems and GGUF models to air-gapped sites over a directory copy, with automatic rollback when health or eval checks fail.</p>

## How it works

```
hub (connected)                                   site (air-gapped)
miro export         ──▶  bundle dir (copy)  ──▶  miro-agent reconcile
                         cache + model + eval     verify sigs -> switch -> health + eval
miro import-status  ◀──  status dir         ◀──  commit or roll back
```

- Sites have no network interfaces, no DNS, no NTP, and no Nix substituters. Everything a site needs travels inside one bundle directory.
- The hub signs the Nix binary cache and `manifest.json` with ed25519. On the site, `miro-agent` checks both signatures, file sizes, SHA-256 checksums, and a monotonic sequence number before touching the system.
- Incomplete copies are deferred until every file matches the manifest, so a plain directory copy works without a transfer protocol.
- Model weights stay outside `/nix/store` under `/var/lib/miro/models/<sha256>` and run locally on `llama-cpp` at `127.0.0.1:8080`.
- After switching NixOS generations, `miro-agent` checks `/health` and runs the bundle's temperature-0 eval suite. If either fails, or if the machine reboots mid-rollout, it rolls back to the previous generation and writes a signed status bundle.

The state machine and air-gap gotchas are in [docs/architecture.md](docs/architecture.md).

## Commands

Hub CLI (`cmd/miro/`):

```sh
miro build site-a
miro export \
  --model <path-to-gguf> \
  --eval evals/basic.json \
  --hub-key keys/dev/hub.key \
  --nix-key keys/dev/nix-cache.sec \
  site-a ./bundle-out
miro import-status --site-keys-dir keys/dev ./status-dir
miro status
miro serve
```

`miro serve` starts a local HTML dashboard on `http://127.0.0.1:8090` (JSON at `/api/status`, readiness at `/healthz`).

On each site, `miro-agent.path` watches `/var/lib/miro/transfer/inbound` and runs `miro-agent reconcile` whenever a bundle lands there.

## Run it

```sh
nix-shell --run "make check"                     # golangci-lint and Go unit tests
nix build .#checks.x86_64-linux.site-a-smoke -L  # offline site running llama-cpp
nix build .#checks.x86_64-linux.e2e-loop -L      # hub + site-a: signing, replay, health and eval rollbacks
nix build .#checks.x86_64-linux.e2e-demo -L      # hub + site-a + site-b rollout and dashboard
nix flake check                                  # run all checks
```

`e2e-demo` boots a hub VM and two air-gapped site VMs (`site-a`, `site-b`). Both start on `smollm2-360m` and then receive an upgrade to `qwen25-05b`: `site-a` passes eval and commits, `site-b` fails eval and rolls back to `smollm2-360m`, the hub dashboard shows both outcomes, and a replayed bundle on `site-a` is rejected.

## What is real

Everything in the loop above runs end to end in the VM checks, including signed `nix copy` (`require-sigs = true`), generation switching, rollback, and local CPU `llama-cpp` inference.

Keys under `keys/dev/` are committed for local runs and VM tests and are insecure. The VM tests copy bundles between VMs with the NixOS test driver instead of USB media, and `nix/models.nix` uses small CPU-only GGUF models. Automatic garbage collection of old NixOS generations and unused model files is not built yet.

## Repo

| Path | What |
|---|---|
| `cmd/miro/` | Hub CLI and `miro serve` dashboard |
| `cmd/miro-agent/` | Offline site agent |
| `internal/bundle/` | Manifest schema, ed25519 signing, checksums |
| `internal/status/` | Signed status bundle format |
| `internal/eval/` | Deterministic temperature-0 eval runner |
| `nix/` | NixOS modules, site configs (`site-a`, `site-b`, `site-c`), and VM tests |
| `evals/` | JSON eval suites |
| `keys/dev/` | Insecure dev keys for local runs and VM tests |
| `docs/` | Architecture doc and logo assets |

## License

MIT
