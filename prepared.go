package deform

import (
	"context"
	"errors"
	"fmt"
	"iter"
	"sync"
	"sync/atomic"
	"time"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/ast"
)

type paramOwner struct {
	compiling bool
}

type paramMarker struct {
	owner *paramOwner
	idx   int
}

type paramNode struct {
	owner  *paramOwner
	idx    int
	pgType string
}

func (n paramNode) pgParamType() string { return n.pgType }

func (n paramNode) AppendSQL(w *ast.Writer) error {
	if n.owner == nil || (!n.owner.compiling && !w.Detached()) {
		return ErrDetachedParam
	}
	w.AddArg(paramMarker{owner: n.owner, idx: n.idx})
	return nil
}

// Params defines typed input placeholders bound to parameter type P during
// CompileSelect, CompileExec, or CompileReturning. P may be a struct for
// multiple parameters or a scalar type for a single parameter.
type Params[P any] struct {
	owner   *paramOwner
	getters []func(P) any
}

// Value returns a placeholder expression representing the entire parameter P.
func (p *Params[P]) Value() ScalarExpr[P] {
	return Arg(p, func(v P) P { return v })
}

// Arg registers a typed parameter getter on p and returns a ScalarExpr[V].
func (p *Params[P]) Arg[V any](get func(P) V) ScalarExpr[V] {
	return Arg(p, get)
}

// Arg registers a typed parameter getter on p and returns a ScalarExpr[V]
// usable anywhere an Expr[V] is accepted. The returned expression may appear
// multiple times in the same query.
func Arg[P, V any](p *Params[P], get func(P) V) ScalarExpr[V] {
	if p == nil || p.owner == nil || !p.owner.compiling {
		panic("deform: Arg requires an active Params inside CompileSelect, CompileExec, or CompileReturning")
	}
	if get == nil {
		panic("deform: Arg requires a non-nil getter")
	}
	idx := len(p.getters)
	p.getters = append(p.getters, func(param P) any { return get(param) })
	var zero V
	return ScalarExpr[V]{node: paramNode{owner: p.owner, idx: idx, pgType: pgParamType(zero)}}
}

// ExecQuery is implemented by single-statement write builders (*InsertQuery,
// *InsertFromQuery, *UpdateQuery, *DeleteQuery).
type ExecQuery interface {
	writeQuery
	ToSQL() (string, []any, error)
	Exec(ctx context.Context) (Result, error)
}

type argBinding[P any] struct {
	pos int
	get func(P) any
}

type dialectSignature struct {
	name                 string
	tableSchema          string
	tableName            string
	explicitSchema       string
	explicitName         string
	quoteChar            byte
	placeholderStyle     ast.PlaceholderStyle
	identityQualifier    bool
	customSample         string
	supportsReturning    bool
	supportsILike        bool
	supportsDeleteUsing  bool
	supportsFilterClause bool
	mysqlLegacyValues    bool
	normalizesTimeArg    bool
}

func signatureForDialect(d dialect.Dialect) dialectSignature {
	if d == nil {
		return dialectSignature{}
	}
	s0, n0 := d.TableQualifier("", "t")
	s1, n1 := d.TableQualifier("s", "t")
	var quoteChar byte
	var phStyle ast.PlaceholderStyle
	var idQual bool
	var customSample string
	if fast, ok := d.(ast.DialectFast); ok && fast.PlaceholderStyle() != ast.PlaceholderCustom {
		quoteChar = fast.QuoteChar()
		phStyle = fast.PlaceholderStyle()
		idQual = fast.IdentityQualifier()
	} else {
		customSample, _, _ = ast.Compile(d, ast.NodeFunc(func(w *ast.Writer) error {
			w.Dialect().WriteIdent(w, "a")
			w.AddArg(1)
			return nil
		}))
	}
	normalizesTime := false
	if norm, ok := d.(ast.ArgNormalizer); ok {
		_, normalizesTime = norm.NormalizeArg(time.Unix(0, 0).UTC()).(string)
	}
	return dialectSignature{
		name:                 d.Name(),
		tableSchema:          s0,
		tableName:            n0,
		explicitSchema:       s1,
		explicitName:         n1,
		quoteChar:            quoteChar,
		placeholderStyle:     phStyle,
		identityQualifier:    idQual,
		customSample:         customSample,
		supportsReturning:    d.SupportsReturning(),
		supportsILike:        d.SupportsILike(),
		supportsDeleteUsing:  d.SupportsDeleteUsing(),
		supportsFilterClause: d.SupportsFilterClause(),
		mysqlLegacyValues:    d.MySQLUseLegacyValues(),
		normalizesTimeArg:    normalizesTime,
	}
}

