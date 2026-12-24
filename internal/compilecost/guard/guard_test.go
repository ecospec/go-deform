// Package guard holds the four tests that keep compile cost from drifting.
// They read the module from outside: go list, export data, source and go tool nm.
package guard

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const (
	module   = "github.com/ecospec/go-deform"
	probe    = module + "/internal/compilecost/probe"
	rowprobe = module + "/internal/compilecost/rowprobe"
	maxEager = 15

	// slot holds one cell of a result row as a T, so Row.Get does not box it. It is built for every value type
	// that has a column, and the code that reads a cell has to assert it. It is not a query type.
	slot = "valueSlot"
)

type listed struct {
	ImportPath, Name, Dir, Export string
	GoFiles                       []string
}

type loaded struct {
	fset *token.FileSet
	imp  types.Importer
	pkgs []listed // the library packages of the module
}

// load compiles the library packages once and keeps the export data of every
// dependency.
func load(t *testing.T) loaded {
	t.Helper()
	var library []string
	names := goCmd(t, "list", "-f", `{{if ne .Name "main"}}{{.ImportPath}}{{end}}`, module+"/...")
	for path := range strings.FieldsSeq(string(names)) {
		if !strings.Contains(path, "/examples/") && !strings.Contains(path, "/internal/compilecost/") {
			library = append(library, path)
		}
	}
	args := []string{"list", "-export", "-deps", "-json=ImportPath,Name,Dir,Export,GoFiles"}
	out := goCmd(t, append(args, library...)...)
	l := loaded{fset: token.NewFileSet()}
	export := map[string]string{}
	for dec := json.NewDecoder(bytes.NewReader(out)); ; {
		var p listed
		if err := dec.Decode(&p); err == io.EOF {
			break
		} else if err != nil {
			t.Fatal(err)
		}
		export[p.ImportPath] = p.Export
		if slices.Contains(library, p.ImportPath) {
			l.pkgs = append(l.pkgs, p)
		}
	}
	l.imp = importer.ForCompiler(l.fset, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(export[path])
	})
	return l
}

func goCmd(t *testing.T, args ...string) []byte {
	t.Helper()
	cmd := exec.Command("go", args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go %s: %v\n%s", strings.Join(args, " "), err, &stderr)
	}
	return out
}

// TestEagerMethods: a generic type has at most 15 methods that the compiler
// builds for every type argument, promoted ones included.
func TestEagerMethods(t *testing.T) {
	l := load(t)
	seen := 0
	for _, p := range l.pkgs {
		pkg, err := l.imp.Import(p.ImportPath)
		if err != nil {
			t.Fatal(err)
		}
		for _, name := range pkg.Scope().Names() {
			obj, ok := pkg.Scope().Lookup(name).(*types.TypeName)
			if !ok || obj.IsAlias() {
				continue
			}
			named, ok := obj.Type().(*types.Named)
			if !ok || named.TypeParams().Len() == 0 || types.IsInterface(named) {
				continue
			}
			seen++
			n := 0
			for sel := range types.NewMethodSet(types.NewPointer(named)).Methods() {
				if sel.Obj().Type().(*types.Signature).TypeParams().Len() == 0 {
					n++
				}
			}
			if n > maxEager {
				t.Errorf("%s.%s: %d eager methods, limit %d", p.ImportPath, name, n, maxEager)
			}
		}
	}
	t.Logf("checked %d generic types", seen)
}

// TestColumnsDragNoQueryType: declaring expressions and columns of a value type
// builds expression and column types, the type record and the typed slot of a cell.
// A query type in the list means some eager method or assertion names it.
func TestColumnsDragNoQueryType(t *testing.T) {
	built := builtFor(t, probe, "T", "a")
	if built["ScalarExpr.Null"] == 0 || built[slot+".scan"] == 0 {
		t.Fatalf("ScalarExpr or %s is missing; the pattern no longer matches go tool nm: %v", slot, built)
	}
	allowed := []string{"ScalarExpr", "NullScalarExpr", "Col", "NullCol",
		"JSONExpr", "NullJSONExpr", "JSONCol", "NullJSONCol",
		"AggExpr", "NullAggExpr", "WindowFuncExpr", "NullWindowFuncExpr",
		"typeRecord", slot, "slotFor", "readValue", "readPtr"}
	types := map[string]int{}
	for name, n := range built {
		owner, _, _ := strings.Cut(name, ".")
		types[owner] += n
	}
	for name, n := range types {
		if !slices.Contains(allowed, name) {
			t.Errorf("columns of T also build %s[T] (%d symbols)", name, n)
		}
	}
	t.Logf("symbols: %v", types)
}

