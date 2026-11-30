# miro

Apollo-style continuous delivery of LLM inference to air-gapped NixOS sites.

Status: milestones `m-0` (skeleton) and `m-1` (unsigned end-to-end loop) are done. Hub export, offline site activation over a dumb directory copy, local llama.cpp inference, and status import all run in NixOS VM tests. Signing and anti-replay (`m-2`) are next. See [PROJECT.md](PROJECT.md) and [backlog/docs/doc-1 - Direction.md](backlog/docs/doc-1%20-%20Direction.md) for the full plan.

## What works now

- `miro build`, `miro export`, `miro import-status`, and `miro status` on the hub.
- `miro-agent reconcile` triggered by `miro-agent.path` on an offline NixOS site (`site-a`) with no NICs, no DNS, no NTP, and no remote Nix substituters.
- Content-addressed GGUF weights under `/var/lib/miro/models/<sha256>` outside `/nix/store`, served by `llama-cpp` on `127.0.0.1:8080`.
- Partial-copy detection by file size and SHA-256 checksum so incomplete transfers are deferred until complete.
- Two NixOS VM checks in `flake.nix`: `site-a-smoke` (single offline inference VM) and `e2e-loop` (hub VM + air-gapped `site-a` VM with host-driven courier copy).

## Planned next

Signing and anti-replay (`m-2`), rollback on health check failure (`m-3`), deterministic eval gates (`m-4`), multi-site fleet with the `miro serve` dashboard (`m-5`), and the full demo E2E test (`m-6`).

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
