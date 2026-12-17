---
title: Container packaging with goreleaser and ko; retire native packaging
status: implemented (host migration pending)
created: 2026-12-03
author: Jesse Butcher (with Claude)
priority: no rush
depends on:
  - plan-1-icmp-crosstalk.md
  - plan-2-container-first-docs.md
see also:
  - TDD.md
  - ../docker-compose.yml
  - ~/workspace/go-hasp/.goreleaser.yaml
---

# Container Packaging with goreleaser and ko; Retire Native Packaging

## Summary

Ship NetVitals as a distroless container image built by goreleaser + ko, run it in the existing compose stack with host networking and full hardening, and remove the native systemd/Arch packaging so the project keeps a single deployment contract. This implements the decision documented by [plan 2](./plan-2-container-first-docs.md) and relies on the capability-free prober from [plan 1](./plan-1-icmp-crosstalk.md).

## Release Tooling: Mirror go-hasp

The author's `go-hasp` project (`~/workspace/go-hasp/.goreleaser.yaml`) already has a working goreleaser v2 configuration. Use it as the template:

- `builds`: `CGO_ENABLED=0`, `ldflags: -s -w` plus version/commit/date injection. NetVitals currently has **no** version variables in [`main.go`](../cmd/netvitals/main.go); add them (and ideally log the version at startup).
- `goos: [linux]`, `goarch: [amd64]` only. Adding arm64 later is a one-line change.
- `archives`: keep. A plain binary tarball is free and useful for ad hoc debugging on a host.
- `kos`: `base_image: gcr.io/distroless/static:nonroot`, `bare: true`, `platforms: [linux/amd64]`, `repositories: [ghcr.io/boweeb/net-vitals]`, version and `latest` tags, `creation_time: "{{.CommitTimestamp}}"`. No Dockerfile.
- `sboms`, `signs`, `docker_signs` (keyless cosign): keep for parity with go-hasp since the cost is near zero once copied. These are the first candidates to drop if they feel like ceremony for a personal tool.
- `changelog: use: git`, unsorted (same reasoning as go-hasp).
- Release workflow under `.github/workflows/`, modeled on go-hasp's (needs `id-token: write` for keyless signing and `packages: write` for GHCR).

## Compose Integration

Add the exporter to [`docker-compose.yml`](../docker-compose.yml):

```yaml
netvitals:
  image: ghcr.io/boweeb/net-vitals:latest
  network_mode: host
  restart: unless-stopped
  read_only: true
  cap_drop: [ALL]
  security_opt: [no-new-privileges:true]
  environment:
    NETVITALS_BIND_ADDR: "..."   # choose deliberately; host networking ignores port mappings
  volumes:
    - ./configs/config.yaml:/etc/netvitals/config.yaml:ro
  command: ["-config", "/etc/netvitals/config.yaml"]
```

Notes:

- The `-config` flag defaults to the relative path `configs/config.example.yaml`, which does not exist in a distroless image, so the image needs an explicit path. Pass it via `command`, or change the default to `/etc/netvitals/config.yaml`.
- Update the header comments in `docker-compose.yml` and [`prometheus.yml`](../deploy/prometheus/prometheus.yml) that say the exporter "runs natively under systemd." The scrape target (`host.docker.internal`) stays valid under host networking.
- **Healthcheck (optional):** distroless has no shell or curl. If `depends_on: condition: service_healthy` is wanted, add a `netvitals healthcheck` subcommand (or flag) that GETs the local `/metrics` endpoint and exits non-zero on failure.

## Retire Native Packaging

Remove rather than maintain a second deployment contract (PLAN.md already warns against one):

