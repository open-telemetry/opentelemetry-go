// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyAnchors(t *testing.T) {
	const mod = "example.com/otel"

	baseFiles := map[string]string{
		"go.mod": "module example.com/otel\n\ngo 1.26.0\n",
		"root.go": `// Package otel is the root module package.
package otel

// SetTextMapPropagator sets the global propagator.
func SetTextMapPropagator() {}
`,
		"pkg/doc.go": `// Package pkg demonstrates GoDoc anchors.
//
// # Getting Started
//
// Overview text.
//
// # Getting Started
//
// Second heading with duplicate title.
//
// # Links
//
//   - https://opentelemetry.io
package pkg
`,
		"pkg/pkg.go": `package pkg

// DefaultLimit is exported.
//
// # Limit Details
//
// Single-const heading.
const DefaultLimit = 10

// Grouped constants do not get heading IDs on pkg.go.dev.
//
// # Grouped Heading
//
// Should not produce an anchor.
const (
	First  = 1
	Second = 2
)

// ErrFailed is exported.
var ErrFailed = "failed"

// Embedded provides an embedded field.
type Embedded struct{}

// Config holds settings.
//
// # Config Notes
//
// Type heading.
type Config struct {
	Embedded
	Timeout int
	hidden  int
}

// Meter creates instruments.
type Meter interface {
	Int64Counter()
}

// Processor processes items.
type Processor struct{}

// NewProcessor constructs a Processor.
func NewProcessor() *Processor { return &Processor{} }

// Process handles a single item.
//
// # Process Behavior
//
// Method heading.
func (*Processor) Process() {}

// SetGlobal configures a package function.
//
// # Function Notes
//
// Function heading.
func SetGlobal() {}

// GenericType tests generic receiver anchors.
type GenericType[T any] struct {
	Value T
}

// Get returns Value.
func (g *GenericType[T]) Get() T { return g.Value }

// BUG(user): Tracked bug note for pkg-notes testing.
// TODO(user): Non-BUG notes are dropped by pkgsite.
`,
		"pkg/example_test.go": `package pkg_test

import "example.com/otel/pkg"

func Example() {}
func Example_custom() {}
func ExampleSetGlobal() {}
func ExampleProcessor() {}
func ExampleProcessor_contextFilter() {}
func ExampleProcessor_Process() {}
func ExampleProcessor_Process_async_single() {}
func ExampleNewProcessor() {}
func ExampleMeter_asynchronous_single() { _ = pkg.DefaultLimit }
`,
		"pkg/win_windows.go": `//go:build windows

package pkg

// WindowsOnly is only exported on Windows.
func WindowsOnly() {}
`,
		"ctoronly/ctoronly.go": `package ctoronly

// Item is an exported type with only a constructor.
type Item struct{}

// NewItem returns an Item.
func NewItem() *Item { return &Item{} }
`,
		"doconly/doc.go": `// Package doconly has no declarations, only an overview and package example.
package doconly
`,
		"doconly/example_test.go": `package doconly_test

func Example() {}
`,
		"cmdmain/main.go": `// Command cmdmain is a main package.
package main

// ExportedInMain is hidden by pkgsite.
func ExportedInMain() {}

func main() {}
`,
		"testonly/only_test.go": `package testonly_test

func Example() {}
`,
		"winonly/win_windows.go": `//go:build windows

package winonly

// OnlyWin exists only on Windows.
func OnlyWin() {}
`,
		"winonly/common_test.go": `package winonly_test

func Example() {}
`,
		"jsonly/js_wasm.go": `//go:build js && wasm

package jsonly

// JSOnly exists only on js/wasm.
func JSOnly() {}
`,
		"parentonly/README.md": strings.Join([]string{
			"# Parent Package",
			"",
			"## Quick Start!",
			"",
			"## Quick Start!",
			"",
			"See [readme](https://pkg.go.dev/example.com/otel/parentonly#section-readme).",
			"See [dirs](https://pkg.go.dev/example.com/otel/parentonly#section-directories).",
			"See [h1](https://pkg.go.dev/example.com/otel/parentonly#readme-quick-start).",
			"See [h2](https://pkg.go.dev/example.com/otel/parentonly#readme-quick-start-1).",
		}, "\n") + "\n",
		"parentonly/sub/sub.go": "package sub\n",
	}

	setupRepo := func(t *testing.T, extra map[string]string) string {
		t.Helper()
		dir := t.TempDir()
		for rel, content := range baseFiles {
			writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
		}
		for rel, content := range extra {
			writeFile(t, filepath.Join(dir, filepath.FromSlash(rel)), content)
		}
		return dir
	}

	t.Run("accepts valid symbol, member, section, heading, note, and example anchors", func(t *testing.T) {
		dir := setupRepo(t, map[string]string{
			"pkg/README.md": strings.Join([]string{
				"[root](https://pkg.go.dev/example.com/otel#SetTextMapPropagator)",
				"[overview](https://pkg.go.dev/example.com/otel/pkg#pkg-overview)",
				"[index](https://pkg.go.dev/example.com/otel/pkg#pkg-index)",
				"[examples](https://pkg.go.dev/example.com/otel/pkg#pkg-examples)",
				"[notes](https://pkg.go.dev/example.com/otel/pkg#pkg-notes)",
				"[bug-note](https://pkg.go.dev/example.com/otel/pkg#pkg-note-BUG)",
				"[heading](https://pkg.go.dev/example.com/otel/pkg#hdr-Getting_Started)",
				"[heading-dup](https://pkg.go.dev/example.com/otel/pkg#hdr-Getting_Started-1)",
				"[const-hdr](https://pkg.go.dev/example.com/otel/pkg#hdr-Limit_Details-DefaultLimit)",
				"[type-hdr](https://pkg.go.dev/example.com/otel/pkg#hdr-Config_Notes-Config)",
				"[method-hdr](https://pkg.go.dev/example.com/otel/pkg#hdr-Process_Behavior-Processor_Process)",
				"[func-hdr](https://pkg.go.dev/example.com/otel/pkg#hdr-Function_Notes-SetGlobal)",
				"[const](https://pkg.go.dev/example.com/otel/pkg#DefaultLimit)",
				"[var](https://pkg.go.dev/example.com/otel/pkg#ErrFailed)",
				"[type](https://pkg.go.dev/example.com/otel/pkg#Config)",
				"[field](https://pkg.go.dev/example.com/otel/pkg#Config.Timeout)",
				"[embedded](https://pkg.go.dev/example.com/otel/pkg#Config.Embedded)",
				"[iface-method](https://pkg.go.dev/example.com/otel/pkg#Meter.Int64Counter)",
				"[ctor](https://pkg.go.dev/example.com/otel/pkg#NewProcessor)",
				"[method](https://pkg.go.dev/example.com/otel/pkg#Processor.Process)",
				"[func](https://pkg.go.dev/example.com/otel/pkg#SetGlobal)",
				"[generic-method](https://pkg.go.dev/example.com/otel/pkg#GenericType.Get)",
				"[ex-pkg](https://pkg.go.dev/example.com/otel/pkg#example-package)",
				"[ex-pkg-suf](https://pkg.go.dev/example.com/otel/pkg#example-package-Custom)",
				"[ex-func](https://pkg.go.dev/example.com/otel/pkg#example-SetGlobal)",
				"[ex-type](https://pkg.go.dev/example.com/otel/pkg#example-Processor)",
				"[ex-type-suf](https://pkg.go.dev/example.com/otel/pkg#example-Processor-ContextFilter)",
				"[ex-method](https://pkg.go.dev/example.com/otel/pkg#example-Processor.Process)",
				"[ex-method-suf](https://pkg.go.dev/example.com/otel/pkg#example-Processor.Process-Async_single)",
				"[ex-ctor](https://pkg.go.dev/example.com/otel/pkg#example-NewProcessor)",
				"[ex-iface](https://pkg.go.dev/example.com/otel/pkg#example-Meter-Asynchronous_single)",
				"[win](https://pkg.go.dev/example.com/otel/pkg?GOOS=windows#WindowsOnly)",
				"[winonly-sym](https://pkg.go.dev/example.com/otel/winonly#OnlyWin)",
				"[winonly-ex](https://pkg.go.dev/example.com/otel/winonly#example-package)",
				"[jsonly-sym](https://pkg.go.dev/example.com/otel/jsonly?GOOS=js#JSOnly)",
				"[ctoronly-funcs](https://pkg.go.dev/example.com/otel/ctoronly#pkg-functions)",
				"[ctoronly-consts](https://pkg.go.dev/example.com/otel/ctoronly#pkg-constants)",
				"[doconly-overview](https://pkg.go.dev/example.com/otel/doconly#pkg-overview)",
				"[doconly-ex](https://pkg.go.dev/example.com/otel/doconly#example-package)",
				"[cmdmain-overview](https://pkg.go.dev/example.com/otel/cmdmain#pkg-overview)",
				"[trailing-slash](https://pkg.go.dev/example.com/otel/pkg/#SetGlobal)",
				"[ref-link]: https://pkg.go.dev/example.com/otel/pkg#SetGlobal",
				"Multiple: [`SetGlobal`](https://pkg.go.dev/example.com/otel/pkg#SetGlobal) and [`Config`](https://pkg.go.dev/example.com/otel/pkg#Config).",
				"Bare URLs: https://pkg.go.dev/example.com/otel/pkg#SetGlobal. https://pkg.go.dev/example.com/otel/pkg#Config? https://pkg.go.dev/example.com/otel/pkg#Processor!",
			}, "\n"),
		})

		if err := verifyAnchors(dir, mod); err != nil {
			t.Fatalf("verifyAnchors() unexpected error: %v", err)
		}
	})

	t.Run("rejects case mismatch and suggests exact pkg.go.dev anchor", func(t *testing.T) {
		dir := setupRepo(t, map[string]string{
			"pkg/README.md": "[filter](https://pkg.go.dev/example.com/otel/pkg#example-Processor-contextFilter)\n" +
				"[root-bad](https://pkg.go.dev/example.com/otel#setTextMapPropagator)\n",
		})

		err := verifyAnchors(dir, mod)
		if err == nil {
			t.Fatal("verifyAnchors() = nil; want case-mismatch errors")
		}
		for _, want := range []string{
			"pkg/README.md:1",
			"#example-Processor-contextFilter",
			"did you mean #example-Processor-ContextFilter?",
			"pkg/README.md:2",
			"did you mean #SetTextMapPropagator?",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("verifyAnchors() error = %q; want substring %q", err.Error(), want)
			}
		}
	})

	t.Run("enforces pkgsite section, note, heading, GOOS, main, and test-only rules", func(t *testing.T) {
		dir := setupRepo(t, map[string]string{
			"pkg/README.md": strings.Join([]string{
				"[unexported](https://pkg.go.dev/example.com/otel/pkg#Config.hidden)",
				"[missing](https://pkg.go.dev/example.com/otel/pkg#DoesNotExist)",
				"[win-on-linux](https://pkg.go.dev/example.com/otel/pkg#WindowsOnly)",
				"[todo-note](https://pkg.go.dev/example.com/otel/pkg#pkg-note-TODO)",
				"[links-hdr](https://pkg.go.dev/example.com/otel/pkg#hdr-Links)",
				"[bare-sym-hdr](https://pkg.go.dev/example.com/otel/pkg#hdr-Config_Notes)",
				"[grouped-hdr](https://pkg.go.dev/example.com/otel/pkg#hdr-Grouped_Heading)",
				"[doconly-examples](https://pkg.go.dev/example.com/otel/doconly#pkg-examples)",
				"[cmdmain-func](https://pkg.go.dev/example.com/otel/cmdmain#ExportedInMain)",
				"[testonly-ex](https://pkg.go.dev/example.com/otel/testonly#example-package)",
				"[winonly-on-linux](https://pkg.go.dev/example.com/otel/winonly?GOOS=linux#example-package)",
				"[no-readme](https://pkg.go.dev/example.com/otel/ctoronly#section-readme)",
				"[no-subdirs](https://pkg.go.dev/example.com/otel/ctoronly#section-directories)",
				"[missing-dir-sym](https://pkg.go.dev/example.com/otel/parentonly#DoesNotExist)",
			}, "\n") + "\n",
		})

		err := verifyAnchors(dir, mod)
		if err == nil {
			t.Fatal("verifyAnchors() = nil; want errors")
		}
		for _, want := range []string{
			"pkg/README.md:1:",
			"pkg/README.md:2:",
			"pkg/README.md:3:",
			"pkg/README.md:4:",
			"pkg/README.md:5:",
			"pkg/README.md:6:",
			"pkg/README.md:7:",
			"pkg/README.md:8:",
			"pkg/README.md:9:",
			"pkg/README.md:10:",
			"pkg/README.md:11:",
			"pkg/README.md:12:",
			"pkg/README.md:13:",
			"pkg/README.md:14:",
		} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("verifyAnchors() error = %q; want error for %s", err.Error(), want)
			}
		}
	})

	t.Run("rejects missing, malformed, and path-traversal package paths", func(t *testing.T) {
		dir := setupRepo(t, map[string]string{
			"pkg/README.md": strings.Join([]string{
				"[badpkg](https://pkg.go.dev/example.com/otel/nonexistent#Foo)",
				"[escape](https://pkg.go.dev/example.com/otel/../outside#Foo)",
				"[dotdot](https://pkg.go.dev/example.com/otel/pkg/../parentonly#section-readme)",
				"[dot](https://pkg.go.dev/example.com/otel/pkg.#SetGlobal)",
			}, "\n") + "\n",
		})

		err := verifyAnchors(dir, mod)
		if err == nil {
			t.Fatal("verifyAnchors() = nil; want path errors")
		}
		for _, want := range []string{"pkg/README.md:1:", "pkg/README.md:2:", "pkg/README.md:3:", "pkg/README.md:4:"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("verifyAnchors() error = %q; want error for %s", err.Error(), want)
			}
		}
	})

	t.Run("ignores pinned versions, external modules, code spans, fences, and hidden dirs", func(t *testing.T) {
		dir := setupRepo(t, map[string]string{
			"pkg/README.md": strings.Join([]string{
				"[pinned-mod](https://pkg.go.dev/example.com/otel/pkg@v1.0.0#RemovedSymbol)",
				"[pinned-root](https://pkg.go.dev/example.com/otel@v1.0.0/pkg#RemovedSymbol)",
				"[external](https://pkg.go.dev/example.com/otel-contrib/pkg#OtherSymbol)",
				"[stdlib](https://pkg.go.dev/log/slog#Handler)",
				"Valid URL in inline code: `https://pkg.go.dev/example.com/otel/pkg#SetGlobal`.",
				"Placeholder in inline code: ``https://pkg.go.dev/example.com/otel/pkg#NotReal``.",
				"```markdown",
				"[in-fence](https://pkg.go.dev/example.com/otel/pkg#NotRealInBackticks)",
				"```",
				"````markdown",
				"```",
				"[still-in-4-fence](https://pkg.go.dev/example.com/otel/pkg#StillInFence)",
				"````",
				"~~~",
				"[in-tilde](https://pkg.go.dev/example.com/otel/pkg#NotRealInTildes)",
				"~~~",
			}, "\n") + "\n",
			".hidden/README.md": "[ignored](https://pkg.go.dev/example.com/otel/pkg#HiddenBroken)\n",
		})

		if err := verifyAnchors(dir, mod); err != nil {
			t.Fatalf("verifyAnchors() unexpected error: %v", err)
		}
	})

	t.Run("single-line inline triple-backtick code does not swallow following lines", func(t *testing.T) {
		dir := setupRepo(t, map[string]string{
			"pkg/README.md": "```foo```\n[broken-after-inline](https://pkg.go.dev/example.com/otel/pkg#NotReal)\n",
		})

		err := verifyAnchors(dir, mod)
		if err == nil {
			t.Fatal("verifyAnchors() = nil; want error on line 2")
		}
		if !strings.Contains(err.Error(), "pkg/README.md:2:") {
			t.Fatalf("verifyAnchors() error = %q; want error on line 2", err.Error())
		}
	})

	t.Run("works when repository root sits inside a dot-directory", func(t *testing.T) {
		parent := filepath.Join(t.TempDir(), ".cache", "repo")
		writeFile(t, filepath.Join(parent, "pkg", "pkg.go"), "package pkg\n\nfunc Exported() {}\n")
		writeFile(
			t,
			filepath.Join(parent, "pkg", "README.md"),
			"[bad](https://pkg.go.dev/example.com/otel/pkg#exported)\n",
		)

		err := verifyAnchors(parent, mod)
		if err == nil {
			t.Fatal("verifyAnchors() = nil; want case-mismatch error even under .cache root")
		}
		if !strings.Contains(err.Error(), "did you mean #Exported?") {
			t.Fatalf("verifyAnchors() error = %q; want suggestion #Exported", err.Error())
		}
	})
}
