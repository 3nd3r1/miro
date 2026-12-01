# miro

Apollo-style continuous delivery of LLM inference to air-gapped NixOS sites.

Status: milestones `m-0` (skeleton), `m-1` (one full loop), `m-2` (signing and anti-replay), `m-3` (rollback), `m-4` (eval gate), and `m-5` (fleet and dashboard) are done. Signed hub exports, `require-sigs = true` offline activation, monotonic sequence anti-replay, local llama.cpp inference, health-check and deterministic eval gates with automatic rollback, multi-site fleet configs (`site-a`, `site-b`, `site-c` across two GGUF models), signed status import, and the `miro serve` HTML dashboard all pass in NixOS VM tests. Full multi-site demo E2E test (`m-6`) is next. See [PROJECT.md](PROJECT.md) and [backlog/docs/doc-1 - Direction.md](backlog/docs/doc-1%20-%20Direction.md) for the full plan.

## What works now

- `miro build`, `miro export` (signing Nix binary cache closures, optional `--eval` suites, and `manifest.sig`), `miro import-status` (verifying `status.sig` per site and clearing terminal pending bundles), `miro status` (desired vs actual state, model/eval metadata, contact timestamps, eval summaries, and rollback reasons), and `miro serve` (live-reloading server-rendered HTML fleet dashboard at `/`, JSON at `/api/status`, readiness at `/healthz`) on the hub.
- Three offline NixOS site configurations (`site-a`, `site-b`, `site-c`) with no NICs, no DNS, no NTP, empty Nix substituters, `require-sigs = true`, hub-only `trusted-public-keys`, distinct per-site dev keypairs, and two hub-fetched GGUF models (`qwen25-05b` and `smollm2-360m`).
- `miro-agent reconcile` triggered by `miro-agent.path` with persisted pre-activation rollout state and crash recovery, health-check and deterministic temperature-0 eval gates (`internal/eval`, `evals/`), automatic rollback to the previous known-good NixOS generation on activation, health, or eval failure, and no-flap reruns.
- Bidirectional stdlib ed25519 signing and verification (`manifest.sig` and `status.sig`) plus monotonic sequence anti-replay with idempotent handling for already-applied bundles.
- Dev-only keypairs under `keys/dev/` (clearly marked insecure for local dev and VM tests).
- Content-addressed GGUF weights under `/var/lib/miro/models/<sha256>` outside `/nix/store`, served by `llama-cpp` on `127.0.0.1:8080`.
- Partial-copy detection by file size and SHA-256 checksum so incomplete transfers are deferred until complete.
- Two NixOS VM checks in `flake.nix`: `site-a-smoke` (single offline inference VM) and `e2e-loop` (hub VM + air-gapped `site-a` VM verifying signed delivery, passing eval gate, live `miro serve` dashboard, tampered manifest and replay rejections, hub rejection of tampered status, health-check failure rollback, and eval-gate failure rollback).

## Planned next

Full multi-site demo E2E test (`m-6`) and docs (`m-7`).

## Development and testing

```sh
nix-shell --run "make check"                   # golangci-lint + Go unit tests
nix build .#checks.x86_64-linux.site-a-smoke -L # offline site inference VM test
nix build .#checks.x86_64-linux.e2e-loop -L     # hub + air-gapped site courier loop test
nix flake check                                 # run all flake checks
```

Task board inside `nix-shell`:

```sh
backlog board
```

## License

MIT
