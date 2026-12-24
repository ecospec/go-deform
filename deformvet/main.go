// Command deformvet is a prototype of the checker of chapter 5.11. It uses the standard library only and runs as
//
//	go vet -vettool=/path/to/deformvet ./...
package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"slices"
	"strings"
)

const root = "github.com/ecospec/go-deform"

// ours reports whether p is a package of deform. The examples are code of a user, although they live in the module.
func ours(p *types.Package) bool {
	return p != nil && strings.HasPrefix(p.Path()+"/", root+"/") && !strings.HasPrefix(p.Path(), root+"/examples/")
}

// config is what go vet writes for each package.
type config struct {
	Compiler, ImportPath, VetxOutput, GoVersion string
	GoFiles                                     []string
	ImportMap, PackageFile                      map[string]string
	VetxOnly, SucceedOnTypecheckFailure         bool
}

func main() {
	arg := os.Args[len(os.Args)-1]
	switch {
	case arg == "-V=full":
		f, err := os.Open(os.Args[0])
		check(err)
		h := sha256.New()
		_, err = io.Copy(h, f)
		check(err)
		fmt.Printf("deformvet version devel buildID=%x\n", h.Sum(nil))
	case arg == "-flags":
		fmt.Println("[]")
	case strings.HasSuffix(arg, ".cfg"):
		data, err := os.ReadFile(arg)
		check(err)
		var c config
		check(json.Unmarshal(data, &c))
		check(os.WriteFile(c.VetxOutput, nil, 0o666))
		if !c.VetxOnly && run(&c) > 0 {
			os.Exit(1)
		}
	default:
		fmt.Fprintln(os.Stderr, "usage: go vet -vettool=deformvet ./...")
		os.Exit(2)
	}
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "deformvet:", err)
		os.Exit(2)
	}
}

type pass struct {
	fset  *token.FileSet
	info  *types.Info
	lines []string
}

func run(c *config) int {
	p := &pass{fset: token.NewFileSet(), info: &types.Info{
		Types: map[ast.Expr]types.TypeAndValue{}, Uses: map[*ast.Ident]types.Object{},
		Defs: map[*ast.Ident]types.Object{}, Selections: map[*ast.SelectorExpr]*types.Selection{},
		Instances: map[*ast.Ident]types.Instance{},
	}}
	var files []*ast.File
	for _, name := range c.GoFiles {
		f, err := parser.ParseFile(p.fset, name, nil, 0)
		check(err)
		files = append(files, f)
	}
	imp := importer.ForCompiler(p.fset, c.Compiler, func(path string) (io.ReadCloser, error) {
		if mapped, ok := c.ImportMap[path]; ok {
			path = mapped
		}
		file, ok := c.PackageFile[path]
		if !ok {
			return nil, fmt.Errorf("no export data for %s", path)
		}
		return os.Open(file)
	})
	conf := types.Config{Importer: imp, GoVersion: c.GoVersion}
	if _, err := conf.Check(c.ImportPath, p.fset, files, p.info); err != nil {
		if c.SucceedOnTypecheckFailure {
			return 0
		}
		check(err)
	}
	for _, f := range files {
		ast.Inspect(f, p.visit)
	}
	slices.Sort(p.lines)
	for _, l := range slices.Compact(p.lines) {
		fmt.Fprintln(os.Stderr, l)
	}
	return len(p.lines)
}

func (p *pass) report(at ast.Node, format string, args ...any) {
	p.lines = append(p.lines, fmt.Sprintf("%s: %s", p.fset.Position(at.Pos()), fmt.Sprintf(format, args...)))
}

func (p *pass) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncDecl:
		p.defineName(n)
	case *ast.CallExpr:
		p.outerContext(n)
	case *ast.ExprStmt:
		if call, ok := n.X.(*ast.CallExpr); ok {
			p.dropped(call)
		}
	case *ast.CompositeLit:
		t := p.info.TypeOf(n).Underlying()
		if ptr, ok := t.(*types.Pointer); ok { // &T left out inside a literal of pointers
			t = ptr.Elem().Underlying()
		}
		for i, e := range n.Elts {
			var key ast.Expr
			if kv, ok := e.(*ast.KeyValueExpr); ok {
				key, e = kv.Key, kv.Value
			}
			p.methodValue(e, elementType(t, i, key))
		}
	case *ast.SendStmt:
		if t := p.info.TypeOf(n.Chan); t != nil {
			if ch, ok := t.Underlying().(*types.Chan); ok {
				p.methodValue(n.Value, ch.Elem())
			}
		}
	}
	return true
}

