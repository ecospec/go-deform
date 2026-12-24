package deform

import (
	"context"
	"fmt"
	"iter"
	"reflect"
	"slices"
	"sync"
	"sync/atomic"

	"github.com/ecospec/go-deform/internal/ir"
)

// Params stands for the parameters of a compiled statement.
type Params[P any] struct{ owner *byte }

// Value writes the whole parameter as one bound value.
func (p *Params[P]) Value() ScalarExpr[P] {
	n := ir.NewNode(ir.OpParam, ir.NullNever)
	n.SetType(typeRecord[P]())
	var owner any
	if p != nil && p.owner != nil {
		owner = p.owner
	}
	n.SetVal(ir.Late{Owner: owner})
	return ScalarExpr[P]{n}
}

// Arg writes one bound value that get takes out of the parameter.
func (p *Params[P]) Arg[V any](get func(P) V) ScalarExpr[V] {
	n := ir.NewNode(ir.OpParam, ir.NullNever)
	n.SetType(typeRecord[V]())
	var owner any
	if p != nil && p.owner != nil {
		owner = p.owner
	}
	n.SetVal(ir.Late{Get: func(raw any) any {
		pv, _ := raw.(P)
		return get(pv)
	}, Owner: owner})
	return ScalarExpr[V]{n}
}

type compiledCore struct {
	s               *ir.Stmt
	origin          *Client
	owner           *byte
	unbound         bool
	compileErr      error
	rendered        *Rendered
	plan            *selectPlan
	bindings        []paramBinding
	hasSecret       bool
	compiledDialect *ir.Dialect
	compiledSchema  string
	compiledName    string
}

func compileStmt(s *ir.Stmt, owner *byte, isMust bool) (*compiledCore, error) {
	if s == nil {
		return nil, ErrShape
	}
	if s.Err != nil {
		return nil, s.Err
	}
	if isMust {
		if err := checkNoLazyDef(s); err != nil {
			return nil, err
		}
	}
	if err := checkParamOwnership(s, owner); err != nil {
		return nil, err
	}
	c := stmtClient(s)
	if c == nil {
		plan, err := planProjection(s)
		if err != nil {
			return nil, err
		}
		return &compiledCore{
			s:       s,
			owner:   owner,
			unbound: true,
			plan:    plan,
		}, nil
	}
	rend, plan, bindings, hasSecret, err := renderStatementCompiling(c, s, owner)
	if err != nil {
		return nil, err
	}
	return &compiledCore{
		s:               s,
		origin:          c,
		owner:           owner,
		rendered:        rend,
		plan:            plan,
		bindings:        bindings,
		hasSecret:       hasSecret,
		compiledDialect: c.dialect,
		compiledSchema:  c.schema,
		compiledName:    rend.Name,
	}, nil
}

func (cc *compiledCore) rebindClient(c *Client) (*ir.Stmt, *compiledCore) {
	ns := rebound(cc.s, c)
	if cc.unbound && c != nil {
		rend, plan, bindings, hasSecret, err := renderStatementCompiling(c, ns, cc.owner)
		nc := &compiledCore{
			s:               ns,
			origin:          c,
			owner:           cc.owner,
			compileErr:      err,
			rendered:        rend,
			plan:            plan,
			bindings:        bindings,
			hasSecret:       hasSecret,
			compiledDialect: c.dialect,
			compiledSchema:  c.schema,
		}
		if rend != nil {
			nc.compiledName = rend.Name
		}
		return ns, nc
	}
	nc := *cc
	nc.s = ns
	return ns, &nc
}

