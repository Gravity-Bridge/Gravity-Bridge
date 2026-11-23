# Gravity Bridge Validator Deployment Hardening

This guide outlines minimum recommended practices to contain the blast radius of a P2P, RPC, or dependency compromise against a Gravity Bridge validator.

## 1. Isolate `gravity` (P2P) from `gbt` (Ethereum bridge key)

Gravity's Ethereum signing is non-interactive: `gbt orchestrator` makes only outbound gRPC/HTTP connections and does not expose a P2P port. Take advantage of this separation:

* **Preferred:** Run `gbt orchestrator` on a dedicated host (or separate VM/container) that has no public inbound ports and connects to your validator's gRPC endpoint and your own Ethereum node over a private network (e.g., WireGuard).
* **Minimum (single host):** Run `gravity` and `gbt` as separate unprivileged OS users (`gravity` and `gbt`) using the hardened systemd units in [gravity.service](./gravity.service) and [gbt-orchestrator.service](./gbt-orchestrator.service).
* **Sentry architecture:** Place your validator `gravity` node behind sentry nodes with `pex = false` and firewall P2P (`26656`) to sentries only. Use a remote signer (e.g., Horcrux / TMKMS) for the CometBFT consensus key where possible.
* **Metrics:** Keep `metrics_enabled = false` or bound strictly to `127.0.0.1:6631` (never `0.0.0.0` without firewalling).

## 2. Protect Delegate Ethereum & Orchestrator Keys

* Avoid passing `--ethereum-key` or `--cosmos-phrase` directly on the command line (CLI arguments are visible in `/proc/<pid>/cmdline`).
* Prefer `systemd` `LoadCredential=` with `--ethereum-key-file` and `--cosmos-phrase-file` as shown in [gbt-orchestrator.service](./gbt-orchestrator.service), storing the root-owned credential files in `/etc/gbt/` with mode `0400`.
* If using `~/.gbt/keys.json`, ensure `~/.gbt` is `0700` and `keys.json` is `0600` (`gbt` enforces these modes on write and warns on loose permissions at load time).

## 3. Verify Release Binaries

Prefer the headless `gravity-linux-amd64` release artifact (built with `LEDGER_ENABLED=false` to omit C USB HID code) for validator servers.

Verify both SHA-256 checksums and GitHub build provenance before deploying:

```bash
sha256sum -c SHA256SUMS --ignore-missing
gh attestation verify gravity-linux-amd64 --repo Gravity-Bridge/Gravity-Bridge
gh attestation verify gbt --repo Gravity-Bridge/Gravity-Bridge
```

## 4. Known Native Dependency Constraints

* **`gravity` (`CGO_ENABLED=1`):** `module/go.mod` pins `github.com/ethereum/go-ethereum v1.10.26` for Ethermint compatibility, whose `signature_nocgo.go` does not compile against `btcd/btcec/v2` under `CGO_ENABLED=0`. Release builds therefore still compile `libsecp256k1` via CGO, hardened with `-O2 -fstack-protector-strong -D_FORTIFY_SOURCE=2`, PIE, Full RELRO, and NX stack.
* **`gbt` (vendored OpenSSL):** `web30` transitively pulls in `awc` with `openssl`, so `gbt` statically links vendored OpenSSL (`openssl-src`) alongside `rustls`. Moving `web30` to `rustls` upstream will allow removing OpenSSL entirely.