// TestRowTypeBuildsOnlyShells: reading a row type R in every way the library has builds, for R, the functions the user
// calls and the few small ones below. Everything else, rendering and scanning above all, takes *ir.Stmt, *ir.Node or
// a func(*Row) and is compiled once.
//
// The test goes by names. It cannot see such code written straight into an exported method; that shows only in the
// measured cost of a row type.
func TestRowTypeBuildsOnlyShells(t *testing.T) {
	built := builtFor(t, rowprobe, "R", "id")
	for _, typ := range []string{"SelectQuery", "RowStmt", "CompiledQuery", "PreparedQuery", "Client"} {
		for _, terminal := range []string{"All", "One", "OneOrNil", "Iter"} {
			if built[typ+"."+terminal] == 0 {
				t.Fatalf("%s.%s is missing: rowprobe does not call it, or the pattern no longer matches go tool nm: %v", typ, terminal, built)
			}
		}
	}
	shells := []string{"bind", "chain", "rowFunc", "returning", "must", // around the statement
		"rowsOf", "anyQuery", "readAs", // methods that seal an interface
		"readValue", "slotFor", "scan"} // the slot of a cell that holds []R
	var names []string
	for name, n := range built {
		names = append(names, name)
		last := name[strings.LastIndexByte(name, '.')+1:]
		if strings.HasPrefix(name, "internal/") || !token.IsExported(last) && !slices.Contains(shells, last) {
			t.Errorf("the row type R also builds %s[R] (%d symbols); let it take *ir.Stmt instead", name, n)
		}
	}
	slices.Sort(names)
	t.Logf("%d functions: %s", len(names), strings.Join(names, " "))
}

// builtFor counts the functions of the module that pkg holds for its type typ, a struct whose first field is
// field. The compiler names either the type or its shape. The names carry no type arguments: Select, SelectQuery.All,
// internal/x.Render for another package of the module; a closure counts for the function it is in.
func builtFor(t *testing.T, pkg, typ, field string) map[string]int {
	t.Helper()
	archive := strings.TrimSpace(string(goCmd(t, "list", "-export", "-f", "{{.Export}}", pkg)))
	count := map[string]int{}
	for line := range strings.Lines(string(goCmd(t, "tool", "nm", archive))) {
		m := symbol.FindStringSubmatch(strings.TrimSpace(line))
		if m == nil {
			continue
		}
		name, args := splitTypeArgs(m[1])
		if !strings.Contains(args, pkg+"."+typ) && !strings.Contains(args, pkg+"."+field+" ") {
			continue
		}
		name = strings.NewReplacer("(*", "", "(", "", ")", "").Replace(closure.ReplaceAllString(name, ""))
		count[strings.TrimPrefix(strings.TrimPrefix(name, "."), "/")]++
	}
	return count
}

var (
	symbol  = regexp.MustCompile(` [Tt] ` + regexp.QuoteMeta(module) + `([./].*)$`)
	closure = regexp.MustCompile(`(\.func\d+|\.gowrap\d+|\.\d+|-range\d+|-fm)+$`)
)

// splitTypeArgs takes everything between brackets out of a symbol name.
func splitTypeArgs(sym string) (name, args string) {
	depth := 0
	var n, a strings.Builder
	for _, c := range sym {
		switch {
		case c == '[':
			depth++
		case c == ']':
			depth--
		case depth > 0:
			a.WriteRune(c)
		default:
			n.WriteRune(c)
		}
	}
	return n.String(), a.String()
}

