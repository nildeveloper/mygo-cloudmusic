#!/usr/bin/env bash
set -euo pipefail

: "${GITHUB_REPOSITORY:?Set GITHUB_REPOSITORY}"
: "${RELEASE_TAG:?Set RELEASE_TAG}"

for file in "$@"; do
  if [[ ! -f "$file" || ! -s "$file" ]]; then
    printf 'Missing or empty release asset: %s\n' "$file" >&2
    exit 1
  fi
done

upload_asset() {
  local file=$1 draft attempt delay=2
  for attempt in 1 2 3 4 5; do
    # GitHub can briefly fail to resolve a draft during either lookup or upload.
    if draft=$(gh release view "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --json isDraft --jq .isDraft); then
      if [[ "$draft" != true ]]; then
        printf 'Refusing to upload to a published release: %s\n' "$RELEASE_TAG" >&2
        return 1
      fi
      if gh release upload "$RELEASE_TAG" --repo "$GITHUB_REPOSITORY" --clobber -- "$file"; then
        return 0
      fi
    fi
    if (( attempt < 5 )); then
      printf 'Attempt %d/5 failed for %s. Retrying in %ds.\n' "$attempt" "$file" "$delay" >&2
      sleep "$delay"
      delay=$((delay * 2))
    fi
  done
  printf 'Failed to upload %s to %s after 5 attempts.\n' "$file" "$RELEASE_TAG" >&2
  return 1
}

for file in "$@"; do
  upload_asset "$file"
done
