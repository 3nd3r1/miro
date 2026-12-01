# Dev-Only Keys (INSECURE)

All private and public keys in this directory are committed to git for local development and NixOS VM tests only. They are public and completely insecure. Never use them for real deployments.

## Files

- `nix-cache.sec` / `nix-cache.pub`: Nix binary cache signing keypair (`miro-dev-1`) used by the hub to sign exported store closures and trusted by dev sites via `nix.settings.trusted-public-keys`.
- `hub.key` / `hub.pub`: Hub ed25519 keypair (PKCS#8 / PKIX PEM) used to sign outbound `manifest.sig` files.
- `site-a.key` / `site-a.pub`: `site-a` ed25519 keypair (PKCS#8 / PKIX PEM) used by `site-a` to sign returning `status.sig` files.
- `site-b.key` / `site-b.pub`: `site-b` ed25519 keypair (PKCS#8 / PKIX PEM) used by `site-b` to sign returning `status.sig` files.
- `site-c.key` / `site-c.pub`: `site-c` ed25519 keypair (PKCS#8 / PKIX PEM) used by `site-c` to sign returning `status.sig` files.