func renderStatementCompiling(c *Client, s *ir.Stmt, owner *byte) (*Rendered, *selectPlan, []paramBinding, bool, error) {
	if s == nil {
		return nil, nil, nil, false, ErrShape
	}
	if s.Err != nil {
		return nil, nil, nil, false, s.Err
	}
	r := acquireRenderer(c)
	defer releaseRenderer(r)
	r.compiling = true
	r.compileOwner = owner
	if !r.runStmt(s, false) {
		return nil, nil, nil, r.hasSecret, r.err
	}
	var bindingsCopy []paramBinding
	if len(r.bindings) > 0 {
		bindingsCopy = make([]paramBinding, len(r.bindings))
		copy(bindingsCopy, r.bindings)
	}
	return r.buildRendered(c, s), r.plan, bindingsCopy, r.hasSecret, nil
}

// checkNoLazyDef prevents package-level MustCompile* from triggering DefineView or step-2 DefineTable during init.
func checkNoLazyDef(s *ir.Stmt) error {
	if s == nil {
		return nil
	}
	switch s.Form {
	case "CREATE TABLE", "CREATE VIEW", "CREATE MATERIALIZED VIEW", "CREATE INDEX", "ALTER TABLE", "CREATE VIRTUAL TABLE":
		return &reason{"deform: MustCompile* cannot finalize DefineTable or DefineView during package init; use Compile*", ErrDefinition}
	}
	return nil
}

func checkParamOwnership(s *ir.Stmt, owner *byte) error {
	var err error
	walkStmtNodes(s, func(n *ir.Node) {
		if err != nil || n == nil || n.Op() != ir.OpParam {
			return
		}
		late, ok := n.Val().(ir.Late)
		if !ok {
			return
		}
		if owner == nil {
			err = ErrDetachedParam
			return
		}
		if late.Owner != nil && late.Owner != any(owner) {
			err = ErrForeignParam
		}
	})
	return err
}

func walkStmtNodes(s *ir.Stmt, fn func(*ir.Node)) {
	if s == nil {
		return
	}
	var walkNode func(*ir.Node)
	walkNode = func(n *ir.Node) {
		if n == nil {
			return
		}
		fn(n)
		if st, ok := n.Val().(*ir.Stmt); ok && st != nil {
			walkStmtNodes(st, fn)
		}
		for i := range n.NumArgs() {
			walkNode(n.ArgAt(i))
		}
	}
	for _, cl := range s.Clauses {
		for _, n := range cl.Nodes {
			walkNode(n)
		}
		for _, a := range cl.Sets {
			walkNode(a.Col)
			walkNode(a.Src)
		}
		for _, st := range cl.Stmts {
			walkStmtNodes(st, fn)
		}
		for _, rel := range cl.Rels {
			if rel != nil && rel.ID.Body != nil {
				walkStmtNodes(rel.ID.Body, fn)
			}
		}
	}
	for _, a := range s.Proj.Sets {
		walkNode(a.Col)
		walkNode(a.Src)
	}
}

func (cc *compiledCore) targetClient() (*Client, error) {
	if cc.compileErr != nil {
		return nil, cc.compileErr
	}
	if cc.unbound {
		return nil, ErrNoExecutor
	}
	c := stmtClient(cc.s)
	if c == nil {
		return nil, ErrNoExecutor
	}
	if !sameDialect(c.dialect, cc.compiledDialect) {
		return nil, &reason{
			text: fmt.Sprintf("deform: WithClient dialect or options (including mysql.WithLocation) do not match the client that compiled this query"),
			is:   ErrShape,
		}
	}
	if c.schema != cc.compiledSchema {
		return nil, &reason{
			text: fmt.Sprintf("deform: WithClient schema %q does not match compiled schema %q", c.schema, cc.compiledSchema),
			is:   ErrShape,
		}
	}
	return c, nil
}

func isPlainBindValue(v any, n *ir.Node, d *ir.Dialect) bool {
	if n != nil && (n.Kind() == ir.KindJSON || (n.Type() != nil && n.Type().Encode != nil)) {
		return false
	}
	var rt reflect.Type
	switch v.(type) {
	case int64:
		rt = reflect.TypeFor[int64]()
	case int:
		rt = reflect.TypeFor[int]()
	case int32:
		rt = reflect.TypeFor[int32]()
	case string:
		rt = reflect.TypeFor[string]()
	case float64:
		rt = reflect.TypeFor[float64]()
	case bool:
		rt = reflect.TypeFor[bool]()
	default:
		return false
	}
	if d != nil && len(d.Types) > 0 {
		if rec := d.Types[rt]; rec != nil && rec.Encode != nil {
			return false
		}
	}
	return true
}

