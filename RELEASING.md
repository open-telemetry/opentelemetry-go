# Release Process

## Create a `Version Release` issue

Create a `Version Release` issue to track the release process.

## Semantic Convention Upgrade

### Semantic Convention Generation

New versions of the [OpenTelemetry Semantic Conventions] mean new versions of the `semconv` package need to be generated.
The `semconv-generate` make target is used for this.

1. Set the `TAG` environment variable to the semantic convention tag you want to generate.
2. Run the `make semconv-generate ...` target from this repository.

For example,

```sh
export TAG="v1.45.0" # Change to the release version you are generating.
make semconv-generate # Uses the exported TAG.
```

This should create a new sub-package of [`semconv`](./semconv).
Ensure things look correct before submitting a pull request to include the addition.

The `CHANGELOG.md` should also be updated to reflect the new changes:

```md
- The `go.opentelemetry.io/otel/semconv/<NEW VERSION>` package. The package contains semantic conventions from the `<NEW VERSION>` version of the OpenTelemetry Semantic Conventions. See the [migration documentation](./semconv/<NEW VERSION>/MIGRATION.md) for information on how to upgrade from `go.opentelemetry.io/otel/semconv/<PREVIOUS VERSION>`. (#PR_NUMBER)
```

> **Tip:** Change to the release and prior version to match the changes

### Update semconv imports

Once the new semconv module has been generated, update all semconv imports throughout the codebase to reference the new version:

```go
// Before
semconv "go.opentelemetry.io/otel/semconv/v1.44.0"
"go.opentelemetry.io/otel/semconv/v1.44.0/otelconv"


// After
semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
"go.opentelemetry.io/otel/semconv/v1.45.0/otelconv"
```

Once complete, run `make` to check for any compilation or test failures.

#### Handling attribute changes

Some semconv releases might add new attributes or impact attributes that are currently being used. Changes could stem from a simple renaming, to more complex changes like merging attributes and property values being changed.

One should update the code to the new attributes that supersede the impacted ones, hence sticking to the semantic conventions. However, legacy attributes might still be emitted in accordance to the `OTEL_SEMCONV_STABILITY_OPT_IN` environment variable.

