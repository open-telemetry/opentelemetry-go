# chlog requirements

This document specifies `chlog`, a Go tool for managing changelog fragments and
preparing a repository's combined project changelog.

Each requirement has a stable ID, a title, a rationale, and acceptance criteria.
Constraints identify relevant boundaries. Requirement IDs remain stable when
the document is reorganized.

## Repository context

- The [contribution guide](../../../CONTRIBUTING.md) currently asks contributors
  to edit the root [changelog](../../../CHANGELOG.md) and add the PR number.
- The [release guide](../../../RELEASING.md) selects module sets and updates
  [versions.yaml](../../../versions.yaml) before preparing release notes. The
  [versioning policy](../../../VERSIONING.md) continues to govern releases.
- Existing CI checks for a changelog file change and separately protects released
  content. The protected range includes the release references and the
  `Unreleased` comparison reference.
- Existing local commands share the `internal/tools` Go module. Its current
  `make test-tools` coverage does not recurse into nested modules; a separate
  `chlog` module needs explicit build and test integration.

## Requirements

**Title:** Tool boundary

**ID:** CHLOG-001

**Requirement:** Provide a standalone Go command named `chlog` in its own module,
`go.opentelemetry.io/otel/internal/tools/chlog`, at `internal/tools/chlog`. Give it
its own `go.mod`, `go.sum`, dependencies, and independently versioned module
releases. It manages local fragments and prepares the target repository's
combined root `CHANGELOG.md`.

**Rationale:** A separate module lets core and contrib pin and reuse the same CLI
without sharing the parent tools module's dependency graph or copying its source.
This adds a module to maintain and requires independent versioning and CI
coverage.