func clientSignature(c *Client) dialectSignature {
	if c.hasDialectSig {
		return c.dialectSig
	}
	return signatureForDialect(c.dialect)
}

type compiledTemplate[P any] struct {
	client         *Client
	dialectName    string
	dialectSig     dialectSignature
	schemaOverride string
	normalizer     ast.ArgNormalizer
	op             OperationKind
	lockAccess     execAccess
	target         TableSource
	sql            string
	baseArgs       []any
	slots          []argBinding[P]
	numArgs        int
	err            error
}

func newCompiledTemplate[P any](c *Client, op OperationKind, access execAccess, target TableSource, query string, rawArgs []any, p *Params[P]) (compiledTemplate[P], error) {
	if c == nil || c.dialect == nil {
		return compiledTemplate[P]{}, fmt.Errorf("deform: query has no dialect configured")
	}
	var slots []argBinding[P]
	hasStatic := false
	for i, arg := range rawArgs {
		if m, ok := arg.(paramMarker); ok {
			if m.owner != p.owner {
				return compiledTemplate[P]{}, ErrForeignParam
			}
			slots = append(slots, argBinding[P]{pos: i, get: p.getters[m.idx]})
		} else {
			hasStatic = true
		}
	}
	var baseArgs []any
	if hasStatic {
		baseArgs = make([]any, len(rawArgs))
		for i, arg := range rawArgs {
			if _, ok := arg.(paramMarker); !ok {
				baseArgs[i] = arg
			}
		}
	}
	normalizer, _ := c.dialect.(ast.ArgNormalizer)
	return compiledTemplate[P]{
		client:         c,
		dialectName:    c.dialect.Name(),
		dialectSig:     clientSignature(c),
		schemaOverride: c.schemaOverride,
		normalizer:     normalizer,
		op:             op,
		lockAccess:     access,
		target:         target,
		sql:            query,
		baseArgs:       baseArgs,
		slots:          slots,
		numArgs:        len(rawArgs),
	}, nil
}

func (t compiledTemplate[P]) withClient(c *Client) compiledTemplate[P] {
	t.client = c
	if t.err != nil {
		return t
	}
	if c == nil {
		return t
	}
	if c.err != nil {
		t.err = c.err
		return t
	}
	if c.dialect == nil {
		t.err = fmt.Errorf("deform: query has no dialect configured")
		return t
	}
	if t.dialectName != "" && c.dialect.Name() != t.dialectName {
		t.err = fmt.Errorf("deform: compiled query dialect %q does not match client dialect %q", t.dialectName, c.dialect.Name())
		return t
	}
	if clientSignature(c) != t.dialectSig {
		t.err = fmt.Errorf("deform: compiled query dialect options for %q do not match client dialect options", c.dialect.Name())
		return t
	}
	if c.schemaOverride != t.schemaOverride {
		t.err = fmt.Errorf("deform: compiled query schema %q does not match client schema %q", t.schemaOverride, c.schemaOverride)
		return t
	}
	t.normalizer, _ = c.dialect.(ast.ArgNormalizer)
	return t
}

func (t *compiledTemplate[P]) evalArgs(param P) []any {
	n := t.numArgs
	if n == 0 {
		return nil
	}
	norm := t.normalizer
	if len(t.slots) == 1 && t.baseArgs == nil {
		v := t.slots[0].get(param)
		if norm != nil {
			v = norm.NormalizeArg(v)
		}
		return []any{v}
	}
	args := make([]any, n)
	if t.baseArgs != nil {
		copy(args, t.baseArgs)
	}
	for _, s := range t.slots {
		v := s.get(param)
		if norm != nil {
			v = norm.NormalizeArg(v)
		}
		args[s.pos] = v
	}
	return args
}

