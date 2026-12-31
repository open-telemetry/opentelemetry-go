// Copyright The OpenTelemetry Authors
// SPDX-License-Identifier: Apache-2.0

package main

import (
	"cmp"
	"errors"
	"fmt"
	"go/ast"
	"go/build"
	"go/doc"
	"go/doc/comment"
	"go/parser"
	"go/token"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const repoModule = "go.opentelemetry.io/otel"

var badHeadingAnchorRe = regexp.MustCompile(`[^a-zA-Z0-9-]`)

type pkgCacheKey struct {
	importPath string
	goos       string
	goarch     string
}

type pkgAnchorResult struct {
	anchors map[string]struct{}
	err     error
}

// verifyAnchors walks root and validates that every unversioned pkg.go.dev
// fragment link targeting modulePath (or a subpackage) in README.md files
// matches a case-sensitive anchor generated from the local Go package.
func verifyAnchors(root, modulePath string) error {
	rootFS, err := os.OpenRoot(root)
	if err != nil {
		return err
	}
	defer func() { _ = rootFS.Close() }()

	urlPattern := regexp.MustCompile(
		`https?://pkg\.go\.dev/(` + regexp.QuoteMeta(modulePath) +
			`(?:/[^\s)\]>#?"'` + "`" + `]*)?)(?:\?([^\s)\]>#"'` + "`" + `]*))?#([^\s)\]>#"'` + "`" + `]+)`,
	)

	cache := make(map[pkgCacheKey]pkgAnchorResult)
	var errs []error

	walkErr := fs.WalkDir(rootFS.FS(), ".", func(relPath string, d fs.DirEntry, err error) error {
		if err != nil {
			errs = append(errs, err)
			return nil
		}

		if d.IsDir() {
			if relPath != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "vendor") {
				return fs.SkipDir
			}
			return nil
		}

		if !d.Type().IsRegular() || d.Name() != readmeFilename {
			return nil
		}

		if err := verifyReadmeAnchors(rootFS, relPath, modulePath, urlPattern, cache); err != nil {
			errs = append(errs, err)
		}
		return nil
	})
	if walkErr != nil {
		errs = append(errs, walkErr)
	}

	return errors.Join(errs...)
}

func verifyReadmeAnchors(
	rootFS *os.Root,
	relReadme, modulePath string,
	urlPattern *regexp.Regexp,
	cache map[pkgCacheKey]pkgAnchorResult,
) error {
	data, err := rootFS.ReadFile(filepath.FromSlash(relReadme))
	if err != nil {
		return err
	}

	var errs []error
	var fenceChar byte
	var fenceLen int

	for lineIdx, rawLine := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if toggled := updateCodeFence(line, &fenceChar, &fenceLen); toggled || fenceChar != 0 {
			continue
		}

		scanLine := stripInlineCode(line)
		for _, match := range urlPattern.FindAllStringSubmatch(scanLine, -1) {
			imp := strings.TrimSuffix(match[1], "/")
			query := match[2]
			frag := strings.TrimRight(match[3], ".,;:!?")

			if frag == "" || strings.Contains(imp, "@") {
				continue
			}

			relPkg, pathErr := resolveRelPackage(imp, modulePath)
			if pathErr != nil {
				errs = append(errs, fmt.Errorf(
					"%s:%d: invalid pkg.go.dev package path %q: %w",
					relReadme, lineIdx+1, imp, pathErr,
				))
				continue
			}

			goos, goarch := targetPlatform(query)
			key := pkgCacheKey{importPath: imp, goos: goos, goarch: goarch}
			res, ok := cache[key]
			if !ok {
				anchors, aerr := collectPackageAnchors(rootFS, relPkg, imp, goos, goarch)
				res = pkgAnchorResult{anchors: anchors, err: aerr}
				cache[key] = res
			}
			if res.err != nil {
				errs = append(errs, fmt.Errorf(
					"%s:%d: cannot resolve pkg.go.dev anchor %q for %q: %w",
					relReadme, lineIdx+1, "#"+frag, imp, res.err,
				))
				continue
			}

			if _, found := res.anchors[frag]; !found {
				errs = append(errs, formatAnchorMismatch(
					relReadme, lineIdx+1, imp, frag, res.anchors,
				))
			}
		}
	}

	return errors.Join(errs...)
}

func resolveRelPackage(imp, modulePath string) (string, error) {
	if imp == modulePath {
		return ".", nil
	}
	relPkg := strings.TrimPrefix(imp, modulePath+"/")
	if relPkg == "." || !fs.ValidPath(relPkg) {
		return "", fmt.Errorf("non-canonical package path %q", relPkg)
	}
	return relPkg, nil
}

