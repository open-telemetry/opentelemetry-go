# Profiles SDK

## Abstract

`go.opentelemetry.io/otel/sdk/profile` provides an experimental Go Profiles SDK and built-in Go runtime profiler targeting the Alpha [OpenTelemetry Profiles specification](https://github.com/open-telemetry/opentelemetry-specification/blob/main/specification/profiles/README.md) (`v1development`).

This design is part of [#8449](https://github.com/open-telemetry/opentelemetry-go/issues/8449) and accompanies the upstream Profiles SDK OTEP ([opentelemetry-specification#5476](https://github.com/open-telemetry/opentelemetry-specification/pull/5476)). The prototype stack lives in:

- [#9545](https://github.com/open-telemetry/opentelemetry-go/pull/9545): core `go.opentelemetry.io/otel/sdk/profile` and `go.opentelemetry.io/otel/sdk/profile/profiledata`
- [#9558](https://github.com/open-telemetry/opentelemetry-go/pull/9558): `sdk/profile/internal/pprof` decoder, delta subtraction, build IDs, and converter
- [#9559](https://github.com/open-telemetry/opentelemetry-go/pull/9559): `sdk/profile` `RuntimeProducer`
- [#9546](https://github.com/open-telemetry/opentelemetry-go/pull/9546): `go.opentelemetry.io/otel/exporters/otlp/otlpprofile/otlpprofilehttp`
- [#9547](https://github.com/open-telemetry/opentelemetry-go/pull/9547): `go.opentelemetry.io/otel/exporters/otlp/otlpprofile/otlpprofilegrpc`

## Background

Out-of-process eBPF profilers such as [opentelemetry-ebpf-profiler](https://github.com/open-telemetry/opentelemetry-ebpf-profiler) collect low-overhead profiles across hosts without code changes, but cannot run in restricted environments without eBPF privileges and do not yet cover every Go runtime-internal profile kind: live heap (`inuse_space`, `inuse_objects`), Go allocation rates (`alloc_space`, `alloc_objects`), goroutine stacks, mutex contention, and blocking profiles.

The Go Profiles SDK fills that gap with four design goals:

- Collect live heap, interval-delta allocations, and goroutine snapshots by default without mutating global Go runtime profiling rates or claiming the single process-wide CPU profiler.
- Keep `go.opentelemetry.io/otel/sdk/profile` free of protobuf and additional third-party dependencies beyond those inherited from existing OpenTelemetry modules, and keep `otlpprofilehttp` free of `google.golang.org/grpc` by using `go.opentelemetry.io/proto/slim/otlp`.
- Reuse the pull-oriented `Provider`, `Producer`, `Reader`, and `Exporter` architecture from `go.opentelemetry.io/otel/sdk/metric`, sealed `Option` interfaces, and existing OTLP exporter patterns.
- Emit deduplicated, orphan-free `ProfilesDictionary` payloads that pass [sig-profiling/profcheck](https://github.com/open-telemetry/sig-profiling/tree/main/profcheck).

## Module structure

Modules use singular `profile` to match `sdk/trace`, `sdk/metric`, `sdk/log`, and `exporters/otlp/otlp{trace,metric,log}`. All profiling modules start in the `v0.0.0` experimental module set in `versions.yaml`.

SDK module:

- `go.opentelemetry.io/otel/sdk/profile`: `ProfilerProvider`, `Producer`, `RuntimeProducer`, `Reader`, `ManualReader`, `PeriodicReader`, `Exporter`
- `go.opentelemetry.io/otel/sdk/profile/profiledata`: protobuf-free SDK profile data model

Exporter modules:

- `go.opentelemetry.io/otel/exporters/otlp/otlpprofile/otlpprofilehttp`
- `go.opentelemetry.io/otel/exporters/otlp/otlpprofile/otlpprofilegrpc`
- Future: `go.opentelemetry.io/otel/exporters/stdout/stdoutprofile`

## Pipeline architecture

```mermaid
flowchart LR
    PP["ProfilerProvider (+ Resource)"] -->|registers| PR["PeriodicReader (interval / timeout)"]
    PP -->|registers| MR["ManualReader (Collect)"]
    RP1["RuntimeProducer (runtime/pprof)"] --> PR
    CP["Custom Producer"] --> PR
    RP2["RuntimeProducer (runtime/pprof)"] --> MR
    PR --> EXP["Exporter"]
    EXP --> HTTP["otlpprofilehttp (proto/slim/otlp)"]
    EXP --> GRPC["otlpprofilegrpc (proto/otlp)"]
    HTTP --> RCV["OTLP Receiver (/v1development/profiles)"]
    GRPC --> RCV
```

## Data model (`profiledata`)

`go.opentelemetry.io/otel/sdk/profile/profiledata` mirrors the OTLP Profiles `v1development` hierarchy as a direct Go object graph without exposing protobuf generated types or `ProfilesDictionary` indices in the SDK API:

- `ResourceProfiles` holds `*resource.Resource` and `[]ScopeProfiles`.
- `ScopeProfiles` holds `instrumentation.Scope` and `[]Profile`.
- `Profile` holds `SampleType`, `Samples`, `Time`, `Duration`, `PeriodType`, `Period`, `ProfileID`, `DroppedAttributesCount`, `OriginalPayloadFormat`, `OriginalPayload`, and `Attributes`.
- `Sample` holds `Stack []*Location`, `Values []int64`, `Timestamps []time.Time`, `Attributes []Attribute`, and `Link`.
- `Location`, `Mapping`, `Line`, `Function`, `ValueType`, `Link` (`trace.TraceID`, `trace.SpanID`), and `Attribute` (`attribute.Key`, `attribute.Value`, optional UCUM `Unit`).

`ProfilesDictionary` is an OTLP wire-encoding concern rather than an SDK data-model type. Producers and readers work with direct Go structs and shared `*Location` and `*Mapping` pointers within a batch, while OTLP exporters (`otlpprofilehttp` and `otlpprofilegrpc`) own constructing the deduplicated, orphan-free `ProfilesDictionary` (all seven tables, including `StackTable`) during serialization, caching dictionary indices by pointer identity before falling back to content deduplication.

`profiledata.Attribute` represents OTLP `KeyValueAndUnit`: it holds `attribute.Key`, structured `attribute.Value`, and the optional UCUM `Unit` string (`attribute.Set` cannot represent `Unit`).

Because `Profile`, `Sample`, `Location`, and `Mapping` store attributes as `[]Attribute` slices rather than `attribute.Set` and `attribute.MapValue` can carry duplicate keys, `sdk/profile` normalizes attributes once per collected batch at the collection boundary, before `Collect` returns or the batch reaches exporters. While `ProfilesDictionary.attribute_table` may hold multiple entries with the same key across a batch, `profiles.proto` requires unique keys within each referencing `attribute_indices` list; top-level keys in each `[]Attribute` slice are therefore deduplicated with last-value-wins semantics (preserving the winning entry's `Unit`), and nested maps and slices are deduplicated and depth-limited in a single pass via `internal/shared/attrnorm` (`dedup.go.tmpl` generated with `DepthLimit: true`). Copy-on-change updates preserve producer-owned data, clone modified shared `*Location` and `*Mapping` pointers once per batch so pointer identity stays intact, and keep scalar attributes on the fast path.

Keeping `profiledata` as a separate package mirrors `sdk/metric/metricdata` and avoids `profile.Profile` stuttering while separating the data schema from pipeline lifecycle types and options. Packages that only build, convert, transform, or test profile payloads (`sdk/profile/internal/pprof`, `otlpprofile*/internal/transform`, third-party converters or custom producers relying on structural typing, and a future `profiledata/profiledatatest` helper matching `metricdatatest`) can import only `profiledata` without pulling in `ProfilerProvider`, readers, or `RuntimeProducer`.

## ProfilerProvider

`ProfilerProvider` coordinates a single `*resource.Resource` (defaulting to `resource.Default()`) and registered `Reader` instances:

```go
type ProfilerProvider struct { /* ... */ }

func NewProfilerProvider(options ...Option) *ProfilerProvider
func (*ProfilerProvider) ForceFlush(ctx context.Context) error
func (*ProfilerProvider) Shutdown(ctx context.Context) error

type Option interface { /* unexported */ }
func WithResource(res *resource.Resource) Option
func WithReader(r Reader) Option
```

`Shutdown` is idempotent (`sync.Once`) and shuts down registered readers, which run any final collection and export before shutting down their attached producers implementing `Shutdown(context.Context) error`.

## Producer and RuntimeProducer

`Producer` is the single-method extension point for profile sources:

```go
type Producer interface {
	Produce(ctx context.Context) ([]profiledata.ScopeProfiles, error)
}
```

Producers that hold runtime state may also implement `Shutdown(context.Context) error`, which their owning reader invokes during shutdown. `WithProducer(p)` returns a `ReaderOption` accepted only by `ManualReader` and `PeriodicReader`, matching `sdk/metric.WithProducer`.

`Producer.Produce` must be safe for concurrent calls. On `Shutdown`, a reader immediately rejects new `Collect` calls with `ErrReaderShutdown`, and `PeriodicReader` stops its background loop and completes its final collection before shutting down attached producers. Readers do not wait for unrelated concurrent `Collect` calls to drain before invoking producer `Shutdown`, because waiting could stall teardown when `Shutdown` is needed to unblock a stuck `Produce`. Producers implementing `Shutdown` must synchronize `Shutdown` with `Produce` and handle `Produce` calls that overlap with or arrive after shutdown.

Keeping `WithProducer` reader-only avoids implicit provider-level sharing and makes sharing a producer instance an explicit user action, since `RuntimeProducer` is stateful by default. Attach a separate `RuntimeProducer` to each reader when readers need independent intervals, and do not pass the same stateful producer instance to multiple readers. When multiple destinations need the same collected batch, including process-wide CPU profiling where Go permits only one active profiler, attach one producer to a single reader and fan out at the `Exporter` layer instead.

`RuntimeProducer` collects profiles from Go's `runtime/pprof` and decodes them with an internal zero-dependency pprof wire decoder (`sdk/profile/internal/pprof`):

```go
type RuntimeProducer struct { /* ... */ }

func NewRuntimeProducer(opts ...RuntimeProducerOption) *RuntimeProducer
func (*RuntimeProducer) Produce(ctx context.Context) ([]profiledata.ScopeProfiles, error)
func (*RuntimeProducer) Shutdown(ctx context.Context) error

type RuntimeProducerOption interface { /* unexported */ }
func WithoutHeapProfile() RuntimeProducerOption
func WithoutAllocsProfile() RuntimeProducerOption
func WithoutGoroutineProfile() RuntimeProducerOption
func WithCPUProfile() RuntimeProducerOption
```

| Profile kind | Default | Mode | Scope suffix | Runtime side effects |
| :--- | :--- | :--- | :--- | :--- |
| Live heap (`inuse_space`, `inuse_objects`) | Enabled | Instantaneous snapshot | `.../runtime/heap` | None |
| Allocations (`alloc_space`, `alloc_objects`) | Enabled | Interval delta | `.../runtime/allocs` | None |
| Goroutines (`goroutine`) | Enabled | Instantaneous snapshot | `.../runtime/goroutine` | Two brief STW pauses and a live-goroutine stack walk per collection, adding latency and allocations at high goroutine counts (disable via `WithoutGoroutineProfile`) |
| CPU (`cpu`, `samples`) | Opt-in (`WithCPUProfile`) | Double-buffered continuous window | `.../runtime/cpu` | Claims process-wide `pprof.StartCPUProfile`, stopped on `Shutdown` |

`WithoutDeltaProfiles()`, `mutex`, and `block` profiles are deferred from the initial `v0.0.0` `RuntimeProducer`. OTLP Profiles `v1development` has no temporality field to distinguish cumulative from delta `alloc_space`/`alloc_objects` on the wire (see [OTEP #5476](https://github.com/open-telemetry/opentelemetry-specification/pull/5476#discussion_r4738837529)), so backends summing intervals would silently overcount cumulative profiles. Likewise, Go's `mutex` and `block` profiles emit identical `sample_type` pairs (`contentions`/`count` and `delay`/`nanoseconds`), so backends cannot distinguish them on the OTLP wire until the upstream spec defines a profile-identifying attribute (see [spec PR #5409](https://github.com/open-telemetry/opentelemetry-specification/pull/5409#discussion_r4534499496)). Deferring `mutex` and `block` also keeps global runtime rate mutation (`runtime.SetMutexProfileFraction`, `runtime.SetBlockProfileRate`) out of the initial release.

When `mutex` and `block` are added in a follow-up, both will be opt-in with reference-counted rate management on `Shutdown`. For `mutex`, the last `Shutdown` will restore the previous rate returned by `runtime.SetMutexProfileFraction`. Because `runtime.SetBlockProfileRate` exposes no previous rate or getter, enabling `block` profiling will take ownership of the process-wide rate and reset it to `0` on the last `Shutdown`.

Implementation invariants in `RuntimeProducer` and `sdk/profile/internal/pprof`:

- Allocation delta baseline: `NewRuntimeProducer` captures an initial `heap` baseline at construction so the first `Produce` emits allocations since construction, even for short-lived processes that collect only on `Shutdown`. If no baseline exists when `Produce` runs, `Produce` stores that snapshot as the baseline and omits the `allocs` scope instead of emitting cumulative counts since process start. The baseline advances only after `runtime/pprof` write and decode succeed, so a failed collection leaves the previous baseline intact and the next collection covers the uncollected interval without dropping or double-counting samples. `RuntimeProducer` retains one prior snapshot in memory between collections (proportional to distinct allocation call sites in `runtime.MemProfile`), releases it on `Shutdown`, and skips capture and retention when `WithoutAllocsProfile` is set.
- CPU profile contention and first tick: `NewRuntimeProducer(WithCPUProfile())` starts the first double-buffered CPU profiling window at construction, so the first `Produce` stops that window, rotates to the alternate buffer, and emits the CPU samples collected since construction (omitting the `cpu` scope if no samples were recorded). If `pprof.StartCPUProfile` fails at construction because another profiler such as `net/http/pprof` is active, `NewRuntimeProducer` reports the error via `otel.Handle` and leaves CPU profiling inactive. Subsequent `Produce` calls retry `pprof.StartCPUProfile`, returning that error alongside the other enabled profiles if another profiler is still active; once a retry succeeds, that call starts a fresh window and omits the `cpu` scope until the next `Produce`. If restarting CPU profiling fails during buffer rotation, `Produce` still returns the completed window together with the restart error and retries on the next collection.
- Shutdown lifecycle: `RuntimeProducer` synchronizes a latched shutdown state with `Produce`. `Shutdown` is idempotent, calls `pprof.StopCPUProfile` only when this instance owns the active CPU session, and releases retained baselines and CPU buffers even if `ctx` is already canceled. Once shut down, `Produce` returns immediately without collecting, retaining a new baseline, or restarting CPU profiling.
- `BuildIDCache` reads and caches `process.executable.build_id.htlhash`, Go build ID, and GNU ELF build ID per binary path per [Profiles Mappings Attributes](https://github.com/open-telemetry/opentelemetry-specification/blob/main/specification/profiles/mappings.md). Because the Alpha Profiles spec requires every non-sentinel mapping to carry a GNU, Go, or HTL build ID, any pprof mapping for which none of those build IDs can be resolved (including synthetic mappings without a filename, Linux `[vdso]`/`[vsyscall]`, macOS dyld shared-cache dylibs, and deleted or unreadable binaries) is left unset (`Location.Mapping` is `nil`). OTLP then encodes mapping index `0` while preserving stack and function data, verified by pprof fixtures.
- Converted profiles emit `pprof.scope.default_sample_type`, `pprof.scope.sample_type_order`, and `pprof.mapping.*` attributes per [Pprof Compatibility](https://github.com/open-telemetry/opentelemetry-specification/blob/main/specification/profiles/pprof.md). `profile.frame.type` is classified per location rather than assumed globally, because Go CPU profiles can mix Go and C frames in the same stack: emit `go` for confirmed Go frames, `native` for confirmed native frames when no more precise type applies, and omit the attribute when the origin is unknown. A mixed Go/C profile fixture covers this behavior.
- Samples carrying valid trace and span ID pprof labels (currently `otel.trace_id` and `otel.span_id`, pending Profiling SIG alignment) convert to `profiledata.Link` and drop those raw labels from sample attributes.

## Reader, ManualReader, and PeriodicReader

`Reader` mirrors `sdk/metric.Reader` with an unexported `register` method plus `Collect` and `Shutdown`:

```go
type Reader interface {
	register(sdkProducer)
	Collect(ctx context.Context, rp *profiledata.ResourceProfiles) error
	Shutdown(ctx context.Context) error
}
```

`Reader` omits `ForceFlush` (matching `sdk/metric.Reader`), so pull readers do not expose a no-op method. `ProfilerProvider.ForceFlush` type-asserts `interface{ ForceFlush(context.Context) error }` on each registered reader. Matching `sdk/metric.Reader`, a `Reader` instance cannot be registered on more than one `ProfilerProvider`.

- `ManualReader` supports on-demand collection in tests and custom pull pipelines, omits `ForceFlush`, and shuts down its attached producers on `Shutdown`.
- `PeriodicReader` runs a single background goroutine ticking on `WithInterval` (default `60s`) with per-cycle `WithTimeout` (default `30s`). The background loop serializes calls to `Exporter.Export` (never invoking `Export` concurrently on the same exporter) and skips or delays scheduled ticks while an export is still in progress. The reader defers `OTEL_PROFILES_EXPORT_INTERVAL` and `OTEL_PROFILES_EXPORT_TIMEOUT` parsing until those variable names are formalized upstream. Each collect-and-export cycle exports non-empty `ScopeProfiles` even if a producer also returned a non-fatal error (joining collect and export errors) and skips empty batches so payloads satisfy `profcheck`. Its `ForceFlush` method triggers an immediate collect-and-export cycle, resets the ticker, and calls `Exporter.ForceFlush(ctx)`. `Shutdown` stops the loop, runs one final collect-and-export cycle, and always shuts down reader-attached producers and the `Exporter` (joining all errors), even if the final cycle fails or `ctx` expires.

Calling `PeriodicReader.Collect` directly gathers profiles into `rp` without exporting them (matching `sdk/metric.PeriodicReader.Collect`). Even with a single reader and producer, a direct `Collect` call advances stateful producer intervals such as allocation deltas and CPU windows, so the next scheduled export or `ForceFlush` will not include that interval. Call `ForceFlush` instead when you want immediate collection and export.

## Exporter and OTLP transport

```go
type Exporter interface {
	Export(ctx context.Context, rp *profiledata.ResourceProfiles) error
	ForceFlush(ctx context.Context) error
	Shutdown(ctx context.Context) error
}
```

Implementations must be safe for concurrent calls to `Export`, `ForceFlush`, and `Shutdown`, honor `ctx` cancellation and deadlines, treat `rp` as read-only (neither mutate nor retain it after `Export` returns), and enforce outbound request size limits.

Both `otlpprofilehttp` and `otlpprofilegrpc` generate their `internal/transform` package from a single shared `gotmpl` template (`internal/shared/otlp/otlpprofile/transform/profile.go.tmpl`), parameterized by `protoImportPath` (`go.opentelemetry.io/proto/slim/otlp` for HTTP and `go.opentelemetry.io/proto/otlp` for gRPC):

- Dictionary invariants: index 0 of all seven tables (`StringTable`, `MappingTable`, `LocationTable`, `FunctionTable`, `LinkTable`, `AttributeTable`, `StackTable`) holds the zero-value sentinel. Entries are deduplicated by canonical OTLP wire representation (including across Go slice `attribute.Type` variants) and kept orphan-free. String keys and values use dictionary references (`KeyStrindex`, `StringValueStrindex`).
- `otlpprofilehttp` posts to `/v1development/profiles` on `localhost:4318` by default, sets `Content-Type: application/x-protobuf` and a single `OTLP-Profiles-Development-Version` header matching the serialized proto version (currently `1`, overwriting any user-configured header), supports gzip, `Retry-After` retries (`429`, `502`, `503`, `504`), partial-success (`rejected_profiles`) reporting, 64 MiB default max request size (checked via `proto.Size` before marshaling), and 4 MiB max decompressed response size.
- `otlpprofilegrpc` sets a single `otlp-profiles-development-version` gRPC metadata value matching the serialized proto version (currently `1`, overwriting user headers and outgoing `ctx` metadata instead of appending duplicates) and supports TLS/mTLS, gzip, `RetryInfo` throttling, partial-success reporting, and the same 64 MiB default max request size.
- As an explicit exception to deferring unformalized `OTEL_PROFILES_*` SDK variables, both OTLP exporters read `OTEL_EXPORTER_OTLP_PROFILES_*` with fallback to `OTEL_EXPORTER_OTLP_*` from `v0.0.0`, following the uniform `OTEL_EXPORTER_OTLP_<SIGNAL>_*` convention used by all OTLP exporters in this repository. Signal-selection variables such as `OTEL_PROFILES_EXPORTER` are out of scope for `sdk/profile`, matching `sdk/trace`, `sdk/metric`, and `sdk/log` (exporter selection by environment variable belongs in auto-configuration modules such as `autoexport`).
- Both OTLP exporters include `internal/observ` self-observability metrics from `v0.0.0`, gated behind `OTEL_GO_X_OBSERVABILITY` to match the other OTLP exporters.

## Limits

To bound memory and payload sizes against high-cardinality labels, dynamic binary mappings, or oversized inputs without corrupting call stacks:

- pprof decoding (`sdk/profile/internal/pprof`): caps decompressed pprof payloads at `64 MiB` (`1 MiB` max pooled decompression buffer), caps `BuildIDCache` at `256` entries (stopping new insertions once full and resolving overflow paths on demand so hot entries such as the main binary are not wiped), and skips ELF `SHT_NOTE` sections larger than `64 KiB`.
- Attributes (SDK collection boundary): deduplicates top-level keys (last-value-wins) before applying a `128`-attribute count cap and a `64`-level nested map/slice depth cap to `Profile`, `Sample`, `Location`, and `Mapping` attributes (matching `sdk/trace` and `sdk/log` defaults). On `Profile`, only unique attributes truncated beyond `128` increment `Profile.DroppedAttributesCount`; duplicate key overwrites do not count as dropped. Excess `Sample`, `Location`, and `Mapping` attributes are dropped silently because those OTLP messages have no dropped-attribute counter. `Scope.Attributes` applies the same `64`-level depth limit and nested map deduplication (`attrnorm.SetDedupLimitDepth`), matching `sdk/trace` and `sdk/log`. Configurable attribute limits can follow once standardized upstream.
- Samples and locations: `sdk/profile` does not enforce separate per-profile sample or location counts, because silently truncating locations breaks stack traces and dropping tail samples skews profile proportions. Instead, the `64 MiB` pprof decompression cap bounds decoded `RuntimeProducer` output, and exporters bound serialized request sizes.
- Exporters: implementations must enforce request size bounds. Both `otlpprofilehttp` and `otlpprofilegrpc` default to a `64 MiB` max serialized request size (checked via `proto.Size` before sending), and `otlpprofilehttp` caps decompressed responses at `4 MiB`.

## Trace context correlation

`sdk/profile/internal/pprof.Convert` already parses trace and span ID pprof labels (currently `otel.trace_id` and `otel.span_id`) into `profiledata.Sample.Link`, while `RuntimeProducer` does not automatically write goroutine pprof labels when spans start.

Two complementary mechanisms cover trace correlation in Go:

1. In-process pprof labels (planned follow-up): an experimental option constructor in `go.opentelemetry.io/otel/sdk/trace/x` (implementing `Experimental()` and returning `sdk/trace.TracerProviderOption` per `CONTRIBUTING.md`) that enables goroutine pprof label correlation inside `sdk/trace` via structural type assertion and stdlib `runtime/pprof`, without adding experimental API to stable `sdk/trace` or depending on `sdk/profile`. Keeping this in `sdk/trace` avoids API-layer `trace.TracerProvider` wrappers, which break `sdk/trace`'s `defer span.End()` panic recording by inserting an extra call frame before `recover()` and share the API-wrapping drawbacks noted in [specification issue #4429](https://github.com/open-telemetry/opentelemetry-specification/issues/4429#issuecomment-2678489490). A `sdk/trace.SpanProcessor` also cannot propagate label contexts because `OnStart` does not return a `context.Context` and `OnEnd` takes no `context.Context`. Because `link_index` is part of `Sample` identity in `profiles.proto`, trace correlation defaults to sampled recording spans only (matching `TraceBased` exemplars so head sampling does not split identical stacks or fill `link_table` with unexported trace IDs), with an opt-in option to include unsampled recording spans for tail sampling. Because `pprof.SetGoroutineLabels` mutates only the calling goroutine, automatic `Start`/`End` label mutation requires `Start` and `End` to run on the same goroutine in nested order and restores the enclosing local recording span's active labels on `End` (rather than bare `parentCtx` or a remote parent `SpanContext`). For cross-goroutine or overlapping spans, a scoped helper in `sdk/trace/x` derives trace and span IDs from the span context in `ctx` and passes them as labels to `pprof.Do` on the goroutine doing the work. Avoiding preloading span labels into the returned `ctx` keeps `pprof.Do` from leaving those labels installed after the work returns, since `pprof.Do` restores the labels stored in its input context. Stdlib `runtime/pprof` currently attaches goroutine labels to CPU and goroutine profiles, not heap, allocs, mutex, or block profiles.
2. Out-of-process context sharing ([OTEP 4719](https://github.com/open-telemetry/opentelemetry-specification/blob/main/oteps/profiles/4719-process-ctx.md) / [spec PR #5370](https://github.com/open-telemetry/opentelemetry-specification/pull/5370) and [OTEP 4947](https://github.com/open-telemetry/opentelemetry-specification/blob/main/oteps/profiles/4947-thread-ctx.md)): `ProcessContext` publishes process `Resource` for eBPF profilers. Because `ThreadContext`'s ELF TLS mechanism does not map directly to Go's M:N goroutine scheduler, OTEP 4947 proposes a Go-specific path where Go SDKs publish `threadlocal.schema_version = "go_pprof_labels_v1"` in `ProcessContext` so external readers inspect [Go pprof labels](https://github.com/open-telemetry/opentelemetry-ebpf-profiler/blob/main/design-docs/00002-custom-labels/README.md) directly. `opentelemetry-ebpf-profiler` can already read Go pprof labels and export them as sample attributes, while populating `Sample.Link` from separate trace and span ID fields. Aligning how pprof trace and span labels map to `Sample.Link` should therefore include `opentelemetry-ebpf-profiler` alongside `sdk/profile`, while keeping `sdk/profile` decoupled from process-context publication so both evolve independently.

## Benchmarking

Benchmarks cover pprof decoding/conversion (`BenchmarkParseAndConvertHeap`, `BenchmarkRuntimeProducerProduce`), OTLP dictionary construction (`BenchmarkExportRequest`), and exporter `OTEL_GO_X_OBSERVABILITY` enabled vs. disabled overhead (per `CONTRIBUTING.md`) without network I/O. Baseline `benchstat` results are tracked in [#9558](https://github.com/open-telemetry/opentelemetry-go/pull/9558), [#9559](https://github.com/open-telemetry/opentelemetry-go/pull/9559), [#9546](https://github.com/open-telemetry/opentelemetry-go/pull/9546), and [#9547](https://github.com/open-telemetry/opentelemetry-go/pull/9547).

To validate keeping `goroutine` profiling enabled by default in `RuntimeProducer`, [#9559](https://github.com/open-telemetry/opentelemetry-go/pull/9559) will also include parameterized high-goroutine-count benchmarks (1k, 10k, and 100k live goroutines comparing default collection against `WithoutGoroutineProfile`) measuring collection latency, allocations, and STW pause impact. If the 100k-goroutine pause or allocation overhead is too high for a default, `goroutine` profiling will move to opt-in (`WithGoroutineProfile`) before `v0.0.0` lands.

## Open questions

- Which pprof label keys should represent trace and span IDs (`otel.trace_id` / `otel.span_id` vs. `trace_id` / `span_id` as used by `grafana/otel-profiling-go`), and how should both in-process `sdk/profile` and out-of-process `opentelemetry-ebpf-profiler` convert those labels into `Sample.Link`? This should be aligned with the Profiling SIG before trace-context correlation lands.

## Rejected alternatives

### Create a `go.opentelemetry.io/otel/profile` API module upfront

Traces, metrics, and logs require a lightweight API module because instrumented libraries call them directly on request hot paths. Continuous profiling is runtime- and SDK-driven, with no upstream Profiles API specification yet. Starting with `sdk/profile` avoids stabilizing an API package without real instrumentation callers; if an API emerges later, `ProfilerProvider` can implement it cleanly.

### Use `Processor` (push model, like `sdk/log`) instead of `Reader` and `Producer` (pull model, like `sdk/metric`)

Go runtime profiles are collected on a schedule and converted in batches rather than emitted event-by-event. The pull-based `ProfilerProvider` + `Producer` + `Reader` + `Exporter` pattern from `sdk/metric` fits this lifecycle directly. Multiple readers, such as periodic OTLP export alongside an on-demand diagnostic reader, can share one `ProfilerProvider` for `Resource`, `ForceFlush`, and `Shutdown`. Producers attach only per reader via `WithProducer` (or fan out at the `Exporter` layer when destinations share one collection, such as process-wide CPU profiling), preventing diagnostic collections from consuming intervals meant for periodic export.

### Name the module `sdk/profiles` (plural)

Existing signal modules in `opentelemetry-go` use singular names: `sdk/trace`, `sdk/metric`, `sdk/log`, `exporters/otlp/otlptrace`, `exporters/otlp/otlpmetric`, and `exporters/otlp/otlplog`. Keeping `sdk/profile` and `exporters/otlp/otlpprofile` singular preserves repository consistency while OTLP wire paths and environment variables stay plural (`/v1development/profiles`, `OTEL_EXPORTER_OTLP_PROFILES_*`).

### Expose protobuf types directly in `sdk/profile`

Exposing `go.opentelemetry.io/proto/otlp/profiles/v1development` in `sdk/profile` would couple the public SDK API to the alpha protobuf schema and force either the slim or full protobuf module onto non-OTLP readers and custom exporters. Keeping `profiledata` protobuf-free mirrors `sdk/metric/metricdata`.

### Depend on `github.com/google/pprof/profile`

`sdk/profile` only needs to decode standard Go runtime pprof protobuf output. A focused internal decoder (`sdk/profile/internal/pprof`) avoids adding a `github.com/google/pprof` dependency to `sdk/profile` and supports direct delta subtraction and conversion to `profiledata` with low allocations.

### Use full `go.opentelemetry.io/proto/otlp` in `otlpprofilehttp`

`go.opentelemetry.io/proto/otlp` pulls `google.golang.org/grpc` and `github.com/grpc-ecosystem/grpc-gateway/v2` into every HTTP-only user's dependency graph. Using `go.opentelemetry.io/proto/slim/otlp` in `otlpprofilehttp` and sharing the transform template via `gotmpl` keeps the HTTP exporter lightweight without duplicating conversion logic.

### Enable CPU, mutex, or block profiling by default in `RuntimeProducer`

Go permits only one active `runtime/pprof.StartCPUProfile` per process, and `SetMutexProfileFraction`/`SetBlockProfileRate` mutate global runtime state with measurable overhead. Enabling only `heap`, `allocs`, and `goroutine` by default ensures `NewRuntimeProducer()` will not conflict with `net/http/pprof` or an external profiler unless the caller explicitly opts in to CPU profiling, or to `mutex`/`block` once they are added.

### Bundle fgprof-style wall-clock profiling in `RuntimeProducer`

Polling `runtime.GoroutineProfile` at 99 Hz (as `fgprof` does) incurs repeated STW pauses and full stack-walk overhead on services with many goroutines. Leaving wall-clock profiling out of `sdk/profile` keeps `RuntimeProducer` low-overhead; callers who want `fgprof` can integrate it via a custom `Producer` or a separate contrib module.