func (t *compiledTemplate[P]) resolveExec(ctx context.Context) (Executor, *txRoot, bool, error) {
	if ctx == nil {
		return nil, nil, false, errNilContext
	}
	if t.err != nil {
		return nil, nil, false, t.err
	}
	if t.client == nil {
		return nil, nil, false, ErrNoExecutor
	}
	return t.client.resolveExec(ctx, t.lockAccess)
}

func (t *compiledTemplate[P]) prepareStmt(ctx context.Context) (PreparedStmt, Executor, bool, *txRoot, error) {
	if ctx == nil {
		return nil, nil, false, nil, errNilContext
	}
	if t.err != nil {
		return nil, nil, false, nil, t.err
	}
	if t.client == nil {
		return nil, nil, false, nil, ErrNoExecutor
	}
	// Prepare uses accessRead so pool-level FOR UPDATE / write statements can be
	// prepared once outside a transaction; lock/read-only checks run at execute time.
	exec, root, inTx, err := t.client.resolveExec(ctx, accessRead)
	if err != nil {
		return nil, nil, false, nil, err
	}
	preparer, ok := exec.(StmtPreparer)
	if !ok {
		return nil, nil, false, nil, errors.New("deform: executor does not implement StmtPreparer")
	}
	if err := root.acquire(); err != nil {
		return nil, nil, false, nil, err
	}
	defer root.release()
	preCanceled := ctx != nil && ctx.Err() != nil
	stmt, err := preparer.PrepareContext(ctx, t.sql)
	if err != nil {
		root.observeExecErr(ctx, err, preCanceled)
		return nil, nil, false, nil, err
	}
	return stmt, exec, inTx, root, nil
}

func checkPreparedTxReuse(exec Executor, inTx bool, preparedOn Executor, preparedInTx bool, root *txRoot) error {
	if !preparedInTx {
		return nil
	}
	if !inTx || exec != preparedOn {
		return fmt.Errorf("deform: transaction-scoped prepared statement used outside its transaction: %w", ErrStmtClosed)
	}
	if root != nil && root.isClosed() {
		return fmt.Errorf("deform: transaction-scoped prepared statement used after transaction ended: %w", ErrStmtClosed)
	}
	if fin, ok := exec.(interface{ TxFinished() bool }); ok && fin.TxFinished() {
		return fmt.Errorf("deform: transaction-scoped prepared statement used after transaction ended: %w", ErrStmtClosed)
	}
	return nil
}

// CompiledQuery is an immutable, precompiled row-returning query template
// (SELECT or write RETURNING). It is safe for concurrent use, requires no
// Close, and automatically participates in WithinTx and hooks.
type CompiledQuery[P, R any] struct {
	compiledTemplate[P]
	plan    *selectPlan[R]
	capHint int
}

// CompileSelect builds and compiles a parameterized SELECT query once.
func CompileSelect[P, R any](build func(*Params[P]) *SelectQuery[R]) (*CompiledQuery[P, R], error) {
	if build == nil {
		return nil, fmt.Errorf("deform: nil query builder callback")
	}
	owner := &paramOwner{compiling: true}
	defer func() { owner.compiling = false }()
	p := &Params[P]{owner: owner}
	q := build(p)
	if q == nil {
		return nil, fmt.Errorf("deform: query builder returned nil")
	}
	if q.plan == nil {
		return nil, fmt.Errorf("deform: SELECT requires a projection")
	}
	sqlStr, rawArgs, err := q.ToSQL()
	if err != nil {
		return nil, err
	}
	tmpl, err := newCompiledTemplate(q.client, OpSelect, q.lockAccess(), q.from, sqlStr, rawArgs, p)
	if err != nil {
		return nil, err
	}
	capHint := 0
	if q.hasLimit && q.limit > 0 && q.limit <= 1024 {
		capHint = q.limit
	}
	return &CompiledQuery[P, R]{compiledTemplate: tmpl, plan: q.plan, capHint: capHint}, nil
}

// MustCompileSelect calls CompileSelect and panics on error.
func MustCompileSelect[P, R any](build func(*Params[P]) *SelectQuery[R]) *CompiledQuery[P, R] {
	q, err := CompileSelect(build)
	if err != nil {
		panic(err)
	}
	return q
}

