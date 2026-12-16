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
- goreleaser, syft, and Docker for `task release:snapshot`.

## Change

1. Branch with `but`. Stack on another branch only if the work depends on it.
2. Run `task lint test`.
3. `but pr new <top-branch>` opens or completes the stack as drafts or ready PRs.
4. Address review by amending the commit that owns the change, then `but push <top-branch>`.

Commit subjects are short and imperative, with an optional `area:` prefix.
Release notes are generated from PR titles, except for the first release, which gets the git log.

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
Inspect them with:

```sh
gh api repos/boweeb/net-vitals/rulesets
gh api repos/boweeb/net-vitals/rulesets/<id>
```

## Bad Release

Releases are roll-forward: fix on `main` and tag the next patch version.
Never move or reuse a tag.
This includes a release that failed partway: publishing is not atomic, and the image may already be pushed.

To get a deployment off a bad image in the meantime, set `NETVITALS_IMAGE` to the previous version tag.
Image tags have no `v` prefix: `ghcr.io/boweeb/net-vitals:0.1.0`.