// stripInlineCode replaces CommonMark inline backtick code spans with spaces so
// URLs shown in inline code are ignored while surrounding Markdown links remain
// intact.
func stripInlineCode(line string) string {
	if !strings.ContainsRune(line, '`') {
		return line
	}

	out := make([]byte, 0, len(line))

	for i := 0; i < len(line); {
		if line[i] != '`' {
			out = append(out, line[i])
			i++
			continue
		}

		tickCount := 0
		for i+tickCount < len(line) && line[i+tickCount] == '`' {
			tickCount++
		}

		// Find the next run of backticks with the exact same length.
		closePos := -1
		for j := i + tickCount; j < len(line); {
			if line[j] != '`' {
				j++
				continue
			}
			closeCount := 0
			for j+closeCount < len(line) && line[j+closeCount] == '`' {
				closeCount++
			}
			if closeCount == tickCount {
				closePos = j + closeCount
				break
			}
			j += closeCount
		}

		if closePos == -1 {
			// Unmatched backtick run is literal text in CommonMark.
			out = append(out, line[i:i+tickCount]...)
			i += tickCount
			continue
		}

		out = append(out, ' ')
		i = closePos
	}

	return string(out)
}

// updateCodeFence tracks CommonMark fenced code blocks (backtick or tilde) so
// illustrative URLs inside code fences are not checked.
func updateCodeFence(line string, fenceChar *byte, fenceLen *int) bool {
	trimmed := line
	spaces := 0
	for spaces < len(trimmed) && spaces < 3 && trimmed[spaces] == ' ' {
		spaces++
	}
	trimmed = trimmed[spaces:]
	if len(trimmed) < 3 {
		return false
	}

	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return false
	}

	count := 0
	for count < len(trimmed) && trimmed[count] == ch {
		count++
	}
	if count < 3 {
		return false
	}

	rest := trimmed[count:]
	if *fenceChar == 0 {
		// Opening backtick fences cannot contain backticks in the info string.
		if ch == '`' && strings.ContainsRune(rest, '`') {
			return false
		}
		*fenceChar = ch
		*fenceLen = count
		return true
	}

	if ch == *fenceChar && count >= *fenceLen && strings.TrimSpace(rest) == "" {
		*fenceChar = 0
		*fenceLen = 0
		return true
	}

	return false
}

type buildPlatform struct {
	goos   string
	goarch string
}

// pkgsiteBuildContexts matches golang.org/x/pkgsite internal/build_context.go
// precedence when selecting the default or partially specified build context.
var pkgsiteBuildContexts = []buildPlatform{
	{goos: "linux", goarch: "amd64"},
	{goos: "windows", goarch: "amd64"},
	{goos: "darwin", goarch: "amd64"},
	{goos: "js", goarch: "wasm"},
}

func targetPlatform(rawQuery string) (goos, goarch string) {
	if rawQuery == "" {
		return "", ""
	}
	vals, err := url.ParseQuery(rawQuery)
	if err != nil {
		return "", ""
	}
	return vals.Get("GOOS"), vals.Get("GOARCH")
}

func candidateBuildContexts(reqGOOS, reqGOARCH string) []buildPlatform {
	var matched []buildPlatform
	for _, bc := range pkgsiteBuildContexts {
		if reqGOOS != "" && bc.goos != reqGOOS {
			continue
		}
		if reqGOARCH != "" && bc.goarch != reqGOARCH {
			continue
		}
		matched = append(matched, bc)
	}
	if len(matched) > 0 {
		return matched
	}
	return []buildPlatform{{
		goos:   cmp.Or(reqGOOS, "linux"),
		goarch: cmp.Or(reqGOARCH, "amd64"),
	}}
}

func formatAnchorMismatch(
	relReadme string,
	line int,
	importPath, frag string,
	anchors map[string]struct{},
) error {
	var suggestions []string
	for candidate := range anchors {
		if strings.EqualFold(candidate, frag) {
			suggestions = append(suggestions, "#"+candidate)
		}
	}
	if len(suggestions) > 0 {
		slices.Sort(suggestions)
		return fmt.Errorf(
			"%s:%d: invalid pkg.go.dev anchor %q for %q (did you mean %s?)",
			relReadme, line, "#"+frag, importPath, strings.Join(suggestions, ", "),
		)
	}
	return fmt.Errorf(
		"%s:%d: invalid pkg.go.dev anchor %q for %q",
		relReadme, line, "#"+frag, importPath,
	)
}

