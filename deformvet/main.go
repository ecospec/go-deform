// Command deformvet is the static checker for go-deform v2. It uses the standard library only and runs as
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
	"reflect"
	"slices"
	"strconv"
	"strings"
)

const root = "github.com/ecospec/go-deform"

// ours reports whether p is a package of deform. The examples are code of a user, although they live in the module.
func ours(p *types.Package) bool {
	return p != nil && isOursPath(p.Path())
}

func isOursPath(importPath string) bool {
	clean := strings.TrimSuffix(importPath, "_test")
	if idx := strings.IndexByte(clean, ' '); idx >= 0 {
		clean = clean[:idx]
	}
	return (clean == root || strings.HasPrefix(clean, root+"/")) &&
		!strings.HasPrefix(clean, root+"/examples/") &&
		!strings.HasPrefix(clean, root+"/e2e")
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
	importPath     string
	fset           *token.FileSet
	info           *types.Info
	lines          []string
	skipRowLits    map[*ast.FuncLit]bool
	checkedRowLits map[*ast.FuncLit]bool
}

func run(c *config) int {
	p := &pass{
		importPath:     c.ImportPath,
		fset:           token.NewFileSet(),
		skipRowLits:    map[*ast.FuncLit]bool{},
		checkedRowLits: map[*ast.FuncLit]bool{},
		info: &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Uses:       map[*ast.Ident]types.Object{},
			Defs:       map[*ast.Ident]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Instances:  map[*ast.Ident]types.Instance{},
		},
	}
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
	// Pre-mark inline FuncLit arguments to deformtest.CheckRowFunc so negative tests of CheckRowFunc are not blocked.
	for _, f := range files {
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if ok && p.callee(call) == "CheckRowFunc" {
				for _, a := range call.Args {
					if lit, isLit := a.(*ast.FuncLit); isLit {
						p.skipRowLits[lit] = true
					}
				}
			}
			return true
		})
	}
	for _, f := range files {
		ast.Inspect(f, p.visit)
	}
	slices.Sort(p.lines)
	unique := slices.Compact(p.lines)
	for _, l := range unique {
		fmt.Fprintln(os.Stderr, l)
	}
	return len(unique)
}

func (p *pass) report(at ast.Node, format string, args ...any) {
	p.lines = append(p.lines, fmt.Sprintf("%s: %s", p.fset.Position(at.Pos()), fmt.Sprintf(format, args...)))
}

func (p *pass) isInternalDeformPkg() bool {
	return isOursPath(p.importPath)
}

func isRowReadMethod(name string) bool {
	switch name {
	case "Get", "GetPtr", "GetNull", "GetMap", "Nullable":
		return true
	}
	return false
}