func (cc *compiledCore) bindArgs(c *Client, p any) ([]any, bool, error) {
	if len(cc.bindings) == 0 {
		return slices.Clone(cc.rendered.Args), cc.hasSecret, nil
	}
	args := make([]any, len(cc.rendered.Args))
	copy(args, cc.rendered.Args)
	hasSecret := cc.hasSecret
	var r *renderer
	for _, b := range cc.bindings {
		if !b.isLate {
			continue
		}
		late, ok := args[b.argIndex].(ir.Late)
		if !ok {
			continue
		}
		v, err := evalLate(late, p)
		if err != nil {
			if r != nil {
				releaseRenderer(r)
			}
			return nil, hasSecret, err
		}
		if isPlainBindValue(v, b.node, c.dialect) {
			args[b.argIndex] = v
			continue
		}
		if r == nil {
			r = acquireRenderer(c)
		}
		enc := r.encodeValue(v, b.node)
		if r.err != nil {
			err := r.err
			releaseRenderer(r)
			return nil, hasSecret, err
		}
		if _, isSec := enc.(ir.Secret); isSec {
			hasSecret = true
		}
		args[b.argIndex] = enc
	}
	if r != nil {
		releaseRenderer(r)
	}
	return args, hasSecret, nil
}

func (cc *compiledCore) prepareRun(ctx context.Context, p any, closed *atomic.Bool, preparedOn *ir.Session, stmt PreparedStmt) (*Client, Rendered, PreparedStmt, bool, error) {
	if cc == nil {
		return nil, Rendered{}, nil, false, ErrShape
	}
	if closed != nil && closed.Load() {
		return nil, Rendered{}, nil, false, ErrStmtClosed
	}
	c, err := cc.targetClient()
	if err != nil {
		return nil, Rendered{}, nil, false, err
	}
	args, hasSec, err := cc.bindArgs(c, p)
	if err != nil {
		return nil, Rendered{}, nil, false, err
	}
	var prep PreparedStmt
	if stmt != nil {
		prep, err = selectPrepared(c.session(ctx), preparedOn, stmt)
		if err != nil {
			return nil, Rendered{}, nil, false, err
		}
	}
	rend := *cc.rendered
	rend.Args = args
	// P1-06: HookInfo.Name uses rebound client's name when non-empty (SQL comment stays fixed from compile time).
	if c != nil && c.name != "" && c != cc.origin {
		rend.Name = c.name
	}
	return c, rend, prep, hasSec, nil
}

// CompileSelect renders a query once, caching the read-only projection plan; every run only binds arguments
// and allocates fresh scan state/slots without re-running the row function.
// MustCompileSelect must not finalize DefineView or the second step of DefineTable during package init
// (returns ErrDefinition if the renderer would need rel.Defined before init completes).
func CompileSelect[P, R any](build func(*Params[P]) *SelectQuery[R]) (*CompiledQuery[P, R], error) {
	owner := new(byte)
	q := build(&Params[P]{owner: owner})
	if q == nil {
		return nil, ErrShape
	}
	cc, err := compileStmt(q.s, owner, false)
	if err != nil {
		return nil, err
	}
	return &CompiledQuery[P, R]{s: q.s, core: cc}, nil
}

// CompileReturning renders a statement with RETURNING once, caching the read-only projection plan.
// MustCompileReturning must not finalize DefineView or the second step of DefineTable during package init.
func CompileReturning[P, R any](build func(*Params[P]) *RowStmt[R]) (*CompiledQuery[P, R], error) {
	owner := new(byte)
	q := build(&Params[P]{owner: owner})
	if q == nil {
		return nil, ErrShape
	}
	cc, err := compileStmt(q.s, owner, false)
	if err != nil {
		return nil, err
	}
	return &CompiledQuery[P, R]{s: q.s, core: cc}, nil
}