// collectPackageAnchors builds the exact set of case-sensitive HTML anchor IDs
// that pkg.go.dev (golang.org/x/pkgsite internal/godoc/dochtml) generates for
// the Go package or directory at relDir under rootFS.
func collectPackageAnchors(
	rootFS *os.Root,
	relDir, importPath, goos, goarch string,
) (map[string]struct{}, error) {
	info, err := rootFS.Stat(filepath.FromSlash(relDir))
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%q is not a directory", relDir)
	}

	entries, err := fs.ReadDir(rootFS.FS(), relDir)
	if err != nil {
		return nil, err
	}

	anchors := make(map[string]struct{})
	osRelDir := filepath.FromSlash(relDir)
	var targetReadme string
	for _, entry := range entries {
		if entry.IsDir() {
			if !strings.HasPrefix(entry.Name(), ".") {
				anchors["section-directories"] = struct{}{}
			}
			continue
		}
		if strings.EqualFold(entry.Name(), readmeFilename) {
			anchors["section-readme"] = struct{}{}
			if targetReadme == "" {
				targetReadme = filepath.Join(osRelDir, entry.Name())
			}
		}
	}
	if targetReadme != "" {
		if readmeBytes, readErr := rootFS.ReadFile(targetReadme); readErr == nil {
			addReadmeHeadingAnchors(anchors, string(readmeBytes))
		}
	}

	fset, files, nonTestFiles, err := loadPackageFiles(
		rootFS, relDir, osRelDir, entries, candidateBuildContexts(goos, goarch),
	)
	if err != nil {
		return nil, err
	}

	// Per pkgsite internal/fetch/load.go, a directory with zero matching non-test
	// Go files across candidate build contexts is not a Go package (only
	// directory/README sections exist).
	if nonTestFiles == 0 {
		return anchors, nil
	}

	pkg, err := doc.NewFromFiles(fset, files, importPath)
	if err != nil {
		return nil, err
	}

	// Per pkgsite dochtml.go, package main hides declarations and examples.
	if pkg.Name == "main" {
		pkg.Consts = nil
		pkg.Types = nil
		pkg.Vars = nil
		pkg.Funcs = nil
		pkg.Examples = nil
	}

	anchors["section-documentation"] = struct{}{}
	anchors["section-sourcefiles"] = struct{}{}

	if pkg.Doc != "" || len(pkg.Examples) > 0 {
		anchors["pkg-overview"] = struct{}{}
	}

	// Per pkgsite body.tmpl, any declaration causes all five section headings
	// (Index, Constants, Variables, Functions, Types) to be rendered.
	hasDecls := len(pkg.Consts) > 0 || len(pkg.Vars) > 0 || len(pkg.Funcs) > 0 || len(pkg.Types) > 0
	if hasDecls {
		anchors["pkg-index"] = struct{}{}
		anchors["pkg-constants"] = struct{}{}
		anchors["pkg-variables"] = struct{}{}
		anchors["pkg-functions"] = struct{}{}
		anchors["pkg-types"] = struct{}{}
	}

	// Per pkgsite dochtml.go, only BUG notes are rendered on pkg.go.dev.
	if len(pkg.Notes["BUG"]) > 0 {
		anchors["pkg-notes"] = struct{}{}
		anchors["pkg-note-BUG"] = struct{}{}
	}

	hasExamples := false
	addExamples := func(id string, examples []*doc.Example) {
		for _, ex := range examples {
			hasExamples = true
			anchors[exampleAnchorID(id, ex.Suffix)] = struct{}{}
		}
	}

	addValues := func(vals []*doc.Value) {
		for _, v := range vals {
			addDocHeadings(anchors, pkg, v.Doc, v.Decl)
			for _, name := range v.Names {
				if ast.IsExported(name) {
					anchors[name] = struct{}{}
				}
			}
		}
	}

	addDocHeadings(anchors, pkg, pkg.Doc, nil)
	addExamples("", pkg.Examples)
	addValues(pkg.Consts)
	addValues(pkg.Vars)

	for _, fn := range pkg.Funcs {
		if ast.IsExported(fn.Name) {
			anchors[fn.Name] = struct{}{}
		}
		addDocHeadings(anchors, pkg, fn.Doc, fn.Decl)
		addExamples(fn.Name, fn.Examples)
	}

	for _, typ := range pkg.Types {
		if ast.IsExported(typ.Name) {
			anchors[typ.Name] = struct{}{}
			addTypeMemberAnchors(anchors, typ)
		}
		addDocHeadings(anchors, pkg, typ.Doc, typ.Decl)
		addExamples(typ.Name, typ.Examples)
		addValues(typ.Consts)
		addValues(typ.Vars)

		for _, fn := range typ.Funcs {
			if ast.IsExported(fn.Name) {
				anchors[fn.Name] = struct{}{}
			}
			addDocHeadings(anchors, pkg, fn.Doc, fn.Decl)
			addExamples(fn.Name, fn.Examples)
		}
		for _, m := range typ.Methods {
			if ast.IsExported(typ.Name) && ast.IsExported(m.Name) {
				anchors[typ.Name+"."+m.Name] = struct{}{}
			}
			addDocHeadings(anchors, pkg, m.Doc, m.Decl)
			addExamples(typ.Name+"."+m.Name, m.Examples)
		}
	}

	if hasDecls && hasExamples {
		anchors["pkg-examples"] = struct{}{}
	}

	return anchors, nil
}