// CompileReturning builds and compiles a parameterized write RETURNING query once.
func CompileReturning[P, R any](build func(*Params[P]) *ReturningQuery[R]) (*CompiledQuery[P, R], error) {
	if build == nil {
		return nil, fmt.Errorf("deform: nil query builder callback")
	}
	owner := &paramOwner{compiling: true}
	defer func() { owner.compiling = false }()
	p := &Params[P]{owner: owner}
	q := build(p)
	if q == nil || q.err != nil || q.query == nil {
		if q != nil && q.err != nil {
			return nil, q.err
		}
		return nil, fmt.Errorf("deform: query builder returned nil")
	}
	if _, ok := q.query.(*BatchInsertQuery); ok {
		return nil, fmt.Errorf("deform: batch insert cannot be compiled into a single statement")
	}
	if _, ok := q.query.(*BatchUpdateQuery); ok {
		return nil, fmt.Errorf("deform: batch update cannot be compiled into a single statement")
	}
	chunks, err := q.query.writeChunks()
	if err != nil {
		return nil, err
	}
	if len(chunks) != 1 {
		return nil, fmt.Errorf("deform: compiled returning query must produce exactly one statement")
	}
	sqlStr, rawArgs, err := q.ToSQL()
	if err != nil {
		return nil, err
	}
	b := q.query.writeInfo()
	tmpl, err := newCompiledTemplate(b.client, q.query.writeOp(), accessWrite, b.table, sqlStr, rawArgs, p)
	if err != nil {
		return nil, err
	}
	plan := &selectPlan[R]{columns: q.columns, factories: q.factories, fn: q.fn}
	return &CompiledQuery[P, R]{compiledTemplate: tmpl, plan: plan}, nil
}

// MustCompileReturning calls CompileReturning and panics on error.
func MustCompileReturning[P, R any](build func(*Params[P]) *ReturningQuery[R]) *CompiledQuery[P, R] {
	q, err := CompileReturning(build)
	if err != nil {
		panic(err)
	}
	return q
}

// SQL returns the precompiled SQL string.
func (q *CompiledQuery[P, R]) SQL() string {
	if q == nil {
		return ""
	}
	return q.sql
}

// Bind returns the precompiled SQL string and bound argument slice for param.
func (q *CompiledQuery[P, R]) Bind(param P) (string, []any) {
	if q == nil {
		return "", nil
	}
	return q.sql, q.evalArgs(param)
}

// WithClient returns a copy bound to c, allowing package-level templates built
// with NewBuilder to execute against a live client with the same dialect and
// schema override.
func (q *CompiledQuery[P, R]) WithClient(c *Client) *CompiledQuery[P, R] {
	if q == nil {
		return &CompiledQuery[P, R]{compiledTemplate: compiledTemplate[P]{err: errNilQuery}}
	}
	clone := *q
	clone.compiledTemplate = q.compiledTemplate.withClient(c)
	return &clone
}

func (q *CompiledQuery[P, R]) open(ctx context.Context, cur *rowCursor, param P) error {
	if q == nil {
		return errNilQuery
	}
	if q.plan == nil {
		return fmt.Errorf("deform: query has no scan plan")
	}
	exec, root, inTx, err := q.resolveExec(ctx)
	if err != nil {
		return err
	}
	return cur.open(ctx, q.client, exec, root, q.op, q.target, q.sql, q.evalArgs(param), inTx, q.plan.factories, q.plan.columns)
}

func (q *CompiledQuery[P, R]) All(ctx context.Context, param P) ([]R, error) {
	var cur rowCursor
	if err := q.open(ctx, &cur, param); err != nil {
		return nil, err
	}
	return scanAll(&cur, q.plan.fn, q.capHint)
}

func (q *CompiledQuery[P, R]) One(ctx context.Context, param P) (R, error) {
	var cur rowCursor
	if err := q.open(ctx, &cur, param); err != nil {
		var zero R
		return zero, err
	}
	return scanOne(&cur, q.plan.fn)
}

// OneOrNil returns (zero, false, nil) when the query matches no rows.
func (q *CompiledQuery[P, R]) OneOrNil(ctx context.Context, param P) (R, bool, error) {
	return oneOrNil(q.One(ctx, param))
}

func (q *CompiledQuery[P, R]) Iter(ctx context.Context, param P) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		var cur rowCursor
		if err := q.open(ctx, &cur, param); err != nil {
			var zero R
			yield(zero, err)
			return
		}
		stopped, err := scanIter(&cur, q.plan.fn, yield)
		if err != nil && !stopped {
			var zero R
			yield(zero, err)
		}
	}
}