// CompileExec renders a statement without rows once.
// MustCompileExec must not finalize DefineView or the second step of DefineTable during package init.
func CompileExec[P any](build func(*Params[P]) Statement) (*CompiledExec[P], error) {
	owner := new(byte)
	st := build(&Params[P]{owner: owner})
	if st == nil {
		return nil, ErrShape
	}
	s := ir.OpenStmt(st.IRStmt())
	cc, err := compileStmt(s, owner, false)
	if err != nil {
		return nil, err
	}
	return &CompiledExec[P]{s: s, core: cc}, nil
}

// MustCompileSelect is CompileSelect for package-level variables; it panics on error.
// It must not finalize DefineTable (step 2) or DefineView during package init (ErrDefinition).
func MustCompileSelect[P, R any](build func(*Params[P]) *SelectQuery[R]) *CompiledQuery[P, R] {
	owner := new(byte)
	q := build(&Params[P]{owner: owner})
	if q == nil {
		panic(ErrShape)
	}
	cc := must(compileStmt(q.s, owner, true))
	return &CompiledQuery[P, R]{s: q.s, core: cc}
}

// MustCompileReturning is CompileReturning for package-level variables; it panics on error.
// It must not finalize DefineTable (step 2) or DefineView during package init (ErrDefinition).
func MustCompileReturning[P, R any](build func(*Params[P]) *RowStmt[R]) *CompiledQuery[P, R] {
	owner := new(byte)
	q := build(&Params[P]{owner: owner})
	if q == nil {
		panic(ErrShape)
	}
	cc := must(compileStmt(q.s, owner, true))
	return &CompiledQuery[P, R]{s: q.s, core: cc}
}

// MustCompileExec is CompileExec for package-level variables; it panics on error.
// It must not finalize DefineTable (step 2) or DefineView during package init (ErrDefinition).
func MustCompileExec[P any](build func(*Params[P]) Statement) *CompiledExec[P] {
	owner := new(byte)
	st := build(&Params[P]{owner: owner})
	if st == nil {
		panic(ErrShape)
	}
	s := ir.OpenStmt(st.IRStmt())
	cc := must(compileStmt(s, owner, true))
	return &CompiledExec[P]{s: s, core: cc}
}

func must[Q any](q Q, err error) Q {
	if err != nil {
		panic(err)
	}
	return q
}

func rebound(s *ir.Stmt, c *Client) *ir.Stmt {
	b := *s
	b.Client = c
	return &b
}

// CompiledQuery is a rendered query that returns rows.
type CompiledQuery[P, R any] struct {
	s    *ir.Stmt
	core *compiledCore
}

// ToSQL returns the SQL text and the arguments for p.
func (q *CompiledQuery[P, R]) ToSQL(p P) (string, []any, error) {
	if q == nil || q.core == nil {
		return "", nil, ErrShape
	}
	c, err := q.core.targetClient()
	if err != nil {
		return "", nil, err
	}
	args, _, err := q.core.bindArgs(c, p)
	if err != nil {
		return "", nil, err
	}
	return q.core.rendered.SQL, args, nil
}

// WithClient runs the same SQL on another client. Its dialect, the options of the dialect (including
// mysql.WithLocation) and its WithSchema must match those of the client that compiled it; otherwise running it fails.
// HookInfo.Name uses c's name when non-empty (else the compile-time name); the SQL comment stays fixed at compile time.
func (q *CompiledQuery[P, R]) WithClient(c *Client) *CompiledQuery[P, R] {
	ns, nc := q.core.rebindClient(c)
	return &CompiledQuery[P, R]{s: ns, core: nc}
}