func loadPackageFiles(
	rootFS *os.Root,
	relDir, osRelDir string,
	entries []fs.DirEntry,
	candidates []buildPlatform,
) (*token.FileSet, []*ast.File, int, error) {
	for _, bc := range candidates {
		ctx := build.Default
		ctx.GOOS = bc.goos
		ctx.GOARCH = bc.goarch
		ctx.CgoEnabled = true
		ctx.OpenFile = func(name string) (io.ReadCloser, error) {
			return rootFS.Open(name)
		}

		fset := token.NewFileSet()
		var files []*ast.File
		nonTestFiles := 0
		var pkgName string
		for _, entry := range entries {
			if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
				continue
			}
			matched, matchErr := ctx.MatchFile(osRelDir, entry.Name())
			if matchErr != nil {
				return nil, nil, 0, fmt.Errorf("matching %s: %w", filepath.Join(osRelDir, entry.Name()), matchErr)
			}
			if !matched {
				continue
			}
			filePath := filepath.Join(osRelDir, entry.Name())
			src, readErr := rootFS.ReadFile(filePath)
			if readErr != nil {
				return nil, nil, 0, readErr
			}
			parsed, parseErr := parser.ParseFile(fset, filePath, src, parser.ParseComments)
			if parseErr != nil {
				return nil, nil, 0, parseErr
			}
			if !strings.HasSuffix(entry.Name(), "_test.go") {
				nonTestFiles++
				if pkgName == "" {
					pkgName = parsed.Name.Name
				} else if parsed.Name.Name != pkgName {
					return nil, nil, 0, fmt.Errorf("found packages %s and %s in %q", pkgName, parsed.Name.Name, relDir)
				}
			}
			files = append(files, parsed)
		}
		if nonTestFiles > 0 {
			return fset, files, nonTestFiles, nil
		}
	}
	return nil, nil, 0, nil
}

// addDocHeadings mirrors pkgsite internal/godoc/dochtml/internal/render/linkify.go:
// symbol docs append a per-declaration suffix, grouped const/var decls emit no
// heading IDs, duplicate heading IDs in a scope get -1, -2 suffixes, and the
// package-level "# Links" heading (decl == nil) is stripped.
func addDocHeadings(anchors map[string]struct{}, pkg *doc.Package, text string, decl ast.Decl) {
	if text == "" {
		return
	}
	suffix, ok := headingIDSuffix(decl)
	if !ok {
		return
	}
	suffix = badHeadingAnchorRe.ReplaceAllString(suffix, "_")

	parsed := pkg.Parser().Parse(text)
	seen := make(map[string]int)
	for _, blk := range parsed.Content {
		heading, isHeading := blk.(*comment.Heading)
		if !isHeading {
			continue
		}
		if decl == nil && commentTextsToString(heading.Text) == "Links" {
			continue
		}
		id := strings.TrimPrefix(heading.DefaultID(), "hdr-")
		if suffix != "" {
			id += "-" + suffix
		}
		n := seen[id]
		seen[id]++
		if n > 0 {
			id += "-" + strconv.Itoa(n)
		}
		anchors["hdr-"+id] = struct{}{}
	}
}

func headingIDSuffix(decl ast.Decl) (string, bool) {
	if decl == nil {
		return "", true
	}
	switch d := decl.(type) {
	case *ast.FuncDecl:
		if d.Recv == nil || len(d.Recv.List) == 0 {
			return d.Name.Name, true
		}
		return exprTypeName(d.Recv.List[0].Type) + "_" + d.Name.Name, true
	case *ast.GenDecl:
		if len(d.Specs) == 1 {
			switch spec := d.Specs[0].(type) {
			case *ast.TypeSpec:
				return spec.Name.Name, true
			case *ast.ValueSpec:
				if len(spec.Names) == 1 {
					return spec.Names[0].Name, true
				}
			}
		}
	}
	return "", false
}

