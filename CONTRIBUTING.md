# Contributing

GitButler owns local history, GitHub owns review and gating, and goreleaser owns artifacts.
The reasoning behind this workflow is in [plan 4](./docs/plan-4-repo-configuration.md).

- History is rewritten only locally, through `but`. Do not use GitHub UI actions that write to a PR branch ("Update branch", committing a suggestion): they create commits GitButler does not know about.
- `main` changes only through a merged PR. This excludes `but merge`, which bypasses review.
- Artifacts are published only by CI from a tag. Run goreleaser locally only in `--snapshot` mode.

## Tools

- Go, [Task](https://taskfile.dev), and [GitButler](https://gitbutler.com) (`but`).
- [golangci-lint](https://golangci-lint.run) v2 for `task lint`. CI pins the version in [ci.yml](./.github/workflows/ci.yml).
- `gh` for merging stacks and for `task release`.
- goreleaser, syft, and Docker for `task release:snapshot`. CI pins an exact goreleaser version in [release.yml](./.github/workflows/release.yml); signing behaves differently across versions.

## Change

1. Branch with `but`. Stack on another branch only if the work depends on it.
2. Run `task lint test`.
3. `but pr new <top-branch>` opens or completes the stack as drafts or ready PRs.
4. Address review by amending the commit that owns the change, then `but push <top-branch>`.

Commit subjects are short and imperative, with an optional `area:` prefix.
Release notes are generated from the titles of PRs merged since the previous tag, release candidates included.

## Land

Merges use merge commits.
Read `main` with `git log --first-parent`.

First find out whether the PR is part of a stack.
`but pr new` registers stacked branches as a native GitHub stack, and the two cases merge differently:

```sh
gh api repos/boweeb/net-vitals/pulls/<n> --jq .stack   # empty or null: not in a stack
```

### A PR that is not in a stack

1. `gh pr merge <n> --merge` once CI is green. GitHub deletes the branch.
2. `but pull --check`, since a pull also moves other applied branches and worktrees. If it is clean, `but pull`.

### A native stack

Merging PR `<n>` of a stack also merges every open PR below it, in one operation and with one merge commit.
Merging the top PR lands the whole stack.
There is no bottom-up loop, and no waiting for GitHub to retarget the next PR to `main`: the upper PRs keep their feature-branch bases until they are merged.

1. Choose `<n>`: the highest PR that should land now. Everything below it lands too, so confirm that each of those PRs is ready, shows only its own commits, and has green CI. Note the head SHA of `<n>` as you review it.
2. Start the merge. `gh pr merge` refuses stacked PRs, so use the API. `sha` makes the request fail if the head of `<n>` has moved since you reviewed it, so paste the SHA from step 1 and do not fetch it again here. It does not cover the PRs below `<n>`.

   ```sh
   head=<sha-you-reviewed>
   gh api -X PUT repos/boweeb/net-vitals/pulls/<n>/merge-async -f merge_method=merge -f sha="${head}"
   ```

3. The merge is asynchronous. Poll `repos/boweeb/net-vitals/pulls/<n>/merge-async/<uuid>`, with the uuid from the response, until it finishes. GitHub deletes the merged branches.
4. `but pull --check`. If it is clean, `but pull`.

> [!NOTE]
> This has been observed only for merging a whole stack at once, before `main` had required checks.
> If you land part of a stack, check the base and commits of the PRs left open before merging again, `but push <top-branch>` if `but pull` rebased them, and correct this section where reality differs.

## Release

1. Confirm `main` is what should ship.
2. `task release -- vX.Y.Z`. Use `vX.Y.Z-rc.N` for a trial run; prereleases do not move `latest`. The task refuses unless the tag is new and CI is green on the tip of `main`, and also when it cannot tell.
3. CI verifies the tag is on `main` and that CI passed there for that commit, tests, and runs goreleaser.
4. Bump the deployment: `docker compose pull && docker compose up -d`. A prerelease does not move `latest`, so to deploy one, set `NETVITALS_IMAGE` to its version tag for both commands.

Versioning is semver, starting at `v0.1.0`.
While on `0.x`, a breaking change to metric names, labels, config keys, or environment variables bumps the minor version.

Let one release finish before cutting the next.
Release runs are serialized, but GitHub holds only one run pending, so a further tag cancels it.

A tag run uses the workflow file from the tagged commit, so the checks in the workflow only catch accidents.
Publishing by tag is restricted by two repository rulesets on `v*`: only admins can create a tag, and no one, admins included, can move or delete one without first changing the ruleset.
See [Repository Settings](#repository-settings).

## Repository Settings

Settings are applied by hand and recorded here.
When one changes, update this section in the same piece of work.

| Setting | Value |
| :-- | :-- |
| Ruleset `main: PR and CI required` | On the default branch: PR required with no approvals, merge commits only, the [CI](./.github/workflows/ci.yml) jobs required, force push and deletion blocked. No bypass actors, admins included. Branches need not be up to date with `main` to merge. |
| Ruleset `v* tags: admin-only creation` | Only admins can create a `v*` tag |
| Ruleset `v* tags: immutable` | `v*` tags cannot be moved or deleted. No bypass actors. |
| Immutable releases | On. A published release's assets and tag cannot change. |
| Merging | Merge commits only, head branches deleted on merge, auto-merge off, no "Update branch" suggestions |
| Allowed actions | GitHub-owned, plus an explicit list of third-party actions. Full-length SHA pins required. |
| Workflow token | Read-only by default, and Actions cannot approve PRs |
| Secret scanning | On, with push protection |
| Dependabot | Alerts and security updates on. Version updates are configured in [dependabot.yml](./.github/dependabot.yml). |
| CodeQL | Default setup for Go and Actions. Advisory, not a required check. |
| Private vulnerability reporting | On, see [SECURITY.md](./SECURITY.md) |
| Wiki, Projects | Off |
| Topics | `golang`, `homelab`, `icmp`, `prometheus-exporter` |

> [!IMPORTANT]
> Required checks are matched by job name, including matrix values such as `build (linux, amd64)`.
> Renaming or removing a CI job or matrix entry leaves a required check that never reports, which blocks every merge until the ruleset is updated. A new job is not required until it is added to the ruleset.
>
> Likewise, a workflow that starts using a new third-party action, including one nested in a composite action, fails until the action is added to the allowlist.

Inspect them with:

```sh
repo=repos/boweeb/net-vitals

# Rulesets: list, then read one. Or show everything in effect on main.
gh api "${repo}/rulesets"
gh api "${repo}/rulesets/<id>"
gh api "${repo}/rules/branches/main"

# Merging, wiki, projects, secret scanning
gh api "${repo}" --jq '{allow_merge_commit, allow_squash_merge, allow_rebase_merge, delete_branch_on_merge, allow_auto_merge, allow_update_branch, has_wiki, has_projects, topics, security_and_analysis}'

# Actions policy
gh api "${repo}/actions/permissions"
gh api "${repo}/actions/permissions/selected-actions"
gh api "${repo}/actions/permissions/workflow"

# Security features
# 204: on, 404: off
gh api -i "${repo}/vulnerability-alerts"
gh api "${repo}/automated-security-fixes"
gh api "${repo}/code-scanning/default-setup"
gh api "${repo}/private-vulnerability-reporting"
gh api "${repo}/immutable-releases"
```

## Bad Release

Releases are roll-forward: fix on `main` and tag the next patch version.
Never move or reuse a tag.
This includes a release that failed partway: publishing is not atomic, and the image may already be pushed.

To get a deployment off a bad image in the meantime, set `NETVITALS_IMAGE` to the previous version tag.
Image tags have no `v` prefix: `ghcr.io/boweeb/net-vitals:0.1.0`.