// All runs the query and returns every row.
func (q *CompiledQuery[P, R]) All[_ lazy[R]](ctx context.Context, p P) ([]R, error) {
	if q == nil {
		return nil, ErrShape
	}
	c, rend, _, hasSec, err := q.core.prepareRun(ctx, p, nil, nil, nil)
	if err != nil {
		return nil, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) R)
	var out []R
	if err := runStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, nil, false, false, func(row *Row) {
		if out == nil {
			out = make([]R, 0, 8)
		}
		if fn != nil {
			out = append(out, fn(row))
		} else {
			typed, _ := q.core.plan.run(row).(R)
			out = append(out, typed)
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// One runs the query and returns its only row.
func (q *CompiledQuery[P, R]) One[_ lazy[R]](ctx context.Context, p P) (R, error) {
	var out R
	if q == nil {
		return out, ErrShape
	}
	c, rend, _, hasSec, err := q.core.prepareRun(ctx, p, nil, nil, nil)
	if err != nil {
		return out, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) R)
	if err := runStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, nil, true, true, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = q.core.plan.run(row).(R)
		}
	}); err != nil {
		var zero R
		return zero, err
	}
	return out, nil
}

// OneOrNil runs the query and reports whether there was a row.
func (q *CompiledQuery[P, R]) OneOrNil[_ lazy[R]](ctx context.Context, p P) (R, bool, error) {
	var out R
	if q == nil {
		return out, false, ErrShape
	}
	c, rend, _, hasSec, err := q.core.prepareRun(ctx, p, nil, nil, nil)
	if err != nil {
		return out, false, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) R)
	found := false
	if err := runStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, nil, true, false, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = q.core.plan.run(row).(R)
		}
		found = true
	}); err != nil {
		var zero R
		return zero, false, err
	}
	return out, found, nil
}

// Iter runs the query and yields rows one by one.
func (q *CompiledQuery[P, R]) Iter[_ lazy[R]](ctx context.Context, p P) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		var zero R
		if q == nil {
			yield(zero, ErrShape)
			return
		}
		c, rend, _, hasSec, err := q.core.prepareRun(ctx, p, nil, nil, nil)
		if err != nil {
			yield(zero, err)
			return
		}
		fn, _ := q.s.Proj.Func.(func(*Row) R)
		iterStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, nil, func(row *Row) (bool, error) {
			var val R
			if fn != nil {
				val = fn(row)
			} else {
				val, _ = q.core.plan.run(row).(R)
			}
			if err := row.end(); err != nil {
				return false, err
			}
			return yield(val, nil), nil
		}, func(err error) {
			yield(zero, err)
		})
	}
}

func (cc *compiledCore) prepare(ctx context.Context) (PreparedStmt, *ir.Session, error) {
	c, err := cc.targetClient()
	if err != nil {
		return nil, nil, err
	}
	sess := c.session(ctx)
	if err := c.acquireActive(sess); err != nil {
		return nil, nil, err
	}
	defer c.releaseActive(sess)
	exec := c.activeExec(ctx)
	if exec == nil {
		return nil, nil, ErrNoExecutor
	}
	prep, ok := exec.(StmtPreparer)
	if !ok {
		return nil, nil, &reason{"deform: executor does not implement StmtPreparer", ErrUnsupportedByDriver}
	}
	ps, err := prep.PrepareContext(ctx, cc.rendered.SQL)
	if err != nil {
		return nil, nil, wrapSecretErr(err, cc.hasSecret)
	}
	return ps, sess, nil
}

// Prepare prepares the statement on the server.
func (q *CompiledQuery[P, R]) Prepare(ctx context.Context) (*PreparedQuery[P, R], error) {
	if q == nil || q.core == nil {
		return nil, ErrShape
	}
	ps, sess, err := q.core.prepare(ctx)
	if err != nil {
		return nil, err
	}
	return &PreparedQuery[P, R]{s: q.s, core: q.core, stmt: ps, preparedOn: sess}, nil
}

