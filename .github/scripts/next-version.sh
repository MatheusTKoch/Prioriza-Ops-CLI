#!/usr/bin/env bash
# Compute the next SemVer tag from Conventional Commits since the latest vX.Y.Z tag.
# Prints GitHub Actions outputs. Does nothing when no tag exists yet (v0.1.0 is explicit).
set -euo pipefail

emit() {
  local key="$1"
  local value="$2"
  printf '%s=%s\n' "$key" "$value"
  if [[ -n "${GITHUB_OUTPUT:-}" ]]; then
    printf '%s=%s\n' "$key" "$value" >> "$GITHUB_OUTPUT"
  fi
}

skip() {
  local reason="$1"
  emit should_release false
  emit tag ""
  emit version ""
  emit bump ""
  emit reason "$reason"
  echo "Auto-release skipped: $reason"
  exit 0
}

if ! git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  echo "next-version.sh must run inside the git repository" >&2
  exit 1
fi

latest_tag="$(
  git tag -l 'v[0-9]*.[0-9]*.[0-9]*' --sort=-v:refname \
    | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' \
    | awk 'NR==1 { print; exit }' || true
)"

if [[ -z "$latest_tag" ]]; then
  skip "no-tag"
fi

if ! [[ "$latest_tag" =~ ^v([0-9]+)\.([0-9]+)\.([0-9]+)$ ]]; then
  echo "latest tag is not vMAJOR.MINOR.PATCH: $latest_tag" >&2
  exit 1
fi

major="${BASH_REMATCH[1]}"
minor="${BASH_REMATCH[2]}"
patch="${BASH_REMATCH[3]}"

head_sha="$(git rev-parse HEAD)"
tag_sha="$(git rev-parse "${latest_tag}^{commit}")"
if [[ "$head_sha" == "$tag_sha" ]]; then
  skip "head-already-tagged"
fi

bump=""
rank() {
  case "$1" in
    major) echo 3 ;;
    minor) echo 2 ;;
    patch) echo 1 ;;
    *) echo 0 ;;
  esac
}

consider() {
  local candidate="$1"
  if [[ "$(rank "$candidate")" -gt "$(rank "$bump")" ]]; then
    bump="$candidate"
  fi
}

while IFS= read -r -d '' sha; do
  subject="$(git log -1 --format=%s "$sha")"
  body="$(git log -1 --format=%b "$sha")"

  if [[ "$subject" =~ ^([a-z]+)(\([^\)]+\))?(!)?:[[:space:]] ]]; then
    type="${BASH_REMATCH[1]}"
    bang="${BASH_REMATCH[3]}"
    if [[ "$bang" == "!" ]]; then
      consider major
    elif [[ "$type" == "feat" ]]; then
      consider minor
    elif [[ "$type" == "fix" ]]; then
      consider patch
    fi
  fi

  if printf '%s\n' "$body" | grep -Eq '^BREAKING CHANGE:|^BREAKING-CHANGE:'; then
    consider major
  fi
done < <(git log --format=%H -z "${latest_tag}..HEAD")

if [[ -z "$bump" ]]; then
  skip "no-feat-fix-breaking"
fi

case "$bump" in
  major)
    major=$((major + 1))
    minor=0
    patch=0
    ;;
  minor)
    minor=$((minor + 1))
    patch=0
    ;;
  patch)
    patch=$((patch + 1))
    ;;
esac

version="${major}.${minor}.${patch}"
tag="v${version}"

if git rev-parse -q --verify "refs/tags/${tag}" >/dev/null; then
  existing_sha="$(git rev-parse "${tag}^{commit}")"
  if [[ "$existing_sha" == "$head_sha" ]]; then
    emit should_release true
    emit tag "$tag"
    emit version "$version"
    emit bump "$bump"
    emit reason "tag-already-on-head"
    echo "Tag $tag already points at HEAD; release workflow can publish assets."
    exit 0
  fi
  echo "tag $tag already exists on another commit" >&2
  exit 1
fi

emit should_release true
emit tag "$tag"
emit version "$version"
emit bump "$bump"
emit reason "bump"
echo "Next release: $tag ($bump) from $latest_tag"
