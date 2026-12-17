#!/usr/bin/env bash

# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

# Derive a GitHub release draft title from changes to versions.yaml in the
# tagged commit and take the release notes from the PR merged at that commit.
#
# Run this from the repository root.
#   bash .github/scripts/prerelease-metadata.sh <tag> <base-branch> <notes-file>
#
# Use the local tag name without refs/tags/. The script resolves it to a
# commit, whose first parent must also be available locally.
# Set GITHUB_REPOSITORY to owner/repo and GITHUB_WORKFLOW_SHA to the commit
# whose RELEASING.md should be linked in the notes.
# This requires Git, jq, yq v4, and an authenticated GitHub CLI that supports
# gh api --slurp and can read pull requests.
#
# The script prints a JSON object with the title and commit SHA to stdout
# and writes Markdown to <notes-file>.

set -euo pipefail

fail() {
  printf '%s\n' "$*" >&2
  exit 1
}

[[ $# == 3 ]] || fail "Usage: $0 <tag> <base-branch> <notes-file>"
tag=${1:?Missing release tag}
base=${2:?Missing base branch}
notes_file=${3:?Missing release notes output path}
repo=${GITHUB_REPOSITORY:?Missing GitHub repository}
workflow_commit=${GITHUB_WORKFLOW_SHA:?Missing workflow commit}

tag_ref="refs/tags/$tag"
git check-ref-format "$tag_ref" || fail "Invalid release tag $tag."
commit=$(git rev-parse --verify "$tag_ref^{commit}") ||
  fail "Cannot resolve local release tag $tag to a commit."

version=${tag##*/}
module_file=go.mod
nested=false
if [[ $tag == */* ]]; then
  module_file="${tag%/*}/go.mod"
  nested=true
fi

module=$(git show "$commit:$module_file" | awk '$1 == "module" { gsub(/^"|"$/, "", $2); print $2 }') ||
  fail "Cannot read $module_file at $commit."
[[ -n $module ]] || fail "No module declaration in $module_file at $commit."

before=$(git show "$commit^1:versions.yaml" | yq -o=json '.["module-sets"]' -) ||
  fail "Cannot read versions.yaml from the first parent of $commit."
after=$(git show "$commit:versions.yaml" | yq -o=json '.["module-sets"]' -) ||
  fail "Cannot read versions.yaml at $commit."

title=$(jq -er --argjson before "$before" --arg version "$version" --arg module "$module" --argjson nested "$nested" '
  if type != "object" or ($before | type) != "object" then
    error("Expected module-sets in both versions.yaml files.")
  else
    [to_entries[] | select(.value.version != $before[.key].version) | .value] as $changed
    | [$changed[] | select(.modules | index($module) != null)] as $selected
    | if ($selected | length) != 1 or $selected[0].version != $version then
        error($module + "@" + $version + " does not match a changed module set.")
      elif $nested then
        $module + "@" + $version
      elif any($changed[]; .version | if type == "string"
          then test("\\Av[0-9]+\\.[0-9]+\\.[0-9]+([-+][0-9A-Za-z.+-]+)?\\z") | not
          else true end) then
        error("Expected a release version for each changed module set.")
      else
        reduce ($version, $changed[].version) as $item
          ([]; if index($item) == null then . + [$item] else . end)
        | join("/")
      end
  end
' <<< "$after")

pulls=$(gh api --paginate --slurp "repos/$repo/commits/$commit/pulls") ||
  fail "Cannot query pull requests for $commit."
pull_request=$(jq -ec --arg commit "$commit" --arg repo "$repo" --arg base "$base" '
  [.[][] | select(.merged_at != null and .merge_commit_sha == $commit
                 and .base.repo.full_name == $repo and .base.ref == $base)]
  | if length != 1 then
      error("Expected one merged pull request for " + $commit + " on " + $repo + "/" + $base
            + ", found " + (length | tostring) + ".")
    elif (.[0].body // "" | test("\\S") | not) then
      error("Release pull request has an empty body.")
    else
      .[0]
    end
' <<< "$pulls")

{
  jq -j '.body' <<< "$pull_request"
  printf '\n\n[Verify release archives](https://github.com/%s/blob/%s/RELEASING.md#verify-release-archives)\n' "$repo" "$workflow_commit"
} > "$notes_file"

jq -cn --arg title "$title" --arg commit "$commit" '{title: $title, commit: $commit}'