// PreparedQuery is a query prepared on the server.
type PreparedQuery[P, R any] struct {
	s          *ir.Stmt
	core       *compiledCore
	stmt       PreparedStmt
	preparedOn *ir.Session
	mu         sync.Mutex
	closed     atomic.Bool
}

// ToSQL returns the SQL text and the arguments for p.
func (q *PreparedQuery[P, R]) ToSQL(p P) (string, []any, error) {
	if q == nil || q.core == nil {
		return "", nil, ErrShape
	}
	if q.closed.Load() {
		return "", nil, ErrStmtClosed
	}
	c, err := q.core.targetClient()
	if err != nil {
		return "", nil, err
	}
	args, _, err := q.core.bindArgs(c, p)
	if err != nil {
		return "", nil, err
	}
	return q.core.rendered.SQL, args, nil
}

// All runs the query and returns every row.
func (q *PreparedQuery[P, R]) All[_ lazy[R]](ctx context.Context, p P) ([]R, error) {
	if q == nil {
		return nil, ErrShape
	}
	c, rend, prep, hasSec, err := q.core.prepareRun(ctx, p, &q.closed, q.preparedOn, q.stmt)
	if err != nil {
		return nil, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) R)
	var out []R
	if err := runStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, prep, false, false, func(row *Row) {
		if out == nil {
			out = make([]R, 0, 8)
		}
		if fn != nil {
			out = append(out, fn(row))
		} else {
			typed, _ := q.core.plan.run(row).(R)
			out = append(out, typed)
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// One runs the query and returns its only row.
func (q *PreparedQuery[P, R]) One[_ lazy[R]](ctx context.Context, p P) (R, error) {
	var out R
	if q == nil {
		return out, ErrShape
	}
	c, rend, prep, hasSec, err := q.core.prepareRun(ctx, p, &q.closed, q.preparedOn, q.stmt)
	if err != nil {
		return out, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) R)
	if err := runStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, prep, true, true, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = q.core.plan.run(row).(R)
		}
	}); err != nil {
		var zero R
		return zero, err
	}
	return out, nil
}

// OneOrNil runs the query and reports whether there was a row.
func (q *PreparedQuery[P, R]) OneOrNil[_ lazy[R]](ctx context.Context, p P) (R, bool, error) {
	var out R
	if q == nil {
		return out, false, ErrShape
	}
	c, rend, prep, hasSec, err := q.core.prepareRun(ctx, p, &q.closed, q.preparedOn, q.stmt)
	if err != nil {
		return out, false, err
	}
	fn, _ := q.s.Proj.Func.(func(*Row) R)
	found := false
	if err := runStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, prep, true, false, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = q.core.plan.run(row).(R)
		}
		found = true
	}); err != nil {
		var zero R
		return zero, false, err
	}
	return out, found, nil
}

// Iter runs the query and yields rows one by one.
func (q *PreparedQuery[P, R]) Iter[_ lazy[R]](ctx context.Context, p P) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		var zero R
		if q == nil {
			yield(zero, ErrShape)
			return
		}
		c, rend, prep, hasSec, err := q.core.prepareRun(ctx, p, &q.closed, q.preparedOn, q.stmt)
		if err != nil {
			yield(zero, err)
			return
		}
		fn, _ := q.s.Proj.Func.(func(*Row) R)
		iterStmtRows(ctx, c, q.s, &rend, q.core.plan, hasSec, prep, func(row *Row) (bool, error) {
			var val R
			if fn != nil {
				val = fn(row)
			} else {
				val, _ = q.core.plan.run(row).(R)
			}
			if err := row.end(); err != nil {
				return false, err
			}
			return yield(val, nil), nil
		}, func(err error) {
			yield(zero, err)
		})
	}
}

// Close releases the server-side statement.
func (q *PreparedQuery[P, R]) Close() error {
	if q == nil || q.stmt == nil {
		return nil
	}
	q.mu.Lock()
	already := q.closed.Swap(true)
	q.mu.Unlock()
	if already {
		return nil
	}
	return q.stmt.Close()
}