func (p *pass) visit(n ast.Node) bool {
	switch n := n.(type) {
	case *ast.FuncDecl:
		p.defineName(n)
		if !p.isInternalDeformPkg() && n.Body != nil {
			p.checkRowFunc(n.Type, n.Body)
		}
	case *ast.FuncLit:
		if !p.isInternalDeformPkg() && !p.skipRowLits[n] && !p.checkedRowLits[n] && n.Body != nil {
			p.checkedRowLits[n] = true
			p.checkRowFunc(n.Type, n.Body)
		}
	case *ast.StructType:
		if !p.isInternalDeformPkg() {
			p.checkModelStruct(n)
		}
	case *ast.CallExpr:
		p.outerContext(n)
	case *ast.ExprStmt:
		if call, ok := n.X.(*ast.CallExpr); ok {
			p.dropped(call)
		}
	case *ast.CompositeLit:
		tv := p.info.TypeOf(n)
		if tv == nil {
			return true
		}
		t := tv.Underlying()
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

func isDeformRowType(t types.Type) bool {
	ptr, ok := t.(*types.Pointer)
	if !ok {
		return false
	}
	return inDeform(ptr.Elem()) == "Row"
}

// checkRowFunc verifies that a function or closure receiving *deform.Row never executes column-slot reads
// (Get, GetPtr, GetNull, GetMap, Nullable, or delegating *deform.Row to a helper) conditionally inside
// if/else, switch, select, loops, short-circuit &&/|| operands, or after a conditional early return.
func (p *pass) checkRowFunc(ft *ast.FuncType, body *ast.BlockStmt) {
	if ft == nil || ft.Params == nil || body == nil {
		return
	}
	rowParams := map[types.Object]bool{}
	for _, field := range ft.Params.List {
		if !isDeformRowType(p.info.TypeOf(field.Type)) {
			continue
		}
		for _, id := range field.Names {
			if obj := p.info.Defs[id]; obj != nil {
				rowParams[obj] = true
			}
		}
	}
	if len(rowParams) == 0 {
		return
	}

	isRowIdent := func(e ast.Expr) bool {
		id, ok := e.(*ast.Ident)
		return ok && rowParams[p.info.Uses[id]]
	}

	var blockAlwaysExits func(st ast.Stmt) bool
	blockAlwaysExits = func(st ast.Stmt) bool {
		if st == nil {
			return false
		}
		switch s := st.(type) {
		case *ast.ReturnStmt:
			return true
		case *ast.BranchStmt:
			return s.Tok == token.GOTO
		case *ast.ExprStmt:
			if call, ok := s.X.(*ast.CallExpr); ok {
				if id, isID := call.Fun.(*ast.Ident); isID && id.Name == "panic" {
					return true
				}
			}
		case *ast.BlockStmt:
			for _, item := range s.List {
				if blockAlwaysExits(item) {
					return true
				}
			}
		case *ast.IfStmt:
			return s.Else != nil && blockAlwaysExits(s.Body) && blockAlwaysExits(s.Else)
		}
		return false
	}

	var blockHasAnyExit func(n ast.Node) bool
	blockHasAnyExit = func(n ast.Node) bool {
		found := false
		ast.Inspect(n, func(cur ast.Node) bool {
			if found || cur == nil {
				return false
			}
			if _, isLit := cur.(*ast.FuncLit); isLit {
				return false
			}
			switch s := cur.(type) {
			case *ast.ReturnStmt:
				found = true
				return false
			case *ast.BranchStmt:
				if s.Tok == token.GOTO {
					found = true
					return false
				}
			}
			return true
		})
		return found
	}

	var walkExpr func(e ast.Expr, cond bool)
	var walkStmt func(st ast.Stmt, cond bool, afterCondExit *bool)

	walkExpr = func(e ast.Expr, cond bool) {
		if e == nil {
			return
		}
		switch x := e.(type) {
		case *ast.FuncLit:
			p.checkedRowLits[x] = true
			p.checkRowFunc(x.Type, x.Body)
			// Also check if the closure captures outer rowParams and reads them inside the closure!
			ast.Inspect(x.Body, func(inner ast.Node) bool {
				call, ok := inner.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, isSel := call.Fun.(*ast.SelectorExpr); isSel && isRowIdent(sel.X) {
					m := sel.Sel.Name
					if isRowReadMethod(m) && cond {
						p.report(call, "rowbranch: Row.%s must not run conditionally on row data; read all columns unconditionally at top level (or use Row.Nullable for outer-join groups)", m)
					}
				}
				return true
			})
		case *ast.BinaryExpr:
			walkExpr(x.X, cond)
			if x.Op == token.LAND || x.Op == token.LOR {
				walkExpr(x.Y, true)
			} else {
				walkExpr(x.Y, cond)
			}
		case *ast.CallExpr:
			// Check if this is a column-reading call on *deform.Row.
			if sel, ok := unwrapIndexFun(x.Fun).(*ast.SelectorExpr); ok && isRowIdent(sel.X) {
				m := sel.Sel.Name
				if isRowReadMethod(m) {
					if cond {
						p.report(x, "rowbranch: Row.%s must not run conditionally; every row must execute the exact same planned column reads", m)
					}
					if m == "Nullable" {
						// First arg is key expression; second arg is nested func(*deform.Row) T whose body starts unconditional.
						if len(x.Args) > 0 {
							walkExpr(x.Args[0], cond)
						}
						if len(x.Args) > 1 {
							if lit, isLit := x.Args[1].(*ast.FuncLit); isLit {
								p.checkedRowLits[lit] = true
								p.checkRowFunc(lit.Type, lit.Body)
								return
							}
							walkExpr(x.Args[1], cond)
						}
						return
					}
				}
			} else {
				// Passing *deform.Row to a helper function conditionally is also a conditional read.
				for _, arg := range x.Args {
					if isRowIdent(arg) && cond {
						p.report(x, "rowbranch: helper receiving *deform.Row must not run conditionally; every row must execute the exact same planned column reads")
					}
				}
			}
			walkExpr(x.Fun, cond)
			for _, arg := range x.Args {
				walkExpr(arg, cond)
			}
		default:
			ast.Inspect(e, func(child ast.Node) bool {
				if child == e {
					return true
				}
				if ce, ok := child.(ast.Expr); ok {
					walkExpr(ce, cond)
					return false
				}
				if cs, ok := child.(ast.Stmt); ok {
					localExit := false
					walkStmt(cs, cond, &localExit)
					return false
				}
				return true
			})
		}
	}

	walkBlock := func(list []ast.Stmt, cond bool, afterCondExit *bool) {
		for _, item := range list {
			walkStmt(item, cond || *afterCondExit, afterCondExit)
		}
	}

	walkStmt = func(st ast.Stmt, cond bool, afterCondExit *bool) {
		if st == nil {
			return
		}
		isCond := cond || *afterCondExit
		switch s := st.(type) {
		case *ast.BlockStmt:
			localExit := *afterCondExit
			walkBlock(s.List, isCond, &localExit)
			*afterCondExit = localExit
		case *ast.IfStmt:
			if s.Init != nil {
				walkStmt(s.Init, isCond, afterCondExit)
			}
			walkExpr(s.Cond, isCond)
			bodyExit := true
			walkStmt(s.Body, true, &bodyExit)
			if s.Else != nil {
				elseExit := true
				walkStmt(s.Else, true, &elseExit)
			}
			if blockHasAnyExit(s) && !blockAlwaysExits(s) {
				*afterCondExit = true
			}
		case *ast.SwitchStmt:
			if s.Init != nil {
				walkStmt(s.Init, isCond, afterCondExit)
			}
			if s.Tag != nil {
				walkExpr(s.Tag, isCond)
			}
			if s.Body != nil {
				for _, cc := range s.Body.List {
					if clause, ok := cc.(*ast.CaseClause); ok {
						for _, ce := range clause.List {
							walkExpr(ce, true)
						}
						cExit := true
						walkBlock(clause.Body, true, &cExit)
					}
				}
			}
			if blockHasAnyExit(s) {
				*afterCondExit = true
			}
		case *ast.TypeSwitchStmt:
			if s.Init != nil {
				walkStmt(s.Init, isCond, afterCondExit)
			}
			walkStmt(s.Assign, isCond, afterCondExit)
			if s.Body != nil {
				for _, cc := range s.Body.List {
					if clause, ok := cc.(*ast.CaseClause); ok {
						cExit := true
						walkBlock(clause.Body, true, &cExit)
					}
				}
			}
			if blockHasAnyExit(s) {
				*afterCondExit = true
			}
		case *ast.SelectStmt:
			if s.Body != nil {
				for _, cc := range s.Body.List {
					if clause, ok := cc.(*ast.CommClause); ok {
						cExit := true
						if clause.Comm != nil {
							walkStmt(clause.Comm, true, &cExit)
						}
						walkBlock(clause.Body, true, &cExit)
					}
				}
			}
			if blockHasAnyExit(s) {
				*afterCondExit = true
			}
		case *ast.ForStmt:
			if s.Init != nil {
				walkStmt(s.Init, isCond, afterCondExit)
			}
			if s.Cond != nil {
				walkExpr(s.Cond, true)
			}
			if s.Post != nil {
				pExit := true
				walkStmt(s.Post, true, &pExit)
			}
			bExit := true
			walkStmt(s.Body, true, &bExit)
		case *ast.RangeStmt:
			walkExpr(s.X, isCond)
			bExit := true
			walkStmt(s.Body, true, &bExit)
		case *ast.AssignStmt:
			for _, lhs := range s.Lhs {
				walkExpr(lhs, isCond)
			}
			for _, rhs := range s.Rhs {
				walkExpr(rhs, isCond)
			}
		case *ast.ReturnStmt:
			for _, res := range s.Results {
				walkExpr(res, isCond)
			}
		case *ast.ExprStmt:
			walkExpr(s.X, isCond)
		case *ast.DeclStmt:
			if gd, ok := s.Decl.(*ast.GenDecl); ok {
				for _, sp := range gd.Specs {
					if vs, isVS := sp.(*ast.ValueSpec); isVS {
						for _, val := range vs.Values {
							walkExpr(val, isCond)
						}
					}
				}
			}
		case *ast.DeferStmt:
			walkExpr(s.Call, true)
		case *ast.GoStmt:
			walkExpr(s.Call, true)
		case *ast.LabeledStmt:
			walkStmt(s.Stmt, isCond, afterCondExit)
		case *ast.SendStmt:
			walkExpr(s.Chan, isCond)
			walkExpr(s.Value, isCond)
		case *ast.IncDecStmt:
			walkExpr(s.X, isCond)
		}
	}

	afterExit := false
	walkBlock(body.List, false, &afterExit)
}

func unwrapIndexFun(fun ast.Expr) ast.Expr {
	switch ix := fun.(type) {
	case *ast.IndexExpr:
		return ix.X
	case *ast.IndexListExpr:
		return ix.X
	}
	return fun
}

// checkModelStruct validates struct tags on deform model structs (embedding Meta, View, UpdatableView, External, or Derived):
// - Handle fields (PrimaryKey, Unique, Check, ForeignKey, Index, Trigger, Exclude, Policy) must carry name:"...".
// - Column fields (Col, NullCol, JSONCol, NullJSONCol) must use only valid db:"..." flags (pk, auto, type:..., pg:..., mysql:..., sqlite:..., mark:...).
func (p *pass) checkModelStruct(st *ast.StructType) {
	if st == nil || st.Fields == nil {
		return
	}
	hasMarker := false
	isDerived := false
	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			switch inDeform(p.info.TypeOf(f.Type)) {
			case "Meta", "View", "UpdatableView", "External":
				hasMarker = true
			case "Derived":
				hasMarker = true
				isDerived = true
			}
		}
	}
	if !hasMarker {
		return
	}

	for _, f := range st.Fields.List {
		if len(f.Names) == 0 {
			continue
		}
		ft := p.info.TypeOf(f.Type)
		kindName := inDeform(ft)
		if kindName == "" {
			continue
		}
		var rawTag string
		if f.Tag != nil {
			if unq, err := strconv.Unquote(f.Tag.Value); err == nil {
				rawTag = unq
			}
		}
		stag := reflect.StructTag(rawTag)

		switch kindName {
		case "PrimaryKey", "Unique", "Check", "ForeignKey", "Index", "Trigger", "Exclude", "Policy":
			if strings.TrimSpace(stag.Get("name")) == "" {
				for _, id := range f.Names {
					p.report(id, `modeltag: handle field %s (%s) is missing a name:"..." struct tag`, id.Name, kindName)
				}
			}
		case "Col", "NullCol", "JSONCol", "NullJSONCol":
			dbVal := stag.Get("db")
			_, rest, hasOpts := strings.Cut(dbVal, ",")
			if !hasOpts || rest == "" {
				continue
			}
			opts, err := splitDBTagOpts(rest)
			if err != nil {
				for _, id := range f.Names {
					p.report(id, "modeltag: malformed db tag on field %s: %v", id.Name, err)
				}
				continue
			}
			for _, opt := range opts {
				opt = strings.TrimSpace(opt)
				if opt == "" {
					continue
				}
				if !isValidDBTagOpt(opt, isDerived) {
					for _, id := range f.Names {
						if isDerived {
							p.report(id, "modeltag: unknown db tag option %q on field %s; valid options are pk, auto, ordinality, type:..., pg:..., mysql:..., sqlite:..., mark:...", opt, id.Name)
						} else {
							p.report(id, "modeltag: unknown db tag option %q on field %s; valid options are pk, auto, type:..., pg:..., mysql:..., sqlite:..., mark:...", opt, id.Name)
						}
					}
				}
			}
		}
	}
}

