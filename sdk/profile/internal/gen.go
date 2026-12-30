// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

// Package internal provides internal functionality for the sdk/profile package.
package internal

//go:generate gotmpl --body=../../../internal/shared/attrnorm/dedup.go.tmpl "--data={ \"DepthLimit\": true }" --out=attrnorm/dedup.go
//go:generate gotmpl --body=../../../internal/shared/attrnorm/dedup_test.go.tmpl "--data={ \"DepthLimit\": true }" --out=attrnorm/dedup_test.go
