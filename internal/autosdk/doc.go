// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

/*
Package autosdk provides an auto-instrumentable OpenTelemetry SDK.

An auto-instrumentation agent can be configured to target the process running
this SDK. In that case, the agent processes the telemetry the SDK produces.

By default, if no agent auto-instruments this SDK, it does not export any
trace telemetry.
*/
package autosdk