// Prepare creates a database-level prepared statement for this compiled query.
// The caller must call Close when done. Inside WithinTx/BeginTx, execution
// automatically binds the statement to the active transaction.
func (q *CompiledQuery[P, R]) Prepare(ctx context.Context) (*PreparedQuery[P, R], error) {
	if q == nil {
		return nil, errNilQuery
	}
	stmt, preparedOn, inTx, state, err := q.prepareStmt(ctx)
	if err != nil {
		return nil, err
	}
	return &PreparedQuery[P, R]{
		compiled:     *q,
		stmt:         stmt,
		preparedOn:   preparedOn,
		preparedInTx: inTx,
		preparedRoot: state,
	}, nil
}

// PreparedQuery combines a precompiled query template with a database-prepared
// statement (PreparedStmt). Close must be called when no longer needed.
type PreparedQuery[P, R any] struct {
	compiled     CompiledQuery[P, R]
	stmt         PreparedStmt
	preparedOn   Executor
	preparedInTx bool
	preparedRoot *txRoot
	mu           sync.RWMutex
	closed       atomic.Bool
	closeOnce    sync.Once
	closeErr     error
}

func (p *PreparedQuery[P, R]) SQL() string {
	if p == nil {
		return ""
	}
	return p.compiled.SQL()
}
func (p *PreparedQuery[P, R]) Bind(param P) (string, []any) {
	if p == nil {
		return "", nil
	}
	return p.compiled.Bind(param)
}

func (p *PreparedQuery[P, R]) Close() error {
	if p == nil {
		return nil
	}
	p.closeOnce.Do(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.closed.Store(true)
		if p.stmt != nil {
			p.closeErr = p.stmt.Close()
		}
	})
	return p.closeErr
}