// CompiledExec is a rendered statement without rows.
type CompiledExec[P any] struct {
	s    *ir.Stmt
	core *compiledCore
}

// ToSQL returns the SQL text and the arguments for p.
func (q *CompiledExec[P]) ToSQL(p P) (string, []any, error) {
	if q == nil || q.core == nil {
		return "", nil, ErrShape
	}
	c, err := q.core.targetClient()
	if err != nil {
		return "", nil, err
	}
	args, _, err := q.core.bindArgs(c, p)
	if err != nil {
		return "", nil, err
	}
	return q.core.rendered.SQL, args, nil
}

// WithClient runs the same SQL on another client. Its dialect, the options of the dialect and its WithSchema must be those
// of the client that compiled it; otherwise running it fails, because the names in the text would be of another schema.
func (q *CompiledExec[P]) WithClient(c *Client) *CompiledExec[P] {
	ns, nc := q.core.rebindClient(c)
	return &CompiledExec[P]{s: ns, core: nc}
}

// Exec runs the statement.
func (q *CompiledExec[P]) Exec(ctx context.Context, p P) (Result, error) {
	if q == nil {
		return zeroResult{}, ErrShape
	}
	c, rend, _, hasSec, err := q.core.prepareRun(ctx, p, nil, nil, nil)
	if err != nil {
		return zeroResult{}, err
	}
	return execRendered(ctx, c, q.s, &rend, hasSec, nil)
}

func selectPrepared(sess, preparedOn *ir.Session, stmt PreparedStmt) (PreparedStmt, error) {
	if preparedOn != nil {
		if preparedOn.State == ir.TxClosed || sess != preparedOn {
			return nil, ErrStmtClosed
		}
		return stmt, nil
	}
	if sess != nil {
		return nil, nil // run on the active transaction executor instead of bypassing it via pool stmt
	}
	return stmt, nil
}

// Prepare prepares the statement on the server.
func (q *CompiledExec[P]) Prepare(ctx context.Context) (*PreparedExec[P], error) {
	if q == nil || q.core == nil {
		return nil, ErrShape
	}
	ps, sess, err := q.core.prepare(ctx)
	if err != nil {
		return nil, err
	}
	return &PreparedExec[P]{s: q.s, core: q.core, stmt: ps, preparedOn: sess}, nil
}

// PreparedExec is a statement without rows prepared on the server.
type PreparedExec[P any] struct {
	s          *ir.Stmt
	core       *compiledCore
	stmt       PreparedStmt
	preparedOn *ir.Session
	mu         sync.Mutex
	closed     atomic.Bool
}

// ToSQL returns the SQL text and the arguments for p.
func (q *PreparedExec[P]) ToSQL(p P) (string, []any, error) {
	if q == nil || q.core == nil {
		return "", nil, ErrShape
	}
	if q.closed.Load() {
		return "", nil, ErrStmtClosed
	}
	c, err := q.core.targetClient()
	if err != nil {
		return "", nil, err
	}
	args, _, err := q.core.bindArgs(c, p)
	if err != nil {
		return "", nil, err
	}
	return q.core.rendered.SQL, args, nil
}

// Exec runs the statement.
func (q *PreparedExec[P]) Exec(ctx context.Context, p P) (Result, error) {
	if q == nil {
		return zeroResult{}, ErrShape
	}
	c, rend, prep, hasSec, err := q.core.prepareRun(ctx, p, &q.closed, q.preparedOn, q.stmt)
	if err != nil {
		return zeroResult{}, err
	}
	return execRendered(ctx, c, q.s, &rend, hasSec, prep)
}

// Close releases the server-side statement.
func (q *PreparedExec[P]) Close() error {
	if q == nil || q.stmt == nil {
		return nil
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed.Swap(true) {
		return nil
	}
	return q.stmt.Close()
}
