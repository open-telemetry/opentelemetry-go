# Process Context SDK

## Abstract

`go.opentelemetry.io/otel/sdk/processcontext` implements the publisher side of
[Process Context Sharing][spec].
[OTEP 4719][otep4719] gives the reasons for this mechanism.

The RFC for the Go API is in
[#8730](https://github.com/open-telemetry/opentelemetry-go/issues/8730).
The implementation is in
[#9777](https://github.com/open-telemetry/opentelemetry-go/pull/9777).

The specification is at Alpha status, and it is in review.
This document follows the text of
[opentelemetry-specification#5370][spec].

## Background

External readers operate outside the instrumented process.
Examples are the [OpenTelemetry eBPF Profiler][ebpf-profiler]
and [OpenTelemetry eBPF Instrumentation (OBI)][obi].
An external reader cannot read the resource attributes in the memory of the SDK.
Because of this, the reader cannot correlate its telemetry with the telemetry
from the SDK.
This problem is most important for attributes that the SDK sets at runtime,
for example `service.instance.id`.

Process Context Sharing solves this problem.
The SDK writes the resource into a named memory mapping.
An external reader on the same host finds the mapping in `/proc/<pid>/maps`.
Then the reader reads the resource from the memory of the process.
The reader can also do this when the process does not emit telemetry.

The design has these requirements:

- Obey the Publication Protocol and the Updating Protocol of the
  [specification][spec].
- Do nothing on platforms other than Linux.
- Keep the public API small, because the specification can change.
- Do not add dependencies to the `go.opentelemetry.io/otel/sdk` module.
- Do not change the behavior of the other SDK components.

Speed is not a main requirement,
because an application publishes and updates the process context rarely.
Correct operation and a simple design are more important.

## Module structure

The SDK is the Go module `go.opentelemetry.io/otel/sdk/processcontext`.
This module is in the `experimental-processcontext` module set in
[versions.yaml](../../versions.yaml).
The module has a `v0` version.
[VERSIONING.md](../../VERSIONING.md) says that the API of a `v0` module can
change at any time.

The SDK is a separate module for these reasons:

- The specification is at Alpha status.
  A `v0` module can change without an effect on the stable
  `go.opentelemetry.io/otel/sdk` module.
- The SDK encodes the payload with protobuf.
  It depends on `go.opentelemetry.io/proto/otlp`,
  `go.opentelemetry.io/proto/otlp/processcontext/v1development`,
  and `google.golang.org/protobuf`.
  The `go.opentelemetry.io/otel/sdk` module does not have these dependencies.
- An application that does not import the SDK does not have these dependencies.

The module uses `go.opentelemetry.io/otel/sdk/resource` for the
`resource.Resource` type.

## Publisher

The `Publisher` type in `publisher.go` implements the publisher of the
specification.

```go
type Option interface { /* unexported */ }

type Publisher struct { /* unexported */ }

func NewPublisher(r *resource.Resource, opts ...Option) (*Publisher, error)
func (p *Publisher) Update(r *resource.Resource) error
func (p *Publisher) Shutdown(ctx context.Context) error
```

`NewPublisher` publishes `r` as the first process context.
It returns an error if the encoded payload is too large.
`Update` publishes a new resource.
`Shutdown` removes the process context.

The `Publisher` follows the Process Context Format, the Publication Protocol,
and the Updating Protocol of the [specification][spec].
This document does not repeat them.
The subsections below describe only the decisions that the specification does
not make.

### One active process context

The specification says that publishers
"MUST NOT make more than one process context active for the same process".
The SDK obeys this rule:

- If a `Publisher` is active, `NewPublisher` returns an error.
- If `NewPublisher` fails, a later call to `NewPublisher` can publish a process
  context.
- After `Shutdown`, a new call to `NewPublisher` can publish a new process
  context.
- A second call to `Shutdown` on the same `Publisher` has no effect on a newer
  `Publisher`.

The error makes the conflict visible to the caller.
The caller knows that the SDK did not publish its resource.

### Concurrency

A `Publisher` is safe for concurrent use.
The specification says that publishers
"MUST serialize publication, updates, and dropping of the process context".
The SDK serializes the calls to `Update` and `Shutdown`.

### Update and Shutdown

`Update` returns an error after `Shutdown`.
`Update` also returns an error if the encoded payload is too large.
In these two conditions, the published process context does not change.

`Shutdown` removes the process context from the memory of the process.
The specification lets a publisher remove the process context at SDK shutdown.
It also lets a publisher keep the process context until the process stops.
If the SDK keeps the process context, a new `Publisher` after `Shutdown` makes
a second process context.
The specification does not let a process have two active process contexts.

`Shutdown` has a `context.Context` argument, as the `Shutdown` methods of the
other SDK components do.
At this time, `Shutdown` does not use the context, and it always returns `nil`.

### Payload

The payload is a `ProcessContext` protobuf message from
[`go.opentelemetry.io/proto/otlp/processcontext/v1development`](https://pkg.go.dev/go.opentelemetry.io/proto/otlp/processcontext/v1development).
The SDK sets only the `resource` field.
At this time, the SDK does not set the `attributes` field.

### Option

`Option` is an interface with an unexported method.
At this time, the SDK has no options.
The type lets the SDK add options later without a change to the signature of
`NewPublisher`.
For example, an option can add entries to the `attributes` field of the
payload.
Refer to [Future work](#future-work).

## Platforms other than Linux

On platforms other than Linux, `NewPublisher` returns a `Publisher` that does
nothing.
`Update` and `Shutdown` also do nothing, and they return `nil`.
The specification says:
"Where publication is unsupported (e.g. non-Linux), the SDK MUST treat it as a
no-op."
As a result, an application can use the same code on all platforms.

On these platforms, `NewPublisher` does not check for an active `Publisher`.
Refer to [Open questions](#open-questions).

## SDK configuration

The specification has these configuration requirements:

- SDKs "MUST provide a way to enable and disable Process Context Sharing".
- While the specification is at Alpha status, publication
  "SHOULD default to disabled".
- The `OTEL_EXPERIMENTAL_PROCESS_CONTEXT_ENABLED` environment variable enables
  publication.
- By default, the published resource "MUST be the `Resource` produced by the
  SDK's Resource Provider".
- SDKs "SHOULD provide a way to override this resource".

The Go SDK does not have one Resource Provider for all signals.
Each provider has its own resource, and the default is `resource.Default()`.

This table shows the design for each requirement:

| Requirement                                   | Design                                                                                                      |
|-----------------------------------------------|-------------------------------------------------------------------------------------------------------------|
| Enable and disable publication                | The application calls `NewPublisher` to enable publication, and `Shutdown` to disable it.                   |
| Disabled by default                           | There is no publication before the application calls `NewPublisher`.                                        |
| `OTEL_EXPERIMENTAL_PROCESS_CONTEXT_ENABLED`   | Not implemented. Refer to [Future work](#future-work).                                                      |
| Publish the resource of the Resource Provider | The application gives its resource to `NewPublisher`. Normally, the tracer provider uses the same resource. |
| Override the resource                         | The application can give a different resource to `NewPublisher`.                                           |

## Future work

- **Automatic publication**:
  The Rust SDK publishes the process context automatically for the trace
  signal.[^1]
  A Go provider constructor can also publish its resource automatically.
  This change is not in this design, because then the stable SDK modules must
  depend on a `v0` module.
- **Environment variable**:
  Automatic publication can read `OTEL_EXPERIMENTAL_PROCESS_CONTEXT_ENABLED`.
- **The `attributes` field**:
  [OTEP 4947][otep4947] tells Go SDKs to publish the entry
  `threadlocal.schema_version` with the value `go_pprof_labels_v1`.
  This entry tells an external reader to read the Go pprof labels.
  An `Option` can add this entry.
- **More than one resource**:
  [OTEP 4665][otep4665] lets an SDK have more than one resource.
  For this condition, the specification says that publishers
  "SHOULD include the default SDK resource in the process context".

[^1]: [Comment about automatic publication for traces in Rust](https://github.com/open-telemetry/opentelemetry-go/issues/8730#issuecomment-5396512965)

[spec]: https://github.com/open-telemetry/opentelemetry-specification/pull/5370
[otep4719]: https://github.com/open-telemetry/opentelemetry-specification/blob/main/oteps/profiles/4719-process-ctx.md
[otep4947]: https://github.com/open-telemetry/opentelemetry-specification/blob/main/oteps/profiles/4947-thread-ctx.md
[otep4665]: https://github.com/open-telemetry/opentelemetry-specification/blob/main/oteps/entities/4665-multiple-resource-in-sdk.md
[ebpf-profiler]: https://github.com/open-telemetry/opentelemetry-ebpf-profiler
[obi]: https://github.com/open-telemetry/opentelemetry-ebpf-instrumentation