**Constraints:** V1 does not generate module-specific release bodies, access
GitHub, mutate Git state, create tags, publish releases, sign artifacts, or bump
versions. Metadata is supplied explicitly or read from local repository files.
The SDK's versioning policy is unchanged. Tool versions are independent of SDK
release sets and use the nested-module tag prefix `internal/tools/chlog/`, such
as `internal/tools/chlog/v0.1.0`, following
[Go module tag conventions](https://go.dev/ref/mod#vcs-version). Keep the module
installable without parent-module code, a core source checkout, a workspace, or
local replacement directives. Repository dependency-management automation must
preserve that property. Reuse is through the CLI; an exported Go library API is
outside scope.

**Acceptance criteria:** Creation, validation, preview, and release preparation
work without network access or GitHub credentials. Running the tool does not
change Git refs, the index, or version configuration. The command builds and
tests from its own module. A separate consumer can install a pinned version with
`go install go.opentelemetry.io/otel/internal/tools/chlog@<version>` and execute
it outside a core checkout. Installation remains valid after repository
dependency-management commands run.

---

**Title:** Fragment storage

**ID:** CHLOG-002

**Requirement:** Store each public changelog entry in one
`.chlog/<descriptive-slug>.yaml` file. Fragment creation supplies an editable
template and refuses to overwrite an existing file.

**Rationale:** Separate files reduce concurrent-edit conflicts. Descriptive names
allow contributors to start before a PR number exists. Multiple unrelated public
changes in one PR can be described independently.

**Acceptance criteria:** Creating a fragment writes its template under `.chlog`.
A second creation targeting the same path fails without changing its contents.
A PR can contain multiple fragments.

---

**Title:** Fragment schema

**ID:** CHLOG-003

**Requirement:** Use the following YAML fields for one entry per file.

| Field | Value | Required |
| --- | --- | --- |
| `category` | One supported category string | Yes |
| `note` | Nonblank Markdown string | Yes |
| `prs` | List of positive PR numbers | Yes; may be empty in draft mode |
| `modules` | Nonempty list of affected Go module paths | Yes |
| `breaking` | Boolean, default `false` | No |
| `module_set_overrides` | Mapping from historical module paths to configured module-set names, default empty | No |

Example fragment:

```yaml
category: fixed
note: |
  Correct span shutdown behavior in `go.opentelemetry.io/otel/sdk`.
  Preserve the caller's cancellation deadline.
prs: [12345]
modules:
  - go.opentelemetry.io/otel/sdk
breaking: false
```

**Rationale:** Structured metadata enables validation and release selection.
Keeping prose in one Markdown field supports detailed notes without additional
fields for each kind of explanation.

**Constraints:** Reject unknown fields, duplicate YAML keys, and invalid field
values. Optional fields use the defaults above when omitted.

**Acceptance criteria:** The example is valid when its module belongs to a
configured set. Omitting optional fields preserves its meaning. Invalid YAML,
unknown fields, duplicate keys, missing required fields, blank notes, and values
of the wrong type fail validation with actionable diagnostics.

---

**Title:** Categories and prose

**ID:** CHLOG-004

**Requirement:** Support the categories `added`, `changed`, `deprecated`,
`removed`, `fixed`, and `security`. Notes support multiline Markdown, including
links, inline code, and explanations. Contributors explicitly supply the prose,
affected paths, and PR references. Use full affected module or package paths
where relevant, following repository guidance.

**Rationale:** Keep a Changelog categories retain the project's familiar
organization. Markdown allows migration guidance and other detail that a short
summary alone cannot express.

**Constraints:** Module metadata identifies actual Go modules. Paths mentioned
in prose may identify packages within those modules; they need not themselves
appear as modules in `versions.yaml`.

**Acceptance criteria:** Every supported category validates. Unsupported
categories fail. Multiline notes retain their Markdown structure when rendered.
A note about `go.opentelemetry.io/otel/sdk/trace` can declare
`go.opentelemetry.io/otel/sdk` as its affected module.

---

**Title:** Module classification

**ID:** CHLOG-005

**Requirement:** Resolve declared affected module paths to module sets using
`versions.yaml`. When a removed or renamed module no longer belongs to a
configured set, allow its fragment to map that path explicitly to an existing
set through `module_set_overrides`.

Example removal fragment:

```yaml
category: removed
note: |
  Remove the deprecated `go.opentelemetry.io/otel/log/global` module.
  Use the corresponding APIs in `go.opentelemetry.io/otel` instead.
prs: [12346]
modules:
  - go.opentelemetry.io/otel/log/global
module_set_overrides:
  go.opentelemetry.io/otel/log/global: stable-v1
```

**Rationale:** Release selection needs a reliable module-to-set mapping. Explicit
historical mappings preserve removal and rename notes without attributing them
to an unrelated surviving module.

**Constraints:** Reject unknown target sets, overrides for paths not declared by
the fragment, overrides for current set members, and explicitly excluded modules.
A module absent from configured sets requires an override. Historical paths do
not have to share the current repository module prefix.

**Acceptance criteria:** Current members resolve through configuration. The
removal example validates when `stable-v1` exists and the removed path is absent
from configured sets. Missing or unused overrides, unknown sets, current-member
overrides, and excluded-module targets fail validation.

---

**Title:** Drafts and PR references

**ID:** CHLOG-006

**Requirement:** Normal validation, CI validation, and release preparation
require at least one positive PR number per fragment. Explicit draft validation
and draft preview modes permit an empty `prs` list. Support multiple PR numbers
for one entry.

**Rationale:** Contributors can author notes before opening a PR while merged
and released entries remain traceable. Multiple references support an entry
covering related PRs.

**Constraints:** Draft mode relaxes only the requirement for PR numbers. Local
validation checks the supplied values without querying GitHub or determining
whether a number belongs to a PR rather than an issue. Contributors must supply
PR numbers.

**Acceptance criteria:** A complete fragment with `prs: []` passes draft
validation and fails normal validation and release preparation. Positive PR
numbers pass in either mode; nonpositive and noninteger values fail. Draft
preview works without inventing a PR reference.

---

**Title:** CLI capabilities

**ID:** CHLOG-007

**Requirement:** Provide fragment creation, validation, preview, and release
preparation commands. Use exit statuses suitable for scripts, emit Markdown on
stdout where applicable, and send actionable diagnostics to stderr.

**Rationale:** The same tool can support local authoring, maintainer review, and
CI without separate implementations of its rules.

**Constraints:** Validation and preview are read-only. Command syntax must make
draft behavior and release mutations explicit. Exact flags are implementation
details provided they satisfy these requirements.

**Acceptance criteria:** Validation success and failure have distinguishable
exit statuses. Invalid input identifies the relevant file and problem.
Validation and preview leave repository file contents unchanged, and diagnostic
output does not corrupt Markdown emitted on stdout.

---

**Title:** Deterministic rendering

**ID:** CHLOG-008

**Requirement:** Render the headings `Added`, `Changed`, `Deprecated`, `Removed`,
`Fixed`, and `Security` in that order. Omit empty categories and sort entries by
filename within each category. Preserve multiline Markdown, append supplied PR
references as `(#12345, #12346)`, and prefix breaking entries with
`⚠️ **Breaking Change:**`.

**Rationale:** Predictable output makes previews reproducible and generated
diffs easier to review. Consistent references and breaking-change indicators
retain the project's existing presentation conventions.

**Acceptance criteria:** Identical inputs produce identical Markdown regardless
of filesystem enumeration order. Empty categories are absent. A note with
continuation paragraphs and multiple PRs retains its structure and references.
An entry marked `breaking: true` receives the documented prefix.

---

**Title:** Release inputs

**ID:** CHLOG-009

**Requirement:** Release preparation requires an explicit selection of module
sets and an explicit release date. Read versions from maintainer-updated
`versions.yaml`. Form the displayed heading from selected versions in
configuration order, without leading `v` prefixes, using the existing
slash-separated format and `YYYY-MM-DD` date. Link it through a qualified
reference key as specified in CHLOG-011. Support configured prerelease versions.

**Rationale:** The configuration supplies authoritative versions, but the tool
cannot infer which sets participate in a release. Explicit dates make output
reproducible.

**Constraints:** V1 selects whole module sets. It does not independently select
modules within a set or increment configured versions.

**Acceptance criteria:** With selected versions `v1.49.0` and `v0.71.0`, a date
of `2027-01-07` produces a heading displaying the linked version list
`1.49.0/0.71.0` followed by `- 2027-01-07`, in configuration order. Unselected
sets are omitted. Prerelease versions remain intact. Unknown sets and invalid
or missing dates fail before writing; configuration is unchanged.

---

**Title:** Fragment selection

**ID:** CHLOG-010

**Requirement:** Include and consume fragments whose affected sets are selected
for release, for both prereleases and final releases, and retain unrelated
fragments. Later releases include only newly pending fragments; do not copy or
reuse notes from earlier prereleases. If a fragment spans selected and unselected
sets, fail before writing and require the maintainer to split it or expand the
release selection.

**Rationale:** A note must not be consumed before all its affected sets release.
Rejecting partial matches avoids additional per-fragment release state. An
unchanged candidate can become a final release without inventing a public change
or repeating notes already recorded in a prerelease section.

**Constraints:** By default, reject release preparation when no fragments match.
Provide an explicit opt-in to prepare a final release with no new entries; all
selected versions must be final versions for this opt-in. Write its heading and
release reference without an entry list. Do not infer or reconstruct entries
from previously released sections. A selected set may have no direct entries
when another selected set has matching fragments.

**Acceptance criteria:** A stable-only selection retains unrelated experimental
fragments. A fragment affecting both stable and experimental sets blocks a
stable-only release and names the conflicting fragment and sets. Selecting all
its affected sets includes it once. A selection with no matching entries fails
without writes unless the explicit opt-in for an empty final release applies.
Preparing `v1.49.0-rc.1` consumes its fragments. Preparing `v1.49.0` afterwards
with no new fragments succeeds with that opt-in, adds the final heading and
reference with the normal `Unreleased` comparison update, and preserves the RC
section unchanged. No entry list is added. If new fragments exist, the final
release includes only those entries.

---

**Title:** Release references

**ID:** CHLOG-011

**Requirement:** When the target repository's root module set participates, use
its configured tag as the release link target. Otherwise require an explicit
representative module tag matching a selected set and its configured version.
Add the new release reference and update the `Unreleased` comparison reference.
Build URLs from the target repository URL supplied through local inputs.
For every new heading, use an explicit Markdown reference link with a qualified
key derived from the complete mapping of selected module-set names to versions.
Release identity is that mapping, independent of the date or selection argument
order. Distinct identities must have distinct keys after Markdown reference-label
normalization; displayed version numbers alone are not reference identities.

For example, a standalone `experimental-traces` release can use:

```markdown
## [0.1.2][chlog:experimental-traces@0.1.2] - 2027-01-07

[chlog:experimental-traces@0.1.2]: https://github.com/open-telemetry/opentelemetry-go/releases/tag/sdk/trace/x/v0.1.2
```

**Rationale:** Coordinated releases can link to the root tag, while an
experimental-only release needs an appropriate module tag instead. Independent
sets can reach the same version as one another or a historical root release;
qualified keys prevent those releases from conflicting or linking to the wrong
tag while preserving familiar displayed version numbers.

**Constraints:** Resolve references using local inputs. A representative tag
controls links; it does not narrow selection to one module within a set.

**Acceptance criteria:** A root-module release links to its configured `v...`
tag. An experimental-only release accepts a matching module tag and rejects a
missing or mismatched representative tag. The new release heading resolves to
its release URL, and `Unreleased` compares its representative tag with `HEAD`.
Core inputs generate core URLs; contrib inputs generate contrib URLs.
When the historical root `[0.1.2]` reference already exists, a new standalone
`experimental-traces` release at `v0.1.2` succeeds with a different qualified key
pointing to `sdk/trace/x/v0.1.2`. The historical reference remains byte-for-byte
unchanged. Different set/version mappings with equal displayed versions receive
different reference keys; changing only the date or selection argument order
does not create a new release identity.

---

**Title:** Historical preservation

**ID:** CHLOG-012

**Requirement:** Preserve existing protection markers, historical content, and
existing reference definitions byte-for-byte. The permitted changes are inserting
the new release beneath the released-section marker, adding its reference, and
updating the `Unreleased` comparison reference.

**Rationale:** Historical formatting contains valid exceptions. Avoiding
normalization keeps established release notes and links intact and limits
generated diffs.

**Constraints:** Reject ambiguous or missing markers, conflicting reference keys,
and duplicate release identities before writing. Repeated displayed versions
belonging to different identities are allowed. Detect repeats of legacy releases
using their existing release-tag targets rather than version labels alone. Do
not rewrite legacy headings or reference definitions to adopt the new keys, or
apply new fragment rules to historical entries.

**Acceptance criteria:** Existing release text, multiline entries, legacy
headings, and reference definitions are unchanged after release preparation,
apart from the explicitly permitted comparison update. Missing or ambiguous
markers, missing or conflicting target references, and duplicate release
identities fail without modifying files. Preparing the same selected sets and
versions again with a different date is rejected. A distinct release displaying
an existing version, as in CHLOG-011's historical collision scenario, is accepted.

---

**Title:** Safe writes and recovery

**ID:** CHLOG-013

**Requirement:** Provide a release dry run. Persist the changelog update before
deleting consumed fragments. Preserve notes on failure, detect interrupted
cleanup, and provide actionable recovery that prevents duplicate release entries.

**Rationale:** Filesystem errors and interruption must not silently lose notes
or make already-published entries eligible for another release.

**Constraints:** Validate inputs and release selection before writing. Block
another release from duplicating entries awaiting cleanup. Do not assume changes
to several files are one atomic filesystem operation.

**Acceptance criteria:** A dry run reports the proposed release content and
fragments to consume without changing files. Failure to persist the changelog
leaves every fragment intact. Cleanup failure or interruption preserves the
rendered notes and exposes recoverable pending work. Retrying or attempting a
later release cannot duplicate those entries before recovery completes.

---

**Title:** CI integration

**ID:** CHLOG-014

**Requirement:** During adoption, replace the current changelog file-presence
check with a fragment-aware check requiring fragment additions or modifications.
Preserve the existing `dependencies`, `Skip Changelog`, and `[chore]` exemptions
from requiring an entry. Validate fragment correctness even on exempt PRs.

**Rationale:** CI makes the contributor workflow enforceable while retaining
existing maintenance exemptions. An exemption from supplying an entry must not
allow invalid fragments to enter the repository.

**Constraints:** Retain released-history protection. Release PR guidance must
require both `Skip Changelog` and `Unlock Released Changelog`: releases consume
fragments and update protected content, including references.

**Acceptance criteria:** A nonexempt PR without a fragment addition or
modification fails the presence check; deletion alone does not qualify. Existing
exemptions bypass only that check. Invalid fragments fail strict validation
regardless of exemptions. A release PR using both documented labels can pass
the presence and released-history checks.

---

**Title:** Migration and guidance

**ID:** CHLOG-015

**Requirement:** During tool adoption, convert existing `Unreleased` entries
into reviewed fragments that preserve their meaning and references. Subsequently,
normal PRs edit fragments and the root changelog is generated during release
preparation. Update contributor, agent, release, and Makefile guidance and
integration for this workflow.

**Rationale:** Converting pending entries establishes a single source of pending
notes immediately, without a period of dual-input handling. Updated guidance
makes the workflow discoverable to contributors and maintainers.

**Constraints:** A general migration command is not required. After adoption,
hand-written pending entries in the root changelog cause release preparation to
fail with guidance. Migration affects pending entries, not released history.

**Acceptance criteria:** Every former pending entry has a reviewed fragment or
fragments preserving its meaning and references, with verified module metadata.
After migration, fragment preview represents all pending notes and the root
`Unreleased` section contains no hand-written entries. Adding such an entry
causes release preparation to fail before writing. Documentation and Makefile
integration cover creation, strict and draft validation, preview, release
selection, required labels, and recovery.

---

**Title:** Verification

**ID:** CHLOG-016

**Requirement:** Verify the implementation against the acceptance criteria in
this document, including schema validation, drafts, references, module overrides,
Markdown rendering, release selection, prereleases, links, history preservation,
migration completeness, dry runs, and interrupted-operation recovery. Cover
qualified release identities and final releases with no new entries explicitly.

**Rationale:** The tool manages release information and consumes source files;
tests must cover both correct output and prevention of data loss.

**Constraints:** Implementation verification includes `make test-tools` alongside
the applicable repository checks. Extend the target and its CI coverage to
explicitly build and test the nested `chlog` module; testing the parent module
alone does not cover it. Module discovery, dependency management, and release
configuration must recognize `chlog` as independently versioned tooling.
Documentation changes also follow repository Markdown and spelling checks.

**Acceptance criteria:** Automated tests exercise the relevant success and
failure scenarios above, including changelog-write failure, cleanup interruption,
and retries without duplicate entries. Include the historical root/traces version
collision, rejection of a repeated identity with a different date, and a final
release after an RC with no new fragments and the explicit opt-in. Verify that
final releases do not copy prior RC notes. Include installation from a separate
consumer and representative core and contrib repository fixtures. The tools CI
job runs the nested module's tests, and `make test-tools` and required repository
checks pass.

---

**Title:** Reuse in core and contrib

**ID:** CHLOG-017

**Requirement:** The same version-pinned CLI must support
`open-telemetry/opentelemetry-go` and `open-telemetry/opentelemetry-go-contrib`.
Operate on the target repository's working directory, fragments, changelog, and
`versions.yaml`. Obtain its root module identity and repository URL from local
inputs rather than assuming core's module prefix, module-set names, or GitHub
URL.

**Rationale:** Sharing one implementation keeps fixes and behavior consistent
across both repositories. Repository-specific inputs allow reuse without forks
or source duplication.

**Constraints:** Reuse targets the compatible fragment and module-set workflows
in core and contrib. It does not require a general-purpose changelog framework
or a public Go library. Consumers can install or pin the CLI as a development
tool without adding it to released telemetry libraries' dependency graphs.

**Acceptance criteria:** From a contrib-shaped working directory outside the
core checkout, the installed command validates contrib module paths and renders
releases using contrib's sets, versions, and URLs. The same binary handles core
fixtures using core's metadata and URLs. Neither case requires copying tool
sources or changing the executable.
