#!/usr/bin/env bash
# Cut a release: create a version tag on the tip of main, which triggers the
# release workflow. Makes no local Git writes.
#
# Every check runs before the tag is created, and every check fails closed: an
# unreachable API or an unknown CI status means no tag.
set -euo pipefail

readonly repo="boweeb/net-vitals"

die() {
  printf 'release: %s\n' "$*" >&2
  exit 1
}

[[ $# -eq 1 ]] || die "usage: task release -- vX.Y.Z[-rc.N]"
readonly version="$1"

# No build metadata: "+" is not valid in an image tag.
num='(0|[1-9][0-9]*)'
ident='(0|[1-9][0-9]*|[0-9]*[A-Za-z-][0-9A-Za-z-]*)'
semver="^v${num}\.${num}\.${num}(-${ident}(\.${ident})*)?\$"
[[ "${version}" =~ ${semver} ]] || die "${version} is not a semver tag like v1.2.3 or v1.2.3-rc.1"

sha="$(gh api "repos/${repo}/commits/heads/main" --jq .sha)" || die "could not read the tip of main"
[[ "${sha}" =~ ^[0-9a-f]{40}$ ]] || die "unexpected commit id for main: ${sha}"

# matching-refs matches by prefix and returns [] for no match, so compare exactly.
existing="$(gh api "repos/${repo}/git/matching-refs/tags/${version}" \
  --jq ".[] | select(.ref == \"refs/tags/${version}\") | .ref")" || die "could not check whether ${version} exists"
[[ -z "${existing}" ]] || die "tag ${version} already exists; never move or reuse a tag"

ci="$(gh api "repos/${repo}/actions/workflows/ci.yml/runs?head_sha=${sha}&event=push&branch=main&per_page=1" \
  --jq '.workflow_runs[0] | if . == null then "none" elif .status != "completed" then .status else .conclusion end')" \
  || die "could not read CI status for ${sha}"
[[ "${ci}" == "success" ]] || die "CI on main (${sha}) is '${ci}', want 'success'"

gh api -X POST "repos/${repo}/git/refs" -f "ref=refs/tags/${version}" -f "sha=${sha}" >/dev/null \
  || die "could not create tag ${version}"

printf 'Created %s at %s\n' "${version}" "${sha}"
printf 'Follow the run: https://github.com/%s/actions/workflows/release.yml\n' "${repo}"