func splitDBTagOpts(flags string) ([]string, error) {
	var parts []string
	depth, start := 0, 0
	for i := 0; i < len(flags); i++ {
		switch flags[i] {
		case '(':
			depth++
		case ')':
			depth--
			if depth < 0 {
				return nil, fmt.Errorf("unmatched ')' in %q", flags)
			}
		case ',':
			if depth == 0 {
				parts = append(parts, flags[start:i])
				start = i + 1
			}
		}
	}
	if depth != 0 {
		return nil, fmt.Errorf("unclosed '(' in %q", flags)
	}
	parts = append(parts, flags[start:])
	return parts, nil
}

func isValidDBTagOpt(opt string, isDerived bool) bool {
	if opt == "pk" || opt == "auto" {
		return true
	}
	if isDerived && strings.EqualFold(opt, "ordinality") {
		return true
	}
	for _, pfx := range []string{"type:", "pg:", "mysql:", "sqlite:", "mark:"} {
		if v, ok := strings.CutPrefix(opt, pfx); ok && strings.TrimSpace(v) != "" {
			return true
		}
	}
	return false
}

// outerContext checks the context of every call inside a function given to WithinTx or Savepoint that goes to
// deform or to a helper with a *deform.Client in sight: it must come from the parameter of that function, or from
// DetachTx. Clients explicitly bound via WithExecutor / NewClient on an explicit executor carry their own session
// and are excluded from context session checks.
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
		inner := map[types.Object]bool{}     // contexts that carry the transaction
		txClients := map[types.Object]bool{} // clients bound to an explicit executor via WithExecutor / NewClient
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
		isExplicitExecClientExpr := func(e ast.Expr, clients map[types.Object]bool) bool {
			for {
				if id, isID := e.(*ast.Ident); isID {
					return clients[p.info.Uses[id]]
				}
				c, isCall := e.(*ast.CallExpr)
				if !isCall {
					return false
				}
				cn := p.callee(c)
				if cn == "WithExecutor" || cn == "NewClient" || cn == "NewSQLClient" {
					return true
				}
				sel, isSel := unwrapIndexFun(c.Fun).(*ast.SelectorExpr)
				if !isSel {
					return false
				}
				e = sel.X
			}
		}
		callOnExplicitExecClient := func(c *ast.CallExpr, clients map[types.Object]bool) bool {
			cur := ast.Expr(c)
			for {
				cc, isCall := cur.(*ast.CallExpr)
				if !isCall {
					if id, isID := cur.(*ast.Ident); isID {
						return clients[p.info.Uses[id]]
					}
					return false
				}
				cn := p.callee(cc)
				if cn == "WithExecutor" || cn == "NewClient" || cn == "NewSQLClient" {
					return true
				}
				sel, isSel := unwrapIndexFun(cc.Fun).(*ast.SelectorExpr)
				if !isSel {
					return false
				}
				cur = sel.X
			}
		}
		cloneMap := func(src map[types.Object]bool) map[types.Object]bool {
			dst := make(map[types.Object]bool, len(src))
			for k, v := range src {
				dst[k] = v
			}
			return dst
		}
		var walk func(n ast.Node, env, clients map[types.Object]bool)
		walk = func(n ast.Node, env, clients map[types.Object]bool) {
			if n == nil {
				return
			}
			switch n := n.(type) {
			case *ast.FuncLit: // nested closure gets an isolated context map
				childEnv := cloneMap(env)
				childClients := cloneMap(clients)
				for _, f := range n.Type.Params.List {
					for _, id := range f.Names {
						if isContext(p.info.TypeOf(f.Type)) {
							childEnv[p.info.Defs[id]] = true
						}
					}
				}
				walk(n.Body, childEnv, childClients)
			case *ast.IfStmt:
				walk(n.Init, env, clients)
				walk(n.Cond, env, clients)
				walk(n.Body, cloneMap(env), cloneMap(clients))
				if n.Else != nil {
					walk(n.Else, cloneMap(env), cloneMap(clients))
				}
			case *ast.SwitchStmt:
				walk(n.Init, env, clients)
				walk(n.Tag, env, clients)
				walk(n.Body, cloneMap(env), cloneMap(clients))
			case *ast.TypeSwitchStmt:
				walk(n.Init, env, clients)
				walk(n.Assign, env, clients)
				walk(n.Body, cloneMap(env), cloneMap(clients))
			case *ast.SelectStmt:
				walk(n.Body, cloneMap(env), cloneMap(clients))
			case *ast.CaseClause:
				childEnv := cloneMap(env)
				childClients := cloneMap(clients)
				for _, e := range n.List {
					walk(e, childEnv, childClients)
				}
				for _, st := range n.Body {
					walk(st, childEnv, childClients)
				}
			case *ast.CommClause:
				childEnv := cloneMap(env)
				childClients := cloneMap(clients)
				walk(n.Comm, childEnv, childClients)
				for _, st := range n.Body {
					walk(st, childEnv, childClients)
				}
			case *ast.BlockStmt:
				childEnv := cloneMap(env)
				childClients := cloneMap(clients)
				for _, st := range n.List {
					walk(st, childEnv, childClients)
				}
			case *ast.AssignStmt:
				for _, rhs := range n.Rhs {
					walk(rhs, env, clients)
				}
				for i, l := range n.Lhs {
					id, ok := l.(*ast.Ident)
					if !ok {
						continue
					}
					rhs := n.Rhs[min(i, len(n.Rhs)-1)]
					if isContext(p.info.TypeOf(l)) {
						env[p.object(id)] = from(rhs, env)
					} else if inDeform(p.info.TypeOf(l)) == "Client" {
						clients[p.object(id)] = isExplicitExecClientExpr(rhs, clients)
					}
				}
			case *ast.ValueSpec:
				for _, val := range n.Values {
					walk(val, env, clients)
				}
				for i, id := range n.Names {
					if len(n.Values) == 0 {
						continue
					}
					rhs := n.Values[min(i, len(n.Values)-1)]
					if isContext(p.info.TypeOf(id)) {
						env[p.object(id)] = from(rhs, env)
					} else if inDeform(p.info.TypeOf(id)) == "Client" {
						clients[p.object(id)] = isExplicitExecClientExpr(rhs, clients)
					}
				}
			case *ast.CallExpr:
				cn := p.callee(n)
				if cn != "DetachTx" && !callOnExplicitExecClient(n, clients) && p.touchesDeform(n) {
					for _, arg := range n.Args {
						if isContext(p.info.TypeOf(arg)) && !from(arg, env) {
							p.report(arg, "outerctx: this context does not come from the function given to %s, so the call runs outside the transaction; pass that function's context, or deform.DetachTx(ctx)", name)
						}
					}
				}
				walk(n.Fun, env, clients)
				for _, arg := range n.Args {
					// Do not recurse into a nested WithinTx/Savepoint FuncLit body here: p.visit invokes outerContext
					// on that inner call directly, avoiding duplicate diagnostics on inner statements.
					if (cn == "WithinTx" || cn == "Savepoint") && isFuncLit(arg) {
						continue
					}
					walk(arg, env, clients)
				}
			default:
				ast.Inspect(n, func(child ast.Node) bool {
					if child == n {
						return true
					}
					if child != nil {
						walk(child, env, clients)
					}
					return false
				})
			}
		}
		walk(lit.Body, inner, txClients)
	}
}

func isFuncLit(e ast.Expr) bool {
	_, ok := e.(*ast.FuncLit)
	return ok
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
	if t == nil {
		return false
	}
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
	fun := unwrapIndexFun(call.Fun)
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
	if t == nil {
		return ""
	}
	if ptr, ok := t.(*types.Pointer); ok {
		t = ptr.Elem()
	}
	n, ok := types.Unalias(t).(*types.Named)
	if !ok || !ours(n.Obj().Pkg()) {
		return ""
	}
	return n.Obj().Name()
}