func commentTextsToString(ts []comment.Text) string {
	var parts []string
	for _, t := range ts {
		switch x := t.(type) {
		case comment.Plain:
			parts = append(parts, string(x))
		case comment.Italic:
			parts = append(parts, string(x))
		case *comment.Link:
			parts = append(parts, commentTextsToString(x.Text))
		case *comment.DocLink:
			parts = append(parts, commentTextsToString(x.Text))
		}
	}
	return strings.Join(parts, "")
}

// addReadmeHeadingAnchors mirrors pkgsite internal/frontend/markdown.go's
// rewriteHeadingIDs slugging for ATX headings in a directory's README.md.
func addReadmeHeadingAnchors(anchors map[string]struct{}, content string) {
	seen := make(map[string]bool)
	var fenceChar byte
	var fenceLen int

	for rawLine := range strings.SplitSeq(content, "\n") {
		line := strings.TrimRight(rawLine, "\r")
		if toggled := updateCodeFence(line, &fenceChar, &fenceLen); toggled || fenceChar != 0 {
			continue
		}
		trimmed := strings.TrimLeft(line, " ")
		if len(line)-len(trimmed) > 3 || !strings.HasPrefix(trimmed, "#") {
			continue
		}
		hashes := 0
		for hashes < len(trimmed) && hashes < 6 && trimmed[hashes] == '#' {
			hashes++
		}
		if hashes < len(trimmed) && trimmed[hashes] != ' ' && trimmed[hashes] != '\t' {
			continue
		}
		headingText := strings.TrimSpace(trimmed[hashes:])
		headingText = strings.TrimRight(headingText, "#")
		headingText = strings.TrimSpace(headingText)

		slug := strings.ToLower(strings.Join(strings.FieldsFunc(headingText, func(c rune) bool {
			return (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9')
		}), "-"))
		if slug == "" {
			slug = "heading"
		}
		key := slug
		for i := 1; ; i++ {
			if !seen[key] {
				seen[key] = true
				break
			}
			key = fmt.Sprintf("%s-%d", slug, i)
		}
		anchors["readme-"+key] = struct{}{}
	}
}

func addTypeMemberAnchors(anchors map[string]struct{}, typ *doc.Type) {
	if typ.Decl == nil {
		return
	}
	for _, spec := range typ.Decl.Specs {
		ts, ok := spec.(*ast.TypeSpec)
		if !ok || ts.Name.Name != typ.Name {
			continue
		}
		switch tx := ts.Type.(type) {
		case *ast.StructType:
			if tx.Fields == nil {
				continue
			}
			for _, field := range tx.Fields.List {
				if len(field.Names) == 0 {
					if embedded := exprTypeName(field.Type); ast.IsExported(embedded) {
						anchors[typ.Name+"."+embedded] = struct{}{}
					}
					continue
				}
				for _, id := range field.Names {
					if ast.IsExported(id.Name) {
						anchors[typ.Name+"."+id.Name] = struct{}{}
					}
				}
			}
		case *ast.InterfaceType:
			if tx.Methods == nil {
				continue
			}
			for _, method := range tx.Methods.List {
				// Embedded interfaces do not get their own anchor points on pkg.go.dev.
				for _, id := range method.Names {
					if ast.IsExported(id.Name) {
						anchors[typ.Name+"."+id.Name] = struct{}{}
					}
				}
			}
		}
	}
}

func exprTypeName(expr ast.Expr) string {
	switch e := expr.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.StarExpr:
		return exprTypeName(e.X)
	case *ast.SelectorExpr:
		return e.Sel.Name
	case *ast.IndexExpr:
		return exprTypeName(e.X)
	case *ast.IndexListExpr:
		return exprTypeName(e.X)
	default:
		return ""
	}
}

// exampleAnchorID matches golang.org/x/pkgsite internal/godoc/dochtml's
// exampleID and collectExamples rules: suffix has its initial rune title-cased
// without lowercasing subsequent runes.
func exampleAnchorID(id, suffix string) string {
	titled := titleFirstRune(suffix)
	switch {
	case id == "" && titled == "":
		return "example-package"
	case id == "" && titled != "":
		return "example-package-" + titled
	case id != "" && titled == "":
		return "example-" + id
	default:
		return "example-" + id + "-" + titled
	}
}

func titleFirstRune(s string) string {
	if s == "" {
		return ""
	}
	r, size := utf8.DecodeRuneInString(s)
	return string(unicode.ToTitle(r)) + s[size:]
}