For an example on how such migration might have to be tracked and performed, see issue [#7806](https://github.com/open-telemetry/opentelemetry-go/issues/7806).

### Go contrib linter update

Update [.golangci.yml](https://github.com/open-telemetry/opentelemetry-go-contrib/blob/main/.golangci.yml) in [opentelemetry-go-contrib](https://github.com/open-telemetry/opentelemetry-go-contrib/) to mandate the new semconv version.

## Breaking changes validation

You can run `make gorelease` which runs [gorelease](https://pkg.go.dev/golang.org/x/exp/cmd/gorelease) to ensure that there are no unwanted changes made in the public API.

You can check/report problems with `gorelease` [here](https://golang.org/issues/26420).

## Verify changes for contrib repository

If the changes in the main repository are going to affect the contrib repository, it is important to verify that the changes are compatible with the contrib repository.

Follow [the steps](https://github.com/open-telemetry/opentelemetry-go-contrib/blob/main/RELEASING.md#verify-otel-changes) in the contrib repository to verify OTel changes.

## Pre-Release

First, decide which module sets will be released and update their versions
in `versions.yaml`.  Commit this change to a new branch.

Update go.mod for submodules to depend on the new release which will happen in the next step.

1. Run the `prerelease` make target. It creates a branch
    `prerelease_<module set>_<new tag>` that will contain all release changes.

    ```
    make prerelease MODSET=<module set>
    ```

2. Verify the changes.

    ```
    git diff ...prerelease_<module set>_<new tag>
    ```

    This should have changed the version for all modules to be `<new tag>`.
    If these changes look correct, merge them into your pre-release branch:

    ```go
    git merge prerelease_<module set>_<new tag>
    ```

3. Update the [Changelog](./CHANGELOG.md).
   - Make sure all relevant changes for this release are included and are written in language that non-contributors to the project can understand.
       To verify this, you can look directly at the commits since the `<last tag>`.

       ```
       git --no-pager log --pretty=oneline "<last tag>..HEAD"
       ```

   - Move all the `Unreleased` changes into a new section following the title scheme (`[<new tag>] - <date of release>`).
   - Make sure the new section is under the comment for released section, like `<!-- Released section -->`, so it is protected from being overwritten in the future.
   - Update all the appropriate links at the bottom.

4. Push the changes to upstream and create a Pull Request on GitHub.
    Be sure to include the curated changes from the [Changelog](./CHANGELOG.md) in the description.

## Tag

Once the Pull Request with all the version changes has been approved and merged it is time to tag the merged commit.

***IMPORTANT***: It is critical you use the same tag that you used in the Pre-Release step!
Failure to do so will leave things in a broken state. As long as you do not
change `versions.yaml` between pre-release and this step, things should be fine.

***IMPORTANT***: [There is currently no way to remove an incorrectly tagged version of a Go module](https://github.com/golang/go/issues/34189).
It is critical you make sure the version you push upstream is correct.
[Failure to do so will lead to minor emergencies and tough to work around](https://github.com/open-telemetry/opentelemetry-go/issues/331).

1. For each module set that will be released, run the `add-tags` make target
   using the `<commit-hash>` of the commit on the main branch for the merged Pull Request.

   ```
   make add-tags MODSET=<module set> COMMIT=<commit hash>
   ```

   It should only be necessary to provide an explicit `COMMIT` value if the
   current `HEAD` of your working directory is not the correct commit.

2. Push the release tags to the upstream remote (`github.com/open-telemetry/opentelemetry-go.git`).
   For a stable release, push the root tag on its own before pushing the submodule tags.
   A new root tag such as `v1.48.0` starts the release draft workflow.
   GitHub [omits tag push events] when a single push includes more than three tags.

   ```
   git push upstream <new-tag>
   git push upstream <submodule-path>/<new-tag>
   ...
   ```

[omits tag push events]: https://docs.github.com/en/actions/reference/workflows-and-actions/events-that-trigger-workflows#push

## Draft and publish the GitHub release

The [release draft workflow](./.github/workflows/prerelease.yml) copies the notes from the merged release PR and derives the title from the changes in `versions.yaml`.
It also includes module-set versions listed in a newly added changelog release heading, allowing an initial version assigned before the release PR.
It creates a GitHub release draft and uploads two full-repository source archives, `SHA256SUMS`, and a keyless Cosign verification bundle for each of those three files.

To prepare a draft for a release candidate or module-path tag, or to recover a missed tag push, run the workflow from `main` and supply the existing tag.
Use **Run workflow** in GitHub Actions or pass the tag with the GitHub CLI.

```sh
gh workflow run prerelease.yml --repo open-telemetry/opentelemetry-go --ref main \
  -f tag=v1.48.0
```

Replace `v1.48.0` with the release tag, including the module path for a submodule release.
After the workflow succeeds, review the draft title and notes, confirm all six assets are present, and [verify the archives](#verify-release-archives).
When publishing, keep release candidates marked as prereleases and reserve **Latest** for the stable root release.
GitHub locks the assets and generates a [release attestation] when the immutable release is published.

[release attestation]: https://docs.github.com/en/code-security/concepts/supply-chain-security/immutable-releases

## Verify release archives

Use the uploaded archives in the GitHub release's **Assets** list, together with `SHA256SUMS` and the three corresponding `.bundle.json` files.
The archive base name is `opentelemetry-go-` followed by the tag with each `/` replaced by `-`.
For example, `exporters/prometheus/v0.59.1` yields the base name `opentelemetry-go-exporters-prometheus-v0.59.1`.
Download the files into an empty directory with the GitHub CLI.

```sh
repo=open-telemetry/opentelemetry-go
tag=YOUR_RELEASE_TAG
archive="opentelemetry-go-$(printf '%s' "$tag" | tr '/' '-')"
gh release download "$tag" --repo "$repo" \
  --pattern "${archive}.tar.gz*" --pattern "${archive}.zip*" --pattern 'SHA256SUMS*'
```

Run the following checks with [Cosign] installed.
The commands verify the checksum manifest using the exact signer identity for a tag push or a manual dispatch from `main`.
They use the identity that verified the manifest to verify both archives.
Then check the tag and commit recorded in the signed manifest and verify the archive checksums.

```sh
(
  set -e
  workflow="https://github.com/$repo/.github/workflows/prerelease.yml"

  verify_bundle() {
    cosign verify-blob --bundle "$1.bundle.json" \
      --certificate-identity "$identity" \
      --certificate-oidc-issuer https://token.actions.githubusercontent.com "$1"
  }

  identity="$workflow@refs/tags/$tag"
  if manifest_verification=$(verify_bundle SHA256SUMS 2>&1); then
    printf '%s\n' "$manifest_verification"
  else
    identity="$workflow@refs/heads/main"
    verify_bundle SHA256SUMS
  fi
  verify_bundle "${archive}.tar.gz"
  verify_bundle "${archive}.zip"

  commit=$(gh api "repos/$repo/commits/refs/tags/$tag" --jq '.sha')
  grep -Fx "# tag: $tag" SHA256SUMS
  grep -Fx "# commit: $commit" SHA256SUMS
  sha256sum --check SHA256SUMS
)
```

[Cosign]: https://docs.sigstore.dev/cosign/verifying/verify/

## Post-Release

### Contrib Repository

Once verified be sure to [make a release for the `contrib` repository](https://github.com/open-telemetry/opentelemetry-go-contrib/blob/main/RELEASING.md) that uses this release.

### Website Documentation

Update the [Go instrumentation documentation] in the OpenTelemetry website under [content/en/docs/languages/go].
Importantly, bump any package versions referenced to be the latest one you just released and ensure all code examples still compile and are accurate.

[OpenTelemetry Semantic Conventions]: https://github.com/open-telemetry/semantic-conventions
[Go instrumentation documentation]: https://opentelemetry.io/docs/languages/go/
[content/en/docs/languages/go]: https://github.com/open-telemetry/opentelemetry.io/tree/main/content/en/docs/languages/go

### Close the milestone

Once a release is made, ensure all issues that were fixed and PRs that were merged as part of this release are added to the corresponding milestone.
This helps track what changes were included in each release.

- To find issues that haven't been included in a milestone, use this [GitHub search query](https://github.com/open-telemetry/opentelemetry-go/issues?q=is%3Aissue%20no%3Amilestone%20is%3Aclosed%20sort%3Aupdated-desc%20reason%3Acompleted%20-label%3AStale%20linked%3Apr)
- To find merged PRs that haven't been included in a milestone, use this [GitHub search query](https://github.com/open-telemetry/opentelemetry-go/pulls?q=is%3Apr+no%3Amilestone+is%3Amerged).

Once all related issues and PRs have been added to the milestone, close the milestone.

### Close the `Version Release` issue

Once the todo list in the `Version Release` issue is complete, close the issue.