func (p *PreparedQuery[P, R]) open(ctx context.Context, cur *rowCursor, param P) error {
	if p == nil {
		return errNilQuery
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed.Load() {
		return ErrStmtClosed
	}
	if p.preparedInTx && p.preparedRoot != nil && p.preparedRoot.isClosed() {
		return fmt.Errorf("deform: transaction-scoped prepared statement used after transaction ended (%w): %w", ErrTxClosed, ErrStmtClosed)
	}
	if p.compiled.plan == nil {
		return fmt.Errorf("deform: query has no scan plan")
	}
	exec, root, inTx, err := p.compiled.resolveExec(ctx)
	if err != nil {
		return err
	}
	if err := checkPreparedTxReuse(exec, inTx, p.preparedOn, p.preparedInTx, p.preparedRoot); err != nil {
		return err
	}
	c := p.compiled.client
	args := p.compiled.evalArgs(param)
	if err := root.acquire(); err != nil {
		return err
	}
	handoff := false
	defer func() {
		if !handoff {
			root.release()
		}
	}()
	if !inTx || exec == p.preparedOn {
		handoff = true
		return cur.openStmtAcquired(ctx, c, p.stmt, false, root, p.compiled.op, p.compiled.target, p.compiled.sql, args, inTx, p.compiled.plan.factories, p.compiled.plan.columns)
	}
	if binder, ok := exec.(txStmtBinder); ok {
		preCanceled := ctx != nil && ctx.Err() != nil
		bound, closeAfter, err := binder.bindStmt(ctx, p.stmt)
		if err != nil {
			root.observeExecErr(ctx, err, preCanceled)
			return err
		}
		if bound != nil {
			handoff = true
			return cur.openStmtAcquired(ctx, c, bound, closeAfter, root, p.compiled.op, p.compiled.target, p.compiled.sql, args, inTx, p.compiled.plan.factories, p.compiled.plan.columns)
		}
	}
	handoff = true
	return cur.openAcquired(ctx, c, exec, root, p.compiled.op, p.compiled.target, p.compiled.sql, args, inTx, p.compiled.plan.factories, p.compiled.plan.columns)
}

func (p *PreparedQuery[P, R]) All(ctx context.Context, param P) ([]R, error) {
	var cur rowCursor
	if err := p.open(ctx, &cur, param); err != nil {
		return nil, err
	}
	return scanAll(&cur, p.compiled.plan.fn, p.compiled.capHint)
}

func (p *PreparedQuery[P, R]) One(ctx context.Context, param P) (R, error) {
	var cur rowCursor
	if err := p.open(ctx, &cur, param); err != nil {
		var zero R
		return zero, err
	}
	return scanOne(&cur, p.compiled.plan.fn)
}

// OneOrNil returns (zero, false, nil) when the prepared query matches no rows.
func (p *PreparedQuery[P, R]) OneOrNil(ctx context.Context, param P) (R, bool, error) {
	return oneOrNil(p.One(ctx, param))
}

func (p *PreparedQuery[P, R]) Iter(ctx context.Context, param P) iter.Seq2[R, error] {
	return func(yield func(R, error) bool) {
		var cur rowCursor
		if err := p.open(ctx, &cur, param); err != nil {
			var zero R
			yield(zero, err)
			return
		}
		stopped, err := scanIter(&cur, p.compiled.plan.fn, yield)
		if err != nil && !stopped {
			var zero R
			yield(zero, err)
		}
	}
}

// CompiledExec is an immutable, precompiled single-statement write template
// (INSERT, INSERT ... SELECT, UPDATE, or DELETE).
type CompiledExec[P any] struct {
	compiledTemplate[P]
}

// CompileExec builds and compiles a parameterized write statement once.
func CompileExec[P any](build func(*Params[P]) ExecQuery) (*CompiledExec[P], error) {
	if build == nil {
		return nil, fmt.Errorf("deform: nil query builder callback")
	}
	owner := &paramOwner{compiling: true}
	defer func() { owner.compiling = false }()
	p := &Params[P]{owner: owner}
	q := build(p)
	if q == nil || q.isNil() {
		return nil, fmt.Errorf("deform: query builder returned nil")
	}
	if _, ok := q.(*BatchInsertQuery); ok {
		return nil, fmt.Errorf("deform: batch insert cannot be compiled into a single statement")
	}
	if _, ok := q.(*BatchUpdateQuery); ok {
		return nil, fmt.Errorf("deform: batch update cannot be compiled into a single statement")
	}
	chunks, err := q.writeChunks()
	if err != nil {
		return nil, err
	}
	if len(chunks) != 1 {
		return nil, fmt.Errorf("deform: compiled exec query must produce exactly one statement")
	}
	sqlStr, rawArgs, err := q.ToSQL()
	if err != nil {
		return nil, err
	}
	b := q.writeInfo()
	tmpl, err := newCompiledTemplate(b.client, q.writeOp(), accessWrite, b.table, sqlStr, rawArgs, p)
	if err != nil {
		return nil, err
	}
	return &CompiledExec[P]{compiledTemplate: tmpl}, nil
}

// MustCompileExec calls CompileExec and panics on error.
func MustCompileExec[P any](build func(*Params[P]) ExecQuery) *CompiledExec[P] {
	q, err := CompileExec(build)
	if err != nil {
		panic(err)
	}
	return q
}

func (q *CompiledExec[P]) SQL() string {
	if q == nil {
		return ""
	}
	return q.sql
}
func (q *CompiledExec[P]) Bind(param P) (string, []any) {
	if q == nil {
		return "", nil
	}
	return q.sql, q.evalArgs(param)
}

func (q *CompiledExec[P]) WithClient(c *Client) *CompiledExec[P] {
	if q == nil {
		return &CompiledExec[P]{compiledTemplate: compiledTemplate[P]{err: errNilQuery}}
	}
	clone := *q
	clone.compiledTemplate = q.compiledTemplate.withClient(c)
	return &clone
}

func (q *CompiledExec[P]) Exec(ctx context.Context, param P) (Result, error) {
	if q == nil {
		return nil, errNilQuery
	}
	exec, root, inTx, err := q.resolveExec(ctx)
	if err != nil {
		return nil, err
	}
	args := q.evalArgs(param)
	if err := root.acquire(); err != nil {
		return nil, err
	}
	defer root.release()
	callCtx := ctx
	var after func(HookResult)
	if len(q.client.hooks) > 0 {
		callCtx, after = runHooks(ctx, q.client.hooks, newHookInfo(q.client, q.op, q.target, q.sql, args, inTx))
	}
	preCanceled := callCtx != nil && callCtx.Err() != nil
	res, err := exec.ExecContext(callCtx, q.sql, args...)
	if err != nil {
		root.observeExecErr(callCtx, err, preCanceled)
	}
	if after != nil {
		var rows int64
		if err == nil && res != nil {
			rows, _ = res.RowsAffected()
		}
		after(HookResult{Rows: rows, Err: err})
	}
	return res, err
}

// Prepare creates a database-level prepared statement for this write template.
// The caller must call Close when done.
func (q *CompiledExec[P]) Prepare(ctx context.Context) (*PreparedExec[P], error) {
	if q == nil {
		return nil, errNilQuery
	}
	stmt, preparedOn, inTx, root, err := q.prepareStmt(ctx)
	if err != nil {
		return nil, err
	}
	return &PreparedExec[P]{
		compiled:     *q,
		stmt:         stmt,
		preparedOn:   preparedOn,
		preparedInTx: inTx,
		preparedRoot: root,
	}, nil
}

// PreparedExec combines a precompiled write template with a database-prepared
// statement (PreparedStmt). Close must be called when no longer needed.
type PreparedExec[P any] struct {
	compiled     CompiledExec[P]
	stmt         PreparedStmt
	preparedOn   Executor
	preparedInTx bool
	preparedRoot *txRoot
	mu           sync.RWMutex
	closed       atomic.Bool
	closeOnce    sync.Once
	closeErr     error
}

func (p *PreparedExec[P]) SQL() string {
	if p == nil {
		return ""
	}
	return p.compiled.SQL()
}
func (p *PreparedExec[P]) Bind(param P) (string, []any) {
	if p == nil {
		return "", nil
	}
	return p.compiled.Bind(param)
}

func (p *PreparedExec[P]) Close() error {
	if p == nil {
		return nil
	}
	p.closeOnce.Do(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		p.closed.Store(true)
		if p.stmt != nil {
			p.closeErr = p.stmt.Close()
		}
	})
	return p.closeErr
}

