---
title: Repository configuration and workflows for GitButler, GitHub, and goreleaser
status: accepted (phases 1-3 implemented)
created: 2026-12-16
author: Jesse Butcher (with Claude)
depends on:
  - plan-3-container-packaging.md
see also:
  - ../.goreleaser.yaml
  - ../.github/workflows/release.yml
  - ../Taskfile.yml
  - ../AGENTS.md
---

# Repository Configuration and Workflows

## Summary

The repository was created with GitHub's defaults and has had no configuration pass.
This plan audits it as a whole, proposes a target configuration, and defines one workflow in which GitButler owns local history, GitHub owns review and gating, and goreleaser owns artifacts.

Implementation is tracked in [Implementation Phases](#implementation-phases).
[Decisions](#decisions) records the choices that change the outcome.
Everything else is meant to be uncontroversial, but is equally open to veto.

## Guiding Model

```mermaid
flowchart LR
    subgraph local["GitButler: history"]
        A[commit on stacked branches] --> B[amend, move, restack]
    end
    subgraph gh["GitHub: review and gating"]
        C[stacked PRs] --> D[CI on every PR] --> E[merge bottom-up into main]
    end
    subgraph gr["goreleaser: artifacts"]
        F[v* tag on main] --> G[archive, image, SBOM, signatures] --> H[GitHub Release + GHCR]
    end
    B -->|but pr new / but push| C
    E -->|but pull| A
    E -->|cut a release| F
```

The boundaries follow from what each tool is bad at:

- History is rewritten only locally, through `but`. GitHub UI actions that write to a PR branch ("Update branch", committing a suggestion) create commits GitButler does not know about.
- `main` changes only through a merged PR. This includes `but merge`, which bypasses review.
- Artifacts are published only by CI from a tag. goreleaser runs locally only in `--snapshot` mode.

## Audit

State as of 2026-12-16, read from the GitHub API and from the top of the current stack (`boweeb/container-packaging`).

Priority key: **P0** is a bug or an exposure, **P1** is needed for the workflow to be safe, **P2** is hygiene, **P3** is optional.

### Findings in the Tree

| Pri | Finding | Consequence | Proposal |
| :-- | :-- | :-- | :-- |
| P0 | `.env` is not in `.gitignore` | [Plan 3](./plan-3-container-packaging.md) suggests putting local values in `.env`. A bare `but commit` would include it, and the next push would publish it to a public repo. | Ignore `.env` and `.env.*`, keep `!.env.example` |
| P0 | `task lint` runs `gofmt -l .`, which exits 0 when files are unformatted | The lint task cannot fail on formatting, locally or in any CI that calls it | Move to golangci-lint (see D4) |
| P1 | No workflow runs on PRs or on `main` | Nothing is tested until a release tag is pushed, which is the worst time to learn | Add `ci.yml` |
| P1 | Release workflow does not check that the tagged commit is on `main` | A tag on an unmerged stack branch publishes unreviewed code as `latest` | Add an ancestry check as the first step. This catches accidents only: a tag run uses the workflow file from the tagged commit (see D7). |
| P1 | Release workflow has never run | The first real release is also the first test of signing, GHCR auth, and SBOM generation | Exercise it with a `v0.1.0-rc.1` prerelease, which does not move `latest` |
| P1 | Compose defaults to `ghcr.io/boweeb/net-vitals:latest`, which does not exist yet | The README's `docker compose up -d` cannot work as written until the first stable release is published and public | Resolved by the first stable release; note it in the README until then |
| P2 | `go.mod` has `go 1.26.2` and no `toolchain` line | `setup-go` with `go-version-file` takes the build toolchain from here, so releases can ship a stdlib missing later security patches | Add a `toolchain` directive and have `task update` run `go get toolchain@patch`, since neither `go get -u` nor Dependabot moves it; run `govulncheck` in CI |
| P2 | Workflow actions are pinned to mutable tags, and write permissions are declared workflow-wide | The release job holds `contents`, `packages`, and `id-token` write; a hijacked action tag gets all of them | Pin to commit SHAs, default to `permissions: {}`, grant per job |
| P1 | Image signing targets `${artifact}`, which is a tag | cosign resolves the mutable tag at sign time, so it can sign something other than what was just pushed | Sign `${artifact}@${digest}`, per goreleaser's documented form |
| P1 | Release workflow leaves goreleaser to infer the current tag | When an rc and the stable version point at the same commit, goreleaser can pick the rc: pushing `v0.1.0` built `0.1.0-rc.2` in a test, which would publish as a prerelease and not move `latest` | Set `GORELEASER_CURRENT_TAG: ${{ github.ref_name }}` on the goreleaser step (verified to fix it) |
| P2 | Release version stamp uses `{{.Date}}` | Rebuilding the same tag yields a different binary | Use `{{.CommitDate}}` and set `mod_timestamp: "{{.CommitTimestamp}}"` |
| P2 | Changelog is raw `git log` | With merge commits, release notes include merge noise | Use GitHub-generated notes grouped by PR label, or filter merge commits |
| P2 | Prometheus and Grafana images are `:latest` | Upgrades happen implicitly on pull. The dashboard already uses the Grafana v2 schema, so it is version-sensitive. | Pin versions and let Dependabot (`docker-compose` ecosystem) propose bumps |
| P2 | Prometheus and Grafana publish on all interfaces, and Grafana has default credentials | Anyone on the LAN can reach both, and can log in to Grafana until the password is changed. The exporter also serves `/metrics`, with LAN target IPs as labels, on every host interface. | Keep LAN access, require a Grafana password, document the trust assumption (see D6) |
| P2 | Prometheus config and recording rules are never validated | A typo surfaces as a container that will not start | `promtool check config` and `promtool check rules` in CI |
| P3 | Workflow knowledge lives in agent memory and an out-of-tree handoff file | A fresh clone, or a human, has no record of how this repo is operated | Add `CONTRIBUTING.md` and point to it from `AGENTS.md` |

### Findings in GitHub Settings

| Pri | Setting | Current | Proposed | Why |
| :-- | :-- | :-- | :-- | :-- |
| P1 | Ruleset on `main` | None | Require a PR, require CI checks, block force push and deletion. Zero required approvals. | Solo maintainer: the gate is CI, and you cannot approve your own PR |
| P1 | Ruleset on `v*` tags | None | Restrict creation to admins, block update and deletion | A published version should always mean the same commit |
| P1 | Automatically delete head branches | Off | On | This is what makes GitHub retarget the next PR in a stack to `main` when the one below merges |
| P1 | Merge methods | All allowed | See D1 | The choice affects how cleanly GitButler recognizes landed branches |
| P1 | Auto-merge | Off | Keep off | Little value here. Note that nothing enforces bottom-up order: an upper PR's base is an unprotected feature branch, so it can be merged into its parent by hand at any time. |
| P1 | "Always suggest updating PR branches" | Off | Keep off | The button writes to the remote branch behind GitButler's back |
| P2 | Dependabot alerts and security updates | Off | On | Free on public repos |
| P2 | Dependabot version updates | No config | `gomod`, `github-actions`, `docker-compose`; grouped, monthly | Keeps SHA pins and image pins from rotting |
| P2 | CodeQL default setup | Not configured | On | Free, no workflow file to maintain |
| P2 | Private vulnerability reporting | Off | On, plus a short `SECURITY.md` | Public repo publishing a signed image |
| P2 | Actions: allowed actions | All | GitHub-owned plus an explicit allowlist | Narrows the supply chain of a repo that can push packages |
| P2 | Actions: require SHA pinning | Off | On, after the workflows are pinned | Enforces the pinning finding above |
| P2 | Immutable releases | Off | On, after a prerelease proves goreleaser works with it | Locks release assets and their tag after publish |
| P2 | GHCR package visibility and repo link | Package does not exist yet | Public, linked to this repo | Anonymous `docker compose pull`; verify after the first prerelease |
| P3 | Wiki, Projects | On | Off | Unused; docs live in `docs/` |
| P3 | Topics | None | For example `prometheus-exporter`, `icmp`, `golang`, `homelab` | Discoverability |
| P3 | PR template, issue templates, code of conduct | None | PR template at most | Community scaffolding has little value for a single-maintainer tool |

### Already Good

- Secret scanning and push protection are on.
- The default `GITHUB_TOKEN` permission is read-only, and Actions cannot approve PRs.
- No deploy keys, webhooks, or repository secrets exist. Signing is keyless, so none are needed.
- License, description, and default branch are set.
- `goreleaser check` passes on the current config.
- GitButler targets `origin/main`, is authenticated to GitHub, and leaves native stacked PRs on `auto`, so it will use them if the repo is ever enrolled in the preview.

### To Verify During Implementation

- [ ] `but pr new` is documented to write stack metadata into PR descriptions when native stacks are unavailable, but the open PRs do not appear to carry any. A third-party app (Sourcery) also edits these descriptions. Determine whether the two conflict, and whether Sourcery is wanted on this repo at all.
- [ ] How `but pull` behaves after each allowed merge method, on a real stack. The workflow doc should describe observed behavior.
- [ ] Whether probing is correct when run natively on macOS. It compiles, but [`icmp.go`](../internal/probe/icmp.go) does not check the echo ID because it relies on the Linux kernel delivering each datagram socket only its own replies. If Darwin does not demultiplex the same way, concurrent probes of the same IP (including an unrelated `ping`) can claim each other's replies. The permission error hint also names a Linux-only sysctl.
- [x] Whether `task release:snapshot` still loads a usable `netvitals:dev` into Docker once ko builds more than one platform. It does on amd64 Linux; not tried on macOS.
- [x] Whether the opt-in netns regression test (`NETVITALS_NETNS_TEST=1`) can run on GitHub-hosted runners. It can, after lifting the runner's AppArmor restriction on unprivileged user namespaces, and it is part of CI.

## Decisions

### D1. Merge method (accepted)

- **Merge commits only (recommended).** The reviewed commits themselves land on `main`, so what landed is unambiguous to `but pull`. `but pull` still rebases the rest of the stack onto the new `main`, so the branches above get new SHAs, a force push, and a fresh CI run under any of these options. The cost is a non-linear `main`; read it with `git log --first-parent`.
- Squash only. One commit per PR on `main`, but it discards the commit structure that GitButler makes cheap to curate, and recognizing that the lower branch landed is hardest, because none of its commits exist upstream.
- Rebase only. Linear and keeps individual commits, but GitHub rewrites the SHAs, so recognizing what landed depends on patch matching.

### D2. How a release is cut (accepted)

`but` has no tag command, so something else has to create the tag.

- **`task release -- v0.2.0` (recommended).** A guarded task that refuses unless the version is valid semver, the tag is new, and CI is green on `origin/main`, then creates the tag ref on that commit with `gh api`. No local Git writes, so the "writes go through `but`" rule stays intact. The existing tag-triggered workflow is unchanged.
- Plain `git tag` and `git push origin <tag>`, documented as the one exception to the `but` rule. Least machinery, fewest guards.
- [release-please](https://github.com/googleapis/release-please). Maintains a "release PR" and tags on merge. The most automated, but it requires Conventional Commits, adds a token or app (tags pushed with `GITHUB_TOKEN` do not trigger other workflows), and is a lot of moving parts for this project.

### D3. Commit message convention (accepted)

- **Keep the current style (recommended):** short imperative subjects with an optional `area:` prefix. Release notes come from PR titles and labels.
- Adopt Conventional Commits. Only clearly worth it if D2 goes to release-please.

### D4. Linter (accepted)

Add golangci-lint v2, pinned in CI and needed locally.
It replaces both `gofmt -l` and `go vet` in `task lint`, and adds `staticcheck`, `errcheck`, and others.

It is a superset only with configuration. Verified against v2.16.0:

- `gofmt` is a formatter in v2 and is off by default. Enable it under `formatters`.
- Generated files are skipped by default, while `go vet` checks them. Set `exclusions.generated: disable` for both linters and formatters.
- Only one issue per line is reported by default, so a formatting finding can hide a vet finding. Set `issues.uniq-by-line: false`.

```yaml
version: "2"
linters:
  exclusions:
    generated: disable
formatters:
  enable: [gofmt]
  exclusions:
    generated: disable
issues:
  uniq-by-line: false
  max-issues-per-linter: 0
  max-same-issues: 0
```

The remaining difference is that golangci-lint runs the vet analyzers it was compiled with, not the ones in the local toolchain, so a check new in a Go release arrives when the pinned golangci-lint is bumped.

### D5. Local hooks (accepted: none)

- **None (recommended).** CI is the gate, and it cannot be skipped with `--no-verify`. `task lint test` is cheap to run by hand.
- A pre-push hook running `task lint test`. Faster feedback, but it is per-clone setup, and it fires on every restack push.

### D6. Network exposure (accepted: LAN access)

The standard deployment is a small appliance, so Grafana, Prometheus, and the exporter all stay reachable from the LAN.
Current port bindings do not change.

- Require a Grafana admin password from `.env`, using `${GRAFANA_ADMIN_PASSWORD:?}` in compose. Failure stance: closed, the stack refuses to start while it is unset. Grafana applies it only when initializing its data volume, so an existing install changes its password in Grafana.
- Add a tracked `.env.example`.
- Document that Prometheus and `/metrics` are unauthenticated and assume a trusted LAN. Nothing here is meant to face the internet.

### D7. How hard to enforce against yourself and your agents (accepted)

Agents here run with your `gh` credentials, which have admin on the repo.
They can edit or disable any ruleset, and they can create a `v*` tag on any commit, including one whose copy of the release workflow has the ancestry check removed.

- **Guard against accidents only (recommended).** A `main` ruleset with no bypass actors refuses direct pushes and `but merge`, and the ancestry check catches a mistyped tag. Neither stops a determined or badly confused admin-credentialed process.
- Make it a real boundary. Give agents a fine-grained token without admin, and restrict `v*` tag creation to you. Much stronger, at the cost of managing a second credential and cutting every release yourself.

### D8. Build targets (accepted)

Build for `linux` and `darwin`, on `amd64` and `arm64`, matching go-hasp.
This supersedes the `linux/amd64`-only scope from [plan 3](./plan-3-container-packaging.md).
The appliance is `amd64`; `darwin` is for development from a macOS laptop.

- `builds`: `goos: [linux, darwin]`, `goarch: [amd64, arm64]`. All combinations compile today with no code changes.
- `kos.platforms`: `[linux/amd64, linux/arm64]`. Images are Linux only; Docker on an Apple Silicon Mac runs the `linux/arm64` one.

## Target Workflows

These become the body of `CONTRIBUTING.md`, assuming the decisions above.

### Change

1. Branch with `but`. Stack on another branch only if the work depends on it.
2. Run `task lint test`.
3. `but pr new <top-branch>` opens or completes the stack as drafts or ready PRs.
4. Address review by amending the commit that owns the change, then `but push <top-branch>`.

### Land

`but` registers stacked PRs as a native GitHub stack, where merging PR `<n>` also merges every open PR below it, with one merge commit.
There is no bottom-up loop, and GitHub does not retarget the upper PRs first.

1. Choose the highest PR that should land. Confirm that it and every PR below it are ready and green.
2. Merge it: through the `merge-async` API for a stack, since `gh pr merge` refuses those, or with `gh pr merge --merge` for a PR that is not in one.
3. `but pull --check`, since a pull also moves other applied branches and worktrees. If it is clean, `but pull`.

Commands are in [CONTRIBUTING.md](../CONTRIBUTING.md#land).

### Release

1. Confirm `main` is what should ship.
2. `task release -- vX.Y.Z`. Use `vX.Y.Z-rc.N` for a trial run; prereleases do not move `latest`.
3. CI verifies the tag is on `main`, tests, and runs goreleaser.
4. Bump the deployment: `docker compose pull && docker compose up -d`.

Versioning is semver, starting at `v0.1.0`.
While on `0.x`, a breaking change to metric names, labels, config keys, or environment variables bumps the minor version.

### Bad Release

Releases are roll-forward: fix on `main` and tag the next patch version.
Never move or reuse a tag.
To get a deployment off a bad image in the meantime, set `NETVITALS_IMAGE` to the previous version tag. Image tags have no `v` prefix: `ghcr.io/boweeb/net-vitals:0.1.0`.

## Guards and Failure Stances

| Guard | When the guard itself cannot decide | Stance |
| :-- | :-- | :-- |
| Required CI checks on `main` | Actions is down, or a check never reports | Closed: the merge waits |
| `task release` preconditions | GitHub API is unreachable, or CI status is unknown | Closed: no tag is created |
| Tag-is-on-`main` check | History is unavailable to the job | Closed: nothing is published. Accident guard only, per D7. |
| CI-passed-on-`main` check in the release workflow | API error, no run for the commit, or the run is unfinished | Closed: nothing is published. Accident guard only, per D7. |
| Signing and SBOM steps | Sigstore or syft fails mid-release | goreleaser aborts, but artifacts such as the image may already be pushed. Not atomic: recover by tagging the next patch version. |
| Dependabot, CodeQL | Service is unavailable | Open: advisory only, never required checks |

## Implementation Phases

Ordered so that nothing is enforced before the thing it enforces exists, and so that the implementation is not stacked on unmerged work.

### Phase 1: Land the existing stack

The open PRs do not depend on anything in this plan, while the implementation depends on [plan 3](./plan-3-container-packaging.md) being on `main`.
These merge without CI, since `ci.yml` does not exist until Phase 2.

- [x] Enable automatic head branch deletion and set the merge method per D1
- [x] Open the PR for this plan document, stacked on the container packaging PR
- [x] Remove the clean linked worktrees that have these branches checked out, so `but pull` is not cleaning up landed branches that are still checked out. Removing a worktree keeps its branch.
- [x] Mark the PRs ready and merge bottom-up, ending with this plan, following [Land](#land) minus the CI wait. This doubles as the test of that procedure; correct the doc where reality differs.

### Phase 2: Fix and add files

One PR, on a fresh branch off `main`, not stacked. No settings changes.
It contains `ci.yml`, so it is the first PR gated by its own CI.

- [x] Ignore `.env` files
- [x] Move `task lint` to golangci-lint, with the config from D4
- [x] Fix the findings that config reports on existing code, so CI is green on its first run. As of 2026-12-16 these are `errcheck` hits in [`icmp.go`](../internal/probe/icmp.go) (`conn.Close`) and [`engine_test.go`](../internal/probe/engine_test.go).
- [x] Add `ci.yml`: lint, test, build, `goreleaser check`, `promtool` checks, `govulncheck`. Trigger on `pull_request` with **no branch filter** (a `branches: [main]` filter would skip every PR in a stack except the bottom one), and on `push` to `main` (the release task checks CI status on the tip of `main`, which is a merge commit no PR run has seen).
- [x] Harden `release.yml`: ancestry check, `GORELEASER_CURRENT_TAG: ${{ github.ref_name }}`, SHA pins, per-job permissions
- [x] Run vet and tests in their own job with read-only permissions and `persist-credentials: false` on checkout, and make the publishing job depend on it. Today `go test` runs code from the tag in a job whose persisted token can write.
- [x] Give the release workflow a `concurrency` group without `cancel-in-progress`, so overlapping releases do not race to move `latest`
- [x] goreleaser: build targets per D8, sign images by digest (see below), reproducible timestamps, changelog
- [x] Update the target platform in `AGENTS.md` per D8
- [x] Add `toolchain` to `go.mod`
- [x] Add `dependabot.yml`
- [x] Pin compose images, require the Grafana password, and add `.env.example` per D6
- [x] Add the `.env` setup to the README quickstart in the same change, since compose will refuse to start without the password
- [x] Add the `release` task per D2
- [x] Add `CONTRIBUTING.md` and `SECURITY.md`; link from README and `AGENTS.md`

Found while implementing:

- Image signing first appeared to need no change: with the local goreleaser 2.14.0, `${artifact}` for ko images is already `repo@sha256:...`. The release workflow installed a newer version, where `${artifact}` is the bare repository, so `v0.1.0-rc.1` pushed an image and then failed to sign it. Signing now uses `${artifact}@${digest}`, and both workflows pin goreleaser 2.20.6. Dependabot does not move that pin.
- Grafana's admin password is now required by compose, so the [host migration](./plan-3-container-packaging.md#migration-on-existing-hosts) creates `.env` before it stops the old exporter.

### Phase 3: Turn on enforcement

Settings changes, made after `ci.yml` is on `main` so the required check names exist.

- [x] `main` ruleset
- [x] `v*` tag rulesets, applied ahead of the rest of this phase: creation restricted to admins, update and deletion blocked for everyone
- [x] Actions allowlist and SHA pinning requirement
- [x] Dependabot alerts, CodeQL, private vulnerability reporting
- [x] Wiki and Projects off, topics set
- [x] Record the applied settings in `CONTRIBUTING.md`, with the `gh api` commands to inspect them

### Phase 4: Prove the release path

- [ ] Tag `v0.1.0-rc.2` (`rc.1` failed at signing) and verify the release assets, the signatures with `cosign verify`, and the GHCR package
- [x] Make the GHCR package public
- [ ] Enable immutable releases and confirm another rc still publishes
- [ ] Tag `v0.1.0`
- [ ] Run the pending [host migration](./plan-3-container-packaging.md#migration-on-existing-hosts) against the published image

## Out of Scope

- Settings as code (Terraform, or the Settings app). For a single repo, a documented set of `gh api` commands is less to maintain.
- Distro packages, as in [plan 3](./plan-3-container-packaging.md#deliberately-out-of-scope).
- Required signed commits. Worth revisiting separately, after confirming how it interacts with GitButler's history rewriting.
- The [latency inflation](./latency-inflation.md) investigation.