// elementType is the type that element i of a literal of type t is assigned to.
func elementType(t types.Type, i int, key ast.Expr) types.Type {
	switch t := t.(type) {
	case interface{ Elem() types.Type }: // slice, array, map
		return t.Elem()
	case *types.Struct:
		for j := range t.NumFields() {
			if id, ok := key.(*ast.Ident); ok && id.Name == t.Field(j).Name() || key == nil && i == j {
				return t.Field(j).Type()
			}
		}
	}
	return types.Typ[types.Invalid]
}

// methodValue finds a generic method, or a generic function of another package, that stands without type arguments
// as an element of a literal or as the value of a send. go/types accepts it and the compiler of go1.27.5 crashes.
func (p *pass) methodValue(e ast.Expr, want types.Type) {
	for {
		par, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = par.X
	}
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return
	}
	f, ok := p.info.Uses[sel.Sel].(*types.Func)
	if !ok || f.Signature().TypeParams().Len() == 0 {
		return
	}
	p.report(e, "methodvalue: go1.27.5 crashes on %s in this place; assign it to a variable of type %s first, or wrap it in a function",
		types.ExprString(e), types.TypeString(want, func(q *types.Package) string { return q.Name() }))
}

// defineName finds a method that takes a definition but has a name nobody calls.
func (p *pass) defineName(f *ast.FuncDecl) {
	if f.Recv == nil || len(f.Type.Params.List) != 1 {
		return
	}
	want := map[string][]string{
		"TableDef": {"DefineTable", "DefineGroup"}, "ViewDef": {"DefineView"}, "ProcedureDef": {"DefineProcedure"},
	}[inDeform(p.info.TypeOf(f.Type.Params.List[0].Type))]
	if want != nil && !slices.Contains(want, f.Name.Name) {
		p.report(f.Name, "definetable: nobody calls %s; the method must be named %s", f.Name.Name, strings.Join(want, " or "))
	}
}

// outerContext checks the context of every call inside a function given to WithinTx or Savepoint that goes to
// deform or to a helper with a *deform.Client in sight: it must come from the parameter of that function, or from
// DetachTx. The body is read in source order, so a context that is overwritten with an outer one counts as outer.
func (p *pass) outerContext(call *ast.CallExpr) {
	name := p.callee(call)
	if name != "WithinTx" && name != "Savepoint" {
		return
	}
	for _, a := range call.Args {
		lit, ok := a.(*ast.FuncLit)
		if !ok {
			continue
		}
		inner := map[types.Object]bool{} // contexts that carry the transaction
		for _, f := range lit.Type.Params.List {
			for _, id := range f.Names {
				inner[p.info.Defs[id]] = true
			}
		}
		from := func(e ast.Node, env map[types.Object]bool) (ok bool) {
			ast.Inspect(e, func(n ast.Node) bool {
				if id, is := n.(*ast.Ident); is && env[p.info.Uses[id]] {
					ok = true
				}
				if c, is := n.(*ast.CallExpr); is && p.callee(c) == "DetachTx" {
					ok = true
				}
				return !ok
			})
			return ok
		}
		cloneEnv := func(src map[types.Object]bool) map[types.Object]bool {
			dst := make(map[types.Object]bool, len(src))
			for k, v := range src {
				dst[k] = v
			}
			return dst
		}
		var walk func(n ast.Node, env map[types.Object]bool)
		walk = func(n ast.Node, env map[types.Object]bool) {
			if n == nil {
				return
			}
			switch n := n.(type) {
			case *ast.FuncLit: // nested closure gets an isolated context map
				childEnv := cloneEnv(env)
				for _, f := range n.Type.Params.List {
					for _, id := range f.Names {
						if isContext(p.info.TypeOf(f.Type)) {
							childEnv[p.info.Defs[id]] = true
						}
					}
				}
				walk(n.Body, childEnv)
			case *ast.IfStmt:
				walk(n.Init, env)
				walk(n.Cond, env)
				walk(n.Body, cloneEnv(env))
				if n.Else != nil {
					walk(n.Else, cloneEnv(env))
				}
			case *ast.SwitchStmt:
				walk(n.Init, env)
				walk(n.Tag, env)
				walk(n.Body, cloneEnv(env))
			case *ast.TypeSwitchStmt:
				walk(n.Init, env)
				walk(n.Assign, env)
				walk(n.Body, cloneEnv(env))
			case *ast.SelectStmt:
				walk(n.Body, cloneEnv(env))
			case *ast.CaseClause:
				childEnv := cloneEnv(env)
				for _, e := range n.List {
					walk(e, childEnv)
				}
				for _, st := range n.Body {
					walk(st, childEnv)
				}
			case *ast.CommClause:
				childEnv := cloneEnv(env)
				walk(n.Comm, childEnv)
				for _, st := range n.Body {
					walk(st, childEnv)
				}
			case *ast.BlockStmt:
				childEnv := cloneEnv(env)
				for _, st := range n.List {
					walk(st, childEnv)
				}
			case *ast.AssignStmt:
				for _, rhs := range n.Rhs {
					walk(rhs, env)
				}
				for i, l := range n.Lhs {
					if id, ok := l.(*ast.Ident); ok && isContext(p.info.TypeOf(l)) {
						env[p.object(id)] = from(n.Rhs[min(i, len(n.Rhs)-1)], env)
					}
				}
			case *ast.ValueSpec:
				for _, val := range n.Values {
					walk(val, env)
				}
				for i, id := range n.Names {
					if len(n.Values) > 0 && isContext(p.info.TypeOf(id)) {
						env[p.object(id)] = from(n.Values[min(i, len(n.Values)-1)], env)
					}
				}
			case *ast.CallExpr:
				if p.callee(n) != "DetachTx" && p.touchesDeform(n) {
					for _, arg := range n.Args {
						if isContext(p.info.TypeOf(arg)) && !from(arg, env) {
							p.report(arg, "outerctx: this context does not come from the function given to %s, so the call runs outside the transaction; pass that function's context, or deform.DetachTx(ctx)", name)
						}
					}
				}
				walk(n.Fun, env)
				for _, arg := range n.Args {
					walk(arg, env)
				}
			default:
				ast.Inspect(n, func(child ast.Node) bool {
					if child == n {
						return true
					}
					if child != nil {
						walk(child, env)
					}
					return false
				})
			}
		}
		walk(lit.Body, inner)
	}
}

