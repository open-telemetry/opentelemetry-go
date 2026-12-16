#!/usr/bin/env bash

# Copyright The OpenTelemetry Authors
# SPDX-License-Identifier: Apache-2.0

set -euo pipefail

metadata_script=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)/prerelease-metadata.sh
test_dir=$(mktemp -d)
trap 'rm -rf -- "$test_dir"' EXIT

export GITHUB_REPOSITORY=example/opentelemetry-go
export GITHUB_WORKFLOW_SHA=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa
export PULLS_RESPONSE="$test_dir/pulls.json"
export PATH="$test_dir/bin:$PATH"

mkdir -p "$test_dir/bin" "$test_dir/repo/exporters/prometheus"
cat > "$test_dir/bin/gh" <<'GH'
#!/usr/bin/env bash
set -euo pipefail
[[ $1 == api && $2 == --paginate && $3 == --slurp && $4 == "repos/$GITHUB_REPOSITORY/commits/"*/pulls ]]
cat -- "$PULLS_RESPONSE"
GH
chmod +x "$test_dir/bin/gh"

cd -- "$test_dir/repo"
git init --quiet
git config user.name 'Release test'
git config user.email 'release-test@example.com'
printf 'module go.opentelemetry.io/otel\n' > go.mod
printf 'module go.opentelemetry.io/otel/exporters/prometheus\n' > exporters/prometheus/go.mod

commit_versions() {
  cat > versions.yaml <<YAML
module-sets:
  experimental-metrics:
    version: "$2"
    modules:
      - go.opentelemetry.io/otel/exporters/prometheus
  stable-v1:
    version: "$1"
    modules:
      - go.opentelemetry.io/otel
  experimental-logs:
    version: "$3"
    modules:
      - go.opentelemetry.io/otel/log
  experimental-schema:
    version: v0.0.19
    modules:
      - go.opentelemetry.io/otel/schema
YAML
  git add .
  git -c core.hooksPath=/dev/null commit --quiet --no-gpg-sign -m 'Set release versions'
}

set_pull_response() {
  jq -n --arg repo "$GITHUB_REPOSITORY" --arg commit "$1" --arg body "$notes_body" '
    {
      merge_commit_sha: $commit,
      merged_at: "2026-01-01T00:00:00Z",
      base: {ref: "release-test", repo: {full_name: $repo}},
      body: $body
    } as $pr
    | [[$pr | .base.repo.full_name = "elsewhere/opentelemetry-go",
            .base.ref = "other-branch",
            .merged_at = null,
            .merge_commit_sha = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"], [$pr]]
  ' > "$PULLS_RESPONSE"
}

expect_success() {
  local tag=$1
  local commit=$2
  local expected_title=$3
  local title
  set_pull_response "$commit"
  title=$(bash "$metadata_script" "$tag" "$commit" release-test "$test_dir/notes.md")
  if [[ $title != "$expected_title" ]]; then
    printf 'Expected title %s, got %s\n' "$expected_title" "$title" >&2
    return 1
  fi
  cmp "$test_dir/expected-notes.md" "$test_dir/notes.md"
}

expect_failure() {
  local tag=$1
  local commit=$2
  local expected_error=$3
  rm -f -- "$test_dir/notes.md"
  if bash "$metadata_script" "$tag" "$commit" release-test "$test_dir/notes.md" > "$test_dir/title" 2> "$test_dir/error"; then
    printf 'Expected validation to fail for %s\n' "$tag" >&2
    return 1
  fi
  if [[ -e $test_dir/notes.md || -s $test_dir/title ]]; then
    printf 'Validation wrote release metadata for %s\n' "$tag" >&2
    return 1
  fi
  if ! grep -Fq -- "$expected_error" "$test_dir/error"; then
    cat -- "$test_dir/error" >&2
    return 1
  fi
}

notes_body=$'Release notes\n\n- Preserve $(literal text) and `inline code`.\n'
printf '%s\n\n[Verify release archives](https://github.com/%s/blob/%s/RELEASING.md#verify-release-archives)\n' \
  "$notes_body" "$GITHUB_REPOSITORY" "$GITHUB_WORKFLOW_SHA" > "$test_dir/expected-notes.md"

commit_versions v1.47.0 v0.69.0 v0.23.0
commit_versions v1.48.0 v0.70.0 v0.24.0
root_commit=$(git rev-parse HEAD)
expect_success v1.48.0 "$root_commit" v1.48.0/v0.70.0/v0.24.0
commit_versions v1.49.0-rc.1 v0.70.0 v0.24.0
expect_success v1.49.0-rc.1 "$(git rev-parse HEAD)" v1.49.0-rc.1
commit_versions v1.49.0-rc.1 v0.70.1 v0.24.0
expect_success exporters/prometheus/v0.70.1 "$(git rev-parse HEAD)" go.opentelemetry.io/otel/exporters/prometheus@v0.70.1

set_pull_response "$root_commit"
expect_failure v1.47.0 "$root_commit" 'does not match a changed module set'
expect_failure exporters/prometheus/v0.0.19 "$root_commit" 'does not match a changed module set'
printf '[[]]\n' > "$PULLS_RESPONSE"
expect_failure v1.48.0 "$root_commit" 'found 0'
set_pull_response "$root_commit"
jq '.[1] += .[1]' "$PULLS_RESPONSE" > "$test_dir/ambiguous.json"
mv "$test_dir/ambiguous.json" "$PULLS_RESPONSE"
expect_failure v1.48.0 "$root_commit" 'found 2'
notes_body=$' \n\t'
set_pull_response "$root_commit"
expect_failure v1.48.0 "$root_commit" 'empty body'

printf 'Release metadata tests passed\n'