// TestGenericCodeNamesNoOtherInstance scans the source of the generic code:
//   - a type assertion or type switch case that names an instance of another
//     generic type makes the compiler build all of that instance's methods,
//     even when the case can never match;
//   - a constraint that names a concrete instance of a generic interface, such
//     as Expr[string], deadlocks go1.27.5 in the user's build.
//
// Signatures are not scanned: returning another instance is often the point
// (Col.Null returns NullScalarExpr[T]). What they drag in is checked above. An assertion that names the typed slot
// is allowed: its one method is what reading a cell needs.
func TestGenericCodeNamesNoOtherInstance(t *testing.T) {
	l := load(t)
	funcs := 0
	for _, p := range l.pkgs {
		var files []*ast.File
		for _, name := range p.GoFiles {
			f, err := parser.ParseFile(l.fset, filepath.Join(p.Dir, name), nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, f)
		}
		info := &types.Info{Types: map[ast.Expr]types.TypeAndValue{}, Defs: map[*ast.Ident]types.Object{}}
		conf := types.Config{Importer: l.imp}
		if _, err := conf.Check(p.ImportPath, l.fset, files, info); err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			for _, d := range f.Decls {
				fd, ok := d.(*ast.FuncDecl)
				if !ok {
					continue
				}
				sig := info.Defs[fd.Name].Type().(*types.Signature)
				own, recv := sig.TypeParams(), sig.RecvTypeParams()
				if own.Len() == 0 && recv.Len() == 0 {
					continue
				}
				funcs++
				self := receiverOrigin(sig)
				report := func(n ast.Node, what string, ty types.Type) {
					t.Errorf("%s: %s names %s", l.fset.Position(n.Pos()), what, types.TypeString(ty, types.RelativeTo(nil)))
				}
				for tp := range own.TypeParams() {
					if concreteInterfaceInstance(tp.Constraint(), 0) {
						report(fd, "constraint", tp.Constraint())
					}
				}
				if fd.Body == nil {
					continue
				}
				ast.Inspect(fd.Body, func(n ast.Node) bool {
					var named []ast.Expr
					switch n := n.(type) {
					case *ast.TypeAssertExpr:
						if n.Type != nil {
							named = append(named, n.Type)
						}
					case *ast.TypeSwitchStmt:
						for _, c := range n.Body.List {
							named = append(named, c.(*ast.CaseClause).List...)
						}
					}
					for _, e := range named {
						if ty := info.Types[e].Type; ty != nil && foreignInstance(ty, self) {
							report(e, "assertion", ty)
						}
					}
					return true
				})
			}
		}
	}
	t.Logf("scanned %d generic functions and methods", funcs)
}

func receiverOrigin(sig *types.Signature) *types.Named {
	if sig.Recv() == nil {
		return nil
	}
	ty := sig.Recv().Type()
	if p, ok := ty.(*types.Pointer); ok {
		ty = p.Elem()
	}
	if n, ok := ty.(*types.Named); ok {
		return n.Origin()
	}
	return nil
}

// foreignInstance reports whether ty is, or wraps, an instance of a generic
// non-interface type other than self.
func foreignInstance(ty types.Type, self *types.Named) bool {
	switch ty := ty.(type) {
	case *types.Pointer:
		return foreignInstance(ty.Elem(), self)
	case *types.Slice:
		return foreignInstance(ty.Elem(), self)
	case *types.Array:
		return foreignInstance(ty.Elem(), self)
	case *types.Named:
		return ty.TypeArgs().Len() > 0 && !types.IsInterface(ty) && ty.Origin() != self && ty.Obj().Name() != slot
	}
	return false
}

// concreteInterfaceInstance looks for an instance like Expr[string] anywhere in
// a constraint: a generic interface with methods, no type parameter inside.
func concreteInterfaceInstance(ty types.Type, depth int) bool {
	if depth > 4 {
		return false
	}
	switch ty := ty.(type) {
	case *types.Named:
		iface, ok := ty.Underlying().(*types.Interface)
		args := ty.TypeArgs()
		if !ok || args.Len() == 0 || iface.NumMethods() == 0 {
			return false
		}
		return !slices.ContainsFunc(slices.Collect(args.Types()), mentionsTypeParam)
	case *types.Interface:
		for e := range ty.EmbeddedTypes() {
			if concreteInterfaceInstance(e, depth+1) {
				return true
			}
		}
	case *types.Union:
		for term := range ty.Terms() {
			if concreteInterfaceInstance(term.Type(), depth+1) {
				return true
			}
		}
	}
	return false
}

func mentionsTypeParam(ty types.Type) bool {
	switch ty := ty.(type) {
	case *types.TypeParam:
		return true
	case *types.Pointer:
		return mentionsTypeParam(ty.Elem())
	case *types.Slice:
		return mentionsTypeParam(ty.Elem())
	case *types.Named:
		return slices.ContainsFunc(slices.Collect(ty.TypeArgs().Types()), mentionsTypeParam)
	}
	return false
}