func isContext(t types.Type) bool { return t != nil && t.String() == "context.Context" }

func (p *pass) object(id *ast.Ident) types.Object {
	if o := p.info.Defs[id]; o != nil {
		return o
	}
	return p.info.Uses[id]
}

// touchesDeform reports whether call goes to deform, or to a helper that gets a *deform.Client: as an argument, or in a
// field of an argument or of the receiver. A client behind an interface, a closure or a package variable is not seen.
func (p *pass) touchesDeform(call *ast.CallExpr) bool {
	if p.callee(call) != "" {
		return true
	}
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && p.info.Selections[sel] != nil && holdsClient(p.info.TypeOf(sel.X), 3) {
		return true
	}
	return slices.ContainsFunc(call.Args, func(a ast.Expr) bool { return holdsClient(p.info.TypeOf(a), 3) })
}

// holdsClient looks for a *deform.Client in t and in the fields of structs, depth levels down.
func holdsClient(t types.Type, depth int) bool {
	if name := inDeform(t); name != "" || depth == 0 {
		return name == "Client"
	}
	if ptr, ok := t.Underlying().(*types.Pointer); ok {
		t = ptr.Elem()
	}
	st, ok := t.Underlying().(*types.Struct)
	if !ok {
		return false
	}
	for f := range st.Fields() {
		if holdsClient(f.Type(), depth-1) {
			return true
		}
	}
	return false
}

// dropped finds an immutable builder whose result nobody takes. An explicit "_ =" is taken as intended.
func (p *pass) dropped(call *ast.CallExpr) {
	name := p.callee(call)
	result := inDeform(p.info.TypeOf(call))
	if name == "" || result == "" || strings.HasSuffix(result, "Spec") || strings.HasSuffix(result, "Def") || result == "Result" {
		return
	}
	base := ast.Expr(call)
	for {
		c, ok := base.(*ast.CallExpr)
		if !ok {
			break
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok {
			break
		}
		base = sel.X
	}
	if id, ok := base.(*ast.Ident); ok {
		if v, ok := p.info.Uses[id].(*types.Var); ok && inDeform(v.Type()) != "Client" {
			p.report(call, "discarded: %s returns a new value and leaves %s unchanged; write %s = %s", name, id.Name, id.Name, types.ExprString(call))
			return
		}
	}
	if m, _, _ := types.LookupFieldOrMethod(p.info.TypeOf(call), true, nil, "IRStmt"); m != nil {
		p.report(call, "unexecuted: the statement is built but never sent; end it with Exec(ctx)")
		return
	}
	p.report(call, "discarded: the result of %s is not used", name)
}

// callee names the function or method of deform, pg, my, lite or fn that call calls.
func (p *pass) callee(call *ast.CallExpr) string {
	fun := call.Fun
	switch ix := fun.(type) {
	case *ast.IndexExpr:
		fun = ix.X
	case *ast.IndexListExpr:
		fun = ix.X
	}
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return ""
	}
	f, ok := p.info.Uses[sel.Sel].(*types.Func)
	if !ok || !ours(f.Pkg()) {
		return ""
	}
	return f.Name()
}

// inDeform gives the name of a type declared in the module, without pointer and type arguments.
func inDeform(t types.Type) string {
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || !ours(n.Obj().Pkg()) {
		return ""
	}
	return n.Obj().Name()
}