func (p *PreparedExec[P]) Exec(ctx context.Context, param P) (Result, error) {
	if p == nil {
		return nil, errNilQuery
	}
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed.Load() {
		return nil, ErrStmtClosed
	}
	if p.preparedInTx && p.preparedRoot != nil && p.preparedRoot.isClosed() {
		return nil, fmt.Errorf("deform: transaction-scoped prepared statement used after transaction ended (%w): %w", ErrTxClosed, ErrStmtClosed)
	}
	exec, root, inTx, err := p.compiled.resolveExec(ctx)
	if err != nil {
		return nil, err
	}
	if err := checkPreparedTxReuse(exec, inTx, p.preparedOn, p.preparedInTx, p.preparedRoot); err != nil {
		return nil, err
	}
	c := p.compiled.client
	args := p.compiled.evalArgs(param)
	if err := root.acquire(); err != nil {
		return nil, err
	}
	defer root.release()
	callCtx := ctx
	var after func(HookResult)
	if len(c.hooks) > 0 {
		callCtx, after = runHooks(ctx, c.hooks, newHookInfo(c, p.compiled.op, p.compiled.target, p.compiled.sql, args, inTx))
	}
	preCanceled := callCtx != nil && callCtx.Err() != nil
	var res Result
	if !inTx || exec == p.preparedOn {
		res, err = p.stmt.ExecContext(callCtx, args...)
	} else if binder, ok := exec.(txStmtBinder); ok {
		var bound PreparedStmt
		var closeAfter bool
		bound, closeAfter, err = binder.bindStmt(callCtx, p.stmt)
		if err == nil {
			if bound != nil {
				res, err = bound.ExecContext(callCtx, args...)
				if closeAfter {
					err = errors.Join(err, bound.Close())
				}
			} else {
				res, err = exec.ExecContext(callCtx, p.compiled.sql, args...)
			}
		}
	} else {
		res, err = exec.ExecContext(callCtx, p.compiled.sql, args...)
	}
	if err != nil {
		root.observeExecErr(callCtx, err, preCanceled)
	}
	if after != nil {
		var rows int64
		if err == nil && res != nil {
			rows, _ = res.RowsAffected()
		}
		after(HookResult{Rows: rows, Err: err})
	}
	return res, err
}