- [x] `deploy/systemd/` (unit and env example).
- [x] `pkg/arch/` (tracked PKGBUILD, install hook, and sysusers; the untracked `makepkg` outputs alongside them can simply be deleted). Note that goreleaser's `nfpms` can generate an Arch package from config if one is ever wanted again, without a hand-maintained PKGBUILD.
- [x] [`Taskfile.yml`](../Taskfile.yml) tasks `setcap`, `install`, `uninstall`, and `package`, plus the header comment about keeping `setcap` aligned with the unit. Keep the dev tasks (`build`, `test`, `lint`, `format`, `run`, `tidy`, `clean`). Consider a `release:snapshot` task wrapping `goreleaser release --snapshot --clean` for local image builds.
- [x] [README.md](../README.md): replace the native install, `setcap`, and systemd privilege-model sections with the container workflow and the `ping_group_range` host requirement.
- [x] [AGENTS.md](../AGENTS.md) "Layout" and "Preferred Commands": reflect the removals and any new tasks. (Both sections were removed in `0da3e60`; only "Locked Decisions" needed updating.)

## Migration on Existing Hosts

- [x] Stop and disable the systemd unit, remove the installed binary and unit file, and remove the `netvitals` system user if no longer needed. Preserve or relocate `/etc/netvitals/config.yaml` for the container's bind mount.
- [x] Bring up the compose stack and confirm Prometheus scrapes the containerized exporter with no gap beyond the cutover.

On a host with the old `task install` layout, from the repo root. The native install is removed last, so there is a way back until the container is confirmed working.

Prometheus and the verification step below assume port `9876`. If the old env file sets a different `NETVITALS_PORT`, either leave it out of `.env` or change it in both [`prometheus.yml`](../deploy/prometheus/prometheus.yml) and the `curl`. Do not carry over a `NETVITALS_BIND_ADDR` that the Prometheus container cannot reach, such as `127.0.0.1`.

```sh
# 1. Get the image and config in place while the old exporter is untouched.
[ -e .env ] || cp .env.example .env                 # then set GRAFANA_ADMIN_PASSWORD; compose refuses to start without it
task release:snapshot                               # until a release is tagged
export NETVITALS_IMAGE=netvitals:dev                # or put it in .env
cp /etc/netvitals/config.yaml configs/config.yaml   # review the targets
grep -v '^#' /etc/netvitals/netvitals.env           # carry any NETVITALS_* values into .env

# 2. Cut over. Does nothing unless the compose config is valid, including .env.
# To roll back: docker compose stop netvitals && sudo systemctl enable --now netvitals
docker compose config -q && sudo systemctl disable --now netvitals && docker compose up -d

# 3. Verify, including the netvitals target at http://localhost:9090/targets
curl -sf http://localhost:9876/readyz
```

Only once step 3 confirms the container is working, remove the native install:

```sh
# 4. This removes the way back.
sudo rm /etc/systemd/system/netvitals.service /usr/local/bin/netvitals
sudo systemctl daemon-reload
id netvitals && sudo userdel netvitals
```

## Deliberately Out of Scope

- Multi-arch images, AUR publishing, Homebrew, and `.deb`/`.rpm` packaging.
- Bridge-mode networking support (see the rationale in [plan 2](./plan-2-container-first-docs.md)).

## Acceptance Criteria

- `goreleaser release --snapshot --clean` produces an amd64 archive and a distroless nonroot image locally.
- The containerized exporter, running with `cap_drop: [ALL]`, `read_only: true`, and `no-new-privileges`, reports correct per-target loss on the real host, and per-target latency no worse than the native binary measured back to back on the same host. Absolute latency accuracy is a separate open issue; see [latency-inflation.md](./latency-inflation.md).
- Prometheus scrapes it and the Grafana dashboards populate.
- No remaining references to `setcap`, `CAP_NET_RAW`, or the systemd unit outside clearly marked history ([PLAN.md](./PLAN.md), `docs/.arx/`).
- `task lint` and `task test` pass.

## Implementation Notes

- goreleaser OSS has no way to make `signs` conditional, so a snapshot on a host without cosign needs `--skip=sign`. `task release:snapshot` passes it.
- The optional healthcheck subcommand was not added; nothing in the stack needs `service_healthy`.
- The release workflow has not run yet. It first runs when a `v*` tag is pushed.
