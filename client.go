package deform

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"iter"
	"log/slog"
	"reflect"
	"strings"
	"time"

	"github.com/ecospec/go-deform/dialect"
	"github.com/ecospec/go-deform/internal/driverr"
	"github.com/ecospec/go-deform/internal/ir"
	"github.com/ecospec/go-deform/internal/sqltext"
)

func init() {
	ir.BeginTestTxFn = func(ctx any, client any, logf func(string, ...any)) (any, func() error, error) {
		c, ok := client.(*Client)
		if !ok || c == nil {
			return nil, nil, ErrNoExecutor
		}
		goCtx, _ := ctx.(context.Context)
		if goCtx == nil {
			goCtx = context.Background()
		}
		tx, txCtx, err := c.BeginTx(goCtx)
		if err != nil {
			return nil, nil, err
		}
		s := c.session(txCtx)
		if s != nil {
			s.Mu.Lock()
			s.TestTx = true
			s.TestLog = logf
			s.Mu.Unlock()
		}
		rollback := func() error {
			return tx.Rollback(context.Background())
		}
		return txCtx, rollback, nil
	}
	ir.CheckModelFn = func(rel *ir.Rel) error {
		if rel == nil {
			return ErrDefinition
		}
		if rel.Err != nil {
			return rel.Err
		}
		if rel.ID.Name == "" {
			return &reason{"deform: model was not bound by NewTable/NewView", ErrDefinition}
		}
		if rel.Defined != nil {
			tbl := rel.Defined()
			if tbl != nil {
				for _, obj := range tbl.Objects {
					if obj != nil && obj.Kind == ir.ObjectForeignKey && obj.Own != nil {
						for _, ref := range obj.Own.Refs {
							if ref != nil && ref.Rel() != nil && ref.Rel().ID.Name == "" {
								return &reason{fmt.Sprintf("deform: foreign key %q references unbound table", obj.Name), ErrDefinition}
							}
						}
					}
				}
			}
		}
		return nil
	}
}

// Client is a dialect, an executor and default attributes for every statement built from it.
type Client struct {
	id     *clientID
	family *clientID // shared by every client derived from this one, also through WithExecutor
	exec   Executor
	// sharedSession reuses the original *ir.Session created by BeginTx when WrapSQLTx wraps that *sql.Tx.
	sharedSession *ir.Session
	adopted       *ir.Session // exec is a transaction begun elsewhere; its state lives here, not in a context
	dialect       dialect.Dialect
	hooks         []Hook
	logger        *slog.Logger
	schema        string
	name          string
	comment       string
	ctes          []*ir.Rel
}

// clientID tells which client began a transaction. It must not have size zero.
type clientID struct{ _ byte }

// NewSQLClient makes a client for a *sql.DB.
func NewSQLClient(db *sql.DB, d dialect.Dialect, opts ...ClientOption) *Client {
	return NewClient(WrapSQLDB(db), d, opts...)
}

// NewClient makes a client for any executor.
func NewClient(exec Executor, d dialect.Dialect, opts ...ClientOption) *Client {
	c := NewBuilder(d, opts...)
	c.family = c.id
	c.setExec(exec)
	return c
}

// setExec takes a TxSession as a transaction of this client. A transaction begun by deform's BeginTx
// reuses its original *ir.Session (sharing Place, ReadOnly, State, Err and Levels) and keeps
// AfterCommit usable; only a transaction begun outside deform is marked adopted and forbids AfterCommit.
func (c *Client) setExec(exec Executor) {
	c.exec, c.adopted, c.sharedSession = exec, nil, nil
	if _, begins := exec.(TxBeginner); begins {
		return
	}
	if tx, ok := exec.(TxSession); ok {
		if origin := lookupTxOrigin(tx); origin != nil {
			c.sharedSession = origin
			return
		}
		var shared *ir.TxShared
		if t, ok := tx.(*stdTx); ok {
			shared = t.shared
		} else {
			shared = new(ir.TxShared)
		}
		c.adopted = &ir.Session{Client: c.id, Family: c.family, Exec: tx, Place: ir.InTx, Levels: make([]ir.Level, 1), Shared: shared}
	}
}

// NewBuilder makes a template client that only renders SQL. Its family is nil; calling WithExecutor
// on a template starts an independent family so pools built from the same template do not collide.
func NewBuilder(d dialect.Dialect, opts ...ClientOption) *Client {
	c := &Client{id: new(clientID), dialect: d}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// ClientOption configures a new client.
type ClientOption func(*Client)

// WithHooks runs hooks around every statement.
func WithHooks(hooks ...Hook) ClientOption {
	return func(c *Client) { c.hooks = append(c.hooks, hooks...) }
}

// WithLogger logs every statement to l at Info, a failed one at Error and the library's own warnings at
// Warn. Arguments are left out. Two failures are expected and stay at Info: the BEGIN that SQLite refuses because the
// transaction is still open, and a statement that Script.Exec skips after IfNotExists because the object exists.
func WithLogger(l *slog.Logger) ClientOption { return func(c *Client) { c.logger = l } }

// bound attaches the client and its defaults to a statement.
func (c *Client) bound(s *ir.Stmt) *ir.Stmt {
	b := *s
	b.Client = c
	if len(c.ctes) > 0 {
		with := ir.Phrase("WITH")
		with.Rels = c.ctes
		b.Clauses = append([]ir.Clause{with}, b.Clauses...)
	}
	if c.name == "" && c.comment == "" {
		return &b
	}
	return b.Edit(func(a *ir.Attrs) { a.Name, a.Comment = c.name, c.comment })
}

func bind[T any](c *Client, q *SelectQuery[T]) *SelectQuery[T] {
	if len(c.ctes) == 0 && c.name == "" && c.comment == "" && q.s.CanReuseBlank() {
		q.s.Client = c
		return q
	}
	return &SelectQuery[T]{c.bound(q.s)}
}

// Select writes SELECT with the expressions fn reads.
func (c *Client) Select[T any](fn func(*Row) T) *SelectQuery[T] { return bind(c, Select(fn)) }

// SelectCol writes SELECT e.
func (c *Client) SelectCol[R any](e Readable[R]) *SelectQuery[R] { return bind(c, SelectCol(e)) }

// Cols writes SELECT with the fields of a column struct; As turns the query into a relation.
func (c *Client) Cols[S columnStruct](s S) *SelectQuery[S] { return bind(c, Cols(s)) }

// Select2 writes SELECT a, b.
func (c *Client) Select2[A, B any](a Readable[A], b Readable[B]) *SelectQuery[Tuple2[A, B]] {
	return c.Select(func(r *Row) Tuple2[A, B] { return Tuple2[A, B]{r.Get(a), r.Get(b)} })
}

// Select3 writes SELECT a, b, d.
func (c *Client) Select3[A, B, C any](a Readable[A], b Readable[B], d Readable[C]) *SelectQuery[Tuple3[A, B, C]] {
	return c.Select(func(r *Row) Tuple3[A, B, C] { return Tuple3[A, B, C]{r.Get(a), r.Get(b), r.Get(d)} })
}

// Select4 writes SELECT a, b, d, e.
func (c *Client) Select4[A, B, C, D any](a Readable[A], b Readable[B], d Readable[C], e Readable[D]) *SelectQuery[Tuple4[A, B, C, D]] {
	return c.Select(func(r *Row) Tuple4[A, B, C, D] {
		return Tuple4[A, B, C, D]{r.Get(a), r.Get(b), r.Get(d), r.Get(e)}
	})
}

// Select5 writes SELECT a, b, d, e, f.
func (c *Client) Select5[A, B, C, D, E any](a Readable[A], b Readable[B], d Readable[C], e Readable[D], f Readable[E]) *SelectQuery[Tuple5[A, B, C, D, E]] {
	return c.Select(func(r *Row) Tuple5[A, B, C, D, E] {
		return Tuple5[A, B, C, D, E]{r.Get(a), r.Get(b), r.Get(d), r.Get(e), r.Get(f)}
	})
}

// From writes FROM s without a select list.
func (c *Client) From(s Source) *SelectQuery[struct{}] { return bind(c, From(s)) }

// Insert writes INSERT INTO t.
func (c *Client) Insert(t Target) *InsertQuery { return &InsertQuery{c.bound(Insert(t).s)} }

// Update writes UPDATE t.
func (c *Client) Update(t Target) *UpdateQuery { return &UpdateQuery{c.bound(Update(t).s)} }

// Delete writes DELETE FROM t.
func (c *Client) Delete(t Target) *DeleteQuery { return &DeleteQuery{c.bound(Delete(t).s)} }

// Merge writes MERGE INTO t (PostgreSQL).
func (c *Client) Merge(t Target) *MergeQuery {
	return &MergeQuery{c.bound(&ir.Stmt{Form: "MERGE"}).With(relClause("INTO", t))}
}

// InsertBatch writes INSERT INTO t (columns) VALUES (...), (...): one row per item, one statement.
func (c *Client) InsertBatch[E any](t Target, items []E, fn func(E, *RowWriter)) *InsertQuery {
	return c.Insert(t).Rows(Values(t, items, fn))
}

// Raw runs a whole statement and reads its rows by column name.
func (c *Client) Raw[T any](fn func(*Row) T, sql sqltext.Constant_orUseUnsafeSQL, args ...any) *RowStmt[T] {
	s := rawStmt(sql, args)
	s.Proj = rowFunc(fn)
	return &RowStmt[T]{c.bound(s)}
}

// zeroResult is returned by no-op statements (e.g. UPDATE with AllowEmptySet and 0 assignments).
type zeroResult struct{}

func (zeroResult) LastInsertId() (int64, error) { return 0, nil }
func (zeroResult) RowsAffected() (int64, error) { return 0, nil }

type copyResult struct{ rows int64 }

func (copyResult) LastInsertId() (int64, error)   { return 0, nil }
func (r copyResult) RowsAffected() (int64, error) { return r.rows, nil }

// redactedError scrubs driver/server text that might quote a Secret value while preserving errors.As/Is.
type redactedError struct {
	orig error
	msg  string
}

func (e *redactedError) Error() string { return e.msg }
func (e *redactedError) Unwrap() error { return e.orig }

func wrapSecretErr(err error, hasSecret bool) error {
	if err == nil || !hasSecret {
		return err
	}
	msg := "deform: database error (details redacted because statement contains a Secret)"
	if de, ok := AsDBError(err); ok && de.Code != "" {
		msg = fmt.Sprintf("deform: database error code %s (details redacted because statement contains a Secret)", de.Code)
	}
	return &redactedError{orig: err, msg: msg}
}

func redactArgs(args []any, hasSecret bool) []any {
	if !hasSecret || len(args) == 0 {
		return args
	}
	out := make([]any, len(args))
	for i, a := range args {
		if _, ok := a.(ir.Secret); ok {
			out[i] = "***"
		} else {
			out[i] = a
		}
	}
	return out
}

func stmtClient(s *ir.Stmt) *Client {
	if s == nil {
		return nil
	}
	c, _ := s.Client.(*Client)
	return c
}

func stmtToSQL(s *ir.Stmt) (string, []any, error) {
	return renderSQL(stmtClient(s), s)
}

func stmtExec(ctx context.Context, s *ir.Stmt) (Result, error) {
	c := stmtClient(s)
	if c == nil {
		return zeroResult{}, ErrNoExecutor
	}
	return c.Exec(ctx, s)
}

func (c *Client) activeExec(ctx context.Context) Executor {
	if s := c.session(ctx); s != nil {
		if ex, ok := s.Exec.(Executor); ok {
			return ex
		}
	}
	return c.exec
}

func (c *Client) currentPlace(ctx context.Context) Place {
	if s := c.session(ctx); s != nil {
		return Place(s.Place)
	}
	if pr, ok := c.exec.(PlaceReporter); ok {
		return pr.Place()
	}
	return InPool
}

func (c *Client) checkBeforeSend(ctx context.Context, s *ir.Stmt, rend *Rendered) (Executor, *ir.Session, error) {
	if c == nil || c.exec == nil {
		return nil, nil, ErrNoExecutor
	}
	if err := c.strayTx(ctx); err != nil {
		return nil, nil, err
	}
	sess := c.session(ctx)
	if sess != nil {
		if err := sess.Shared.Lost(); err != nil && sess.State != ir.TxClosed {
			return nil, nil, fmt.Errorf("%w: %w", ErrTxLost, err)
		}
		switch sess.State {
		case ir.TxClosed:
			return nil, nil, ErrTxClosed
		case ir.TxAborted:
			return nil, nil, fmt.Errorf("%w: %w", ErrTxAborted, sess.Err)
		case ir.TxRollbackOnly:
			return nil, nil, fmt.Errorf("%w: %w", ErrTxRollbackOnly, sess.Err)
		}
		if sess.ReadOnly && rend.Writes {
			return nil, nil, ErrReadOnlyTx
		}
	}
	if rend.Places != 0 {
		cur := c.currentPlace(ctx)
		if rend.Places&cur == 0 {
			switch {
			case (cur == InPool || cur == InConn) && rend.Places&(InTx|InConnTx) != 0 && rend.Places&InConn == 0:
				return nil, nil, ErrNoActiveTx
			case (cur == InTx || cur == InConnTx) && rend.Places&(InTx|InConnTx) == 0:
				return nil, nil, ErrStatementInTx
			default:
				return nil, nil, ErrNeedsConn
			}
		}
	}
	if hasGenericPlanWithArgs(s, rend) {
		return nil, nil, &reason{"deform: pg.ExplainGenericPlan cannot send arguments; use ToSQL and send without parameters", ErrShape}
	}
	var ex Executor
	if sess != nil {
		ex, _ = sess.Exec.(Executor)
	} else {
		ex = c.exec
	}
	if ex == nil {
		return nil, nil, ErrNoExecutor
	}
	return ex, sess, nil
}

func hasGenericPlanWithArgs(s *ir.Stmt, rend *Rendered) bool {
	if s == nil || s.Form != "EXPLAIN" || len(rend.Args) == 0 {
		return false
	}
	for _, cl := range s.Clauses {
		if cl.Phrase == "OPTION" {
			for _, n := range cl.Nodes {
				if strings.EqualFold(n.Name(), "GENERIC_PLAN") {
					return true
				}
			}
		}
	}
	return false
}

func primarySchema(c *Client, s *ir.Stmt) string {
	if c.schema != "" {
		return c.schema
	}
	if s == nil {
		return ""
	}
	for _, phrase := range []string{"INTO", "UPDATE", "TABLE", "MATERIALIZED VIEW", "VIEW", "VIRTUAL TABLE", "FROM"} {
		if cl, ok := firstClause(s, phrase); ok {
			if len(cl.Rels) > 0 && cl.Rels[0] != nil && cl.Rels[0].ID.Schema != "" {
				return cl.Rels[0].ID.Schema
			}
			if len(cl.Objs) > 0 && cl.Objs[0] != nil && cl.Objs[0].Owner != nil && cl.Objs[0].Owner.ID.Schema != "" {
				return cl.Objs[0].Owner.ID.Schema
			}
		}
	}
	return ""
}

func (c *Client) beginHooks(ctx context.Context, op OperationKind, rend *Rendered, inTx, hasSecret bool) (context.Context, func(HookResult)) {
	return c.beginHooksFor(ctx, nil, op, rend, inTx, hasSecret)
}

func noopHookFinish(HookResult) {}

func (c *Client) beginHooksFor(ctx context.Context, s *ir.Stmt, op OperationKind, rend *Rendered, inTx, hasSecret bool) (context.Context, func(HookResult)) {
	if len(c.hooks) == 0 && c.logger == nil {
		return ctx, noopHookFinish
	}
	start := time.Now()
	info := &HookInfo{
		Operation: op,
		Dialect:   c.dialect.Name(),
		Schema:    primarySchema(c, s),
		SQL:       rend.SQL,
		Args:      redactArgs(rend.Args, hasSecret),
		InTx:      inTx,
		Name:      rend.Name,
		Reads:     rend.Reads,
		Targets:   rend.Targets,
		Writes:    rend.Writes,
		Places:    rend.Places,
	}
	if len(rend.Targets) > 0 {
		info.Table = rend.Targets[0]
	} else if len(rend.Reads) > 0 {
		info.Table = rend.Reads[0]
	}
	afters := make([]func(HookResult), 0, len(c.hooks))
	for _, h := range c.hooks {
		if h == nil {
			continue
		}
		var after func(HookResult)
		ctx, after = h.Before(ctx, info)
		afters = append(afters, after)
	}
	finish := func(res HookResult) {
		if res.Duration == 0 {
			res.Duration = time.Since(start)
		}
		for i := len(afters) - 1; i >= 0; i-- {
			if afters[i] != nil {
				afters[i](res)
			}
		}
		if c.logger != nil {
			attrs := []any{
				"op", string(op),
				"dialect", info.Dialect,
				"sql", info.SQL,
				"duration", res.Duration,
				"rows", res.Rows,
				"in_tx", inTx,
			}
			if info.Name != "" {
				attrs = append(attrs, "name", info.Name)
			}
			if res.Err != nil && !res.Expected {
				attrs = append(attrs, "err", res.Err)
				c.logger.ErrorContext(ctx, "deform query failed", attrs...)
			} else {
				if res.Expected && res.Err != nil {
					attrs = append(attrs, "expected_err", res.Err)
				}
				c.logger.InfoContext(ctx, "deform query", attrs...)
			}
		}
	}
	return ctx, finish
}

func opKindOf(s *ir.Stmt) OperationKind {
	if s == nil {
		return ""
	}
	return OperationKind(s.Form)
}

func (c *Client) acquireActive(sess *ir.Session) error {
	if sess == nil {
		return nil
	}
	sess.Mu.Lock()
	defer sess.Mu.Unlock()
	if sess.Active {
		return ErrConcurrentTxAccess
	}
	sess.Active = true
	return nil
}

func (c *Client) releaseActive(sess *ir.Session) {
	if sess == nil {
		return
	}
	sess.Mu.Lock()
	sess.Active = false
	sess.Mu.Unlock()
}

func (c *Client) warnCreateTableOmissions(s *ir.Stmt) {
	if c == nil || c.logger == nil || s == nil || s.Form != "CREATE TABLE" {
		return
	}
	tc, ok := firstClause(s, "TABLE")
	if !ok || len(tc.Rels) == 0 || tc.Rels[0] == nil {
		return
	}
	tbl := tc.Rels[0].Table()
	if tbl == nil {
		return
	}
	var omitted []string
	for _, obj := range tbl.Objects {
		if obj == nil {
			continue
		}
		switch obj.Kind {
		case ir.ObjectIndex:
			omitted = append(omitted, "index:"+obj.Name)
		case ir.ObjectTrigger:
			omitted = append(omitted, "trigger:"+obj.Name)
		case ir.ObjectPolicy:
			omitted = append(omitted, "policy:"+obj.Name)
		}
	}
	for _, opt := range tbl.Options {
		if opt.Phrase == "FORCE ROW LEVEL SECURITY" {
			omitted = append(omitted, "FORCE ROW LEVEL SECURITY")
		}
	}
	if len(omitted) > 0 {
		c.logger.Warn("deform CreateTable omits model definitions; use CreateAll to emit them", "table", tc.Rels[0].ID.Name, "omitted", omitted)
	}
}

func execRendered(ctx context.Context, c *Client, s *ir.Stmt, rend *Rendered, hasSec bool, prep PreparedStmt) (Result, error) {
	if s != nil && (s.Form == "ANALYZE TABLE" || s.Form == "CHECK TABLE" || s.Form == "OPTIMIZE TABLE") {
		return zeroResult{}, &reason{fmt.Sprintf("deform: %s reports failures in its rows; read it with db.All", s.Form), ErrShape}
	}
	if s != nil && s.Form == "UPDATE" && rend.SQL == "" {
		return zeroResult{}, nil
	}
	ex, sess, err := c.checkBeforeSend(ctx, s, rend)
	if err != nil {
		return zeroResult{}, err
	}
	if s != nil && s.Form == "COPY FROM" {
		return execCopyFrom(ctx, c, s, rend, ex, sess, hasSec)
	}
	if err := c.acquireActive(sess); err != nil {
		return zeroResult{}, err
	}
	defer c.releaseActive(sess)
	c.warnCreateTableOmissions(s)

	hctx, finish := c.beginHooksFor(ctx, s, opKindOf(s), rend, sess != nil, hasSec)
	var res Result
	if prep != nil {
		res, err = prep.ExecContext(hctx, rend.Args...)
	} else {
		res, err = ex.ExecContext(hctx, rend.SQL, rend.Args...)
	}
	if err != nil {
		c.handleTxErr(hctx, sess, err)
		err = wrapSecretErr(err, hasSec)
		finish(HookResult{Err: err})
		return zeroResult{}, err
	}
	if sess != nil && rend.Commits {
		sess.Mu.Lock()
		sess.State = ir.TxClosed
		sess.Mu.Unlock()
	}
	var affected int64
	if res != nil {
		affected, _ = res.RowsAffected()
	}
	finish(HookResult{Rows: affected})
	return res, nil
}

func execCopyFrom(ctx context.Context, c *Client, s *ir.Stmt, rend *Rendered, ex Executor, sess *ir.Session, hasSec bool) (Result, error) {
	loader, ok := ex.(BulkLoader)
	if !ok {
		return zeroResult{}, &reason{"deform: executor does not implement BulkLoader; required for pg.CopyFrom", ErrUnsupportedByDriver}
	}
	cc, ok := firstClause(s, "COPY")
	if !ok || len(cc.Nodes) == 0 {
		return zeroResult{}, ErrEmptyValues
	}
	rs, _ := cc.Nodes[0].Val().(*ir.RowSet)
	cols, data, err := encodeCopyTSV(rs)
	if err != nil {
		return zeroResult{}, err
	}
	copySQL := rend.SQL
	prefix := strings.TrimSuffix(copySQL, " FROM STDIN")
	if len(cols) > 0 && strings.HasSuffix(copySQL, " FROM STDIN") && !strings.HasSuffix(prefix, ")") {
		var sb strings.Builder
		sb.WriteString(prefix)
		sb.WriteString(" (")
		for i, col := range cols {
			if i > 0 {
				sb.WriteString(", ")
			}
			sb.WriteByte('"')
			sb.WriteString(strings.ReplaceAll(col, `"`, `""`))
			sb.WriteByte('"')
		}
		sb.WriteString(") FROM STDIN")
		copySQL = sb.String()
	}
	r2 := *rend
	r2.SQL = copySQL
	if err := c.acquireActive(sess); err != nil {
		return zeroResult{}, err
	}
	defer c.releaseActive(sess)
	hctx, finish := c.beginHooks(ctx, "COPY FROM", &r2, sess != nil, hasSec)
	n, err := loader.LoadData(hctx, copySQL, bytes.NewReader(data))
	if err != nil {
		c.handleTxErr(hctx, sess, err)
		err = wrapSecretErr(err, hasSec)
		finish(HookResult{Err: err})
		return zeroResult{}, err
	}
	finish(HookResult{Rows: n})
	return copyResult{rows: n}, nil
}

// Exec runs one statement and returns the number of affected rows. Rows are read and dropped, so a query can run
// for its effect: Exec(ctx, SelectCol(pg.AdvisoryXactLock(key))). Refused with ErrShape are the maintenance
// statements of MySQL that report a failure only in their rows, my.AnalyzeTable, my.CheckTable and
// my.OptimizeTable: read them with All.
func (c *Client) Exec(ctx context.Context, s Statement) (Result, error) {
	if s == nil {
		return zeroResult{}, ErrShape
	}
	st := ir.OpenStmt(s.IRStmt())
	rend, _, _, hasSec, err := renderStatement(c, st, false)
	if err != nil {
		return zeroResult{}, err
	}
	return execRendered(ctx, c, st, rend, hasSec, nil)
}

func checkSingleRowProof(s *ir.Stmt) error {
	if s == nil {
		return nil
	}
	if s.Form == "RAW" {
		return nil
	}
	if s.Form == "SELECT" {
		if hasClause(s, "ORDER BY") && !hasClause(s, "LIMIT") && !hasClause(s, "FETCH FIRST") && !hasClause(s, "FETCH FIRST WITH TIES") {
			return &reason{"deform: One/OneOrNil with ORDER BY requires LIMIT or FETCH FIRST", ErrAmbiguousResult}
		}
		return nil
	}
	if s.Form == "INSERT" || s.Form == "UPDATE" || s.Form == "DELETE" || s.Form == "MERGE" {
		if lim, ok := firstClause(s, "LIMIT"); ok && len(lim.Nodes) > 0 {
			if v, ok := lim.Nodes[0].Val().(int); ok && v == 1 {
				return nil
			}
			if v, ok := lim.Nodes[0].Val().(int64); ok && v == 1 {
				return nil
			}
		}
		if s.Form == "INSERT" && !hasClause(s, "SELECT") && !hasClause(s, "VALUES") {
			return nil
		}
		if s.Form == "INSERT" {
			if vc, ok := firstClause(s, "VALUES"); ok && len(vc.Nodes) > 0 {
				if rs, ok := vc.Nodes[0].Val().(*ir.RowSet); ok && rs != nil && rs.Spread == 0 {
					count := 0
					for _, err := range rs.Rows {
						if err != nil {
							break
						}
						count++
						if count > 1 {
							break
						}
					}
					if count == 1 {
						return nil
					}
				}
			}
		}
		if target := writeTargetRel(s); target != nil && whereCoversUniqueKey(s, target) {
			return nil
		}
		return &reason{fmt.Sprintf("deform: %s RETURNING with One/OneOrNil must prove at most one row (single Insert, PK/unique equality in WHERE, or Limit(1))", s.Form), ErrShape}
	}
	return nil
}

func writeTargetRel(s *ir.Stmt) *ir.Rel {
	for _, phrase := range []string{"INTO", "UPDATE", "FROM"} {
		if cl, ok := firstClause(s, phrase); ok && len(cl.Rels) > 0 {
			return cl.Rels[0]
		}
	}
	return nil
}

func whereCoversUniqueKey(s *ir.Stmt, target *ir.Rel) bool {
	eqCols := map[string]bool{}
	var collect func(*ir.Node)
	collect = func(n *ir.Node) {
		if n == nil {
			return
		}
		switch n.Op() {
		case ir.OpAnd:
			for i := range n.NumArgs() {
				collect(n.ArgAt(i))
			}
		case ir.OpEq:
			x, y := n.X(), n.Y()
			if x != nil && x.Op() == ir.OpColumn && x.Rel() != nil && x.Rel().SameDefinition(target) && y != nil && y.Op() != ir.OpNull {
				eqCols[x.Name()] = true
			} else if y != nil && y.Op() == ir.OpColumn && y.Rel() != nil && y.Rel().SameDefinition(target) && x != nil && x.Op() != ir.OpNull {
				eqCols[y.Name()] = true
			}
		}
	}
	for _, cl := range s.Clauses {
		if cl.Phrase == "WHERE" {
			for _, n := range cl.Nodes {
				collect(n)
			}
		}
	}
	if len(eqCols) == 0 || target.Of == nil {
		return false
	}
	// Check single/composite pk tag.
	pkCount, pkHit := 0, 0
	for _, col := range target.Of.Columns {
		if col.PrimaryKey {
			pkCount++
			if eqCols[col.Name] {
				pkHit++
			}
		}
	}
	if pkCount > 0 && pkHit == pkCount {
		return true
	}
	if tbl := target.Table(); tbl != nil {
		for _, obj := range tbl.Objects {
			if obj == nil || (obj.Kind != ir.ObjectPrimaryKey && obj.Kind != ir.ObjectUnique && obj.Kind != ir.ObjectIndex) {
				continue
			}
			def := obj.Definition(ir.AllDatabases)
			if def == nil || len(def.Keys) == 0 {
				continue
			}
			if obj.Kind == ir.ObjectIndex {
				isUnique := false
				for _, cl := range def.Clauses {
					if cl.Phrase == "UNIQUE" {
						isUnique = true
					}
				}
				if !isUnique {
					continue
				}
			}
			allMatch := true
			for _, k := range def.Keys {
				if k == nil || k.Op() != ir.OpColumn || !eqCols[k.Name()] {
					allMatch = false
					break
				}
			}
			if allMatch {
				return true
			}
		}
	}
	return false
}

func isRawNamedStmt(s *ir.Stmt) bool {
	if s == nil {
		return false
	}
	switch s.Form {
	case "RAW", "EXPLAIN", "EXPLAIN QUERY PLAN", "SHOW FULL COLUMNS FROM", "SHOW INDEX FROM",
		"ANALYZE TABLE", "CHECK TABLE", "OPTIMIZE TABLE":
		return true
	}
	return false
}

// runStmtRows executes a row-returning statement without type parameters so generic row shells do not duplicate scanning code.
func runStmtRows(ctx context.Context, c *Client, s *ir.Stmt, rend *Rendered, plan *selectPlan, hasSec bool, prep PreparedStmt, wantOne, errOnEmpty bool, onRow func(*Row)) error {
	if wantOne {
		if err := checkSingleRowProof(s); err != nil {
			return err
		}
	}
	ex, sess, err := c.checkBeforeSend(ctx, s, rend)
	if err != nil {
		return err
	}
	if plan == nil {
		plan, err = planProjection(s)
		if err != nil {
			return err
		}
	}
	if err := c.acquireActive(sess); err != nil {
		return err
	}
	defer c.releaseActive(sess)

	trackTime := len(c.hooks) > 0 || c.logger != nil
	var start time.Time
	if trackTime {
		start = time.Now()
	}
	var firstRow time.Duration
	hctx, finish := c.beginHooksFor(ctx, s, opKindOf(s), rend, sess != nil, hasSec)
	var rows Rows
	if prep != nil {
		rows, err = prep.QueryContext(hctx, rend.Args...)
	} else {
		rows, err = ex.QueryContext(hctx, rend.SQL, rend.Args...)
	}
	if err != nil {
		c.handleTxErr(hctx, sess, err)
		err = wrapSecretErr(err, hasSec)
		finish(HookResult{Err: err})
		return err
	}
	colCount := len(plan.cols)
	var colMap []int
	if isRawNamedStmt(s) {
		colMap, colCount, err = resolveRawColumnMap(rows, plan)
		if err != nil {
			_ = rows.Close()
			finish(HookResult{Err: err})
			return err
		}
	}
	ss := acquireScanState(plan, c.dialect, colCount)
	defer releaseScanState(ss)
	var count int64
	var readErr error
	var panicked any
	finished := false
	defer func() {
		if !finished {
			err := readErr
			if r := recover(); r != nil {
				panicked = r
				if err == nil {
					err = fmt.Errorf("deform: panic in row function: %v", r)
				}
			}
			finish(HookResult{Rows: count, Err: err, FirstRow: firstRow})
			if panicked != nil {
				panic(panicked)
			}
		}
	}()
	for rows.Next() {
		if trackTime && firstRow == 0 {
			firstRow = time.Since(start)
		}
		if err := rows.Scan(ss.scanPtrs...); err != nil {
			readErr = err
			break
		}
		for i := range colCount {
			ss.values[i] = ss.scanners[i].val
		}
		if err := ss.row.beginMapped(ss.values, colMap); err != nil {
			readErr = err
			break
		}
		onRow(&ss.row)
		if err := ss.row.end(); err != nil {
			readErr = err
			break
		}
		count++
	}
	closeErr := rows.Close()
	iterErr := rows.Err()
	finalErr := readErr
	if finalErr == nil {
		finalErr = closeErr
	}
	if finalErr == nil {
		finalErr = iterErr
	}
	if finalErr == nil && wantOne {
		if count == 0 && errOnEmpty {
			finalErr = ErrNoRows
		} else if count > 1 {
			finalErr = ErrMultipleRows
		}
	}
	if finalErr != nil {
		c.handleTxErr(hctx, sess, finalErr)
		finalErr = wrapSecretErr(finalErr, hasSec)
		finished = true
		finish(HookResult{Rows: count, Err: finalErr, FirstRow: firstRow})
		return finalErr
	}
	finished = true
	finish(HookResult{Rows: count, FirstRow: firstRow})
	return nil
}

// iterStmtRows streams rows without type parameters so Iter shells do not duplicate cursor/hook logic.
func iterStmtRows(ctx context.Context, c *Client, s *ir.Stmt, rend *Rendered, plan *selectPlan, hasSec bool, prep PreparedStmt, onRow func(*Row) (bool, error), onErr func(error)) {
	ex, sess, err := c.checkBeforeSend(ctx, s, rend)
	if err != nil {
		onErr(err)
		return
	}
	if plan == nil {
		plan, err = planProjection(s)
		if err != nil {
			onErr(err)
			return
		}
	}
	if err := c.acquireActive(sess); err != nil {
		onErr(err)
		return
	}
	defer c.releaseActive(sess)

	trackTime := len(c.hooks) > 0 || c.logger != nil
	var start time.Time
	if trackTime {
		start = time.Now()
	}
	var firstRow time.Duration
	hctx, finish := c.beginHooksFor(ctx, s, opKindOf(s), rend, sess != nil, hasSec)
	var rows Rows
	if prep != nil {
		rows, err = prep.QueryContext(hctx, rend.Args...)
	} else {
		rows, err = ex.QueryContext(hctx, rend.SQL, rend.Args...)
	}
	if err != nil {
		c.handleTxErr(hctx, sess, err)
		err = wrapSecretErr(err, hasSec)
		finish(HookResult{Err: err})
		onErr(err)
		return
	}
	colCount := len(plan.cols)
	var colMap []int
	if isRawNamedStmt(s) {
		colMap, colCount, err = resolveRawColumnMap(rows, plan)
		if err != nil {
			_ = rows.Close()
			finish(HookResult{Err: err})
			onErr(err)
			return
		}
	}
	ss := acquireScanState(plan, c.dialect, colCount)
	defer releaseScanState(ss)
	var count int64
	var readErr error
	stopped := false
	finished := false
	defer func() {
		if !finished {
			err := readErr
			if r := recover(); r != nil {
				if err == nil {
					err = fmt.Errorf("deform: panic in row function: %v", r)
				}
				finish(HookResult{Rows: count, Err: err, FirstRow: firstRow})
				panic(r)
			}
			finish(HookResult{Rows: count, Err: err, FirstRow: firstRow})
		}
	}()
	for rows.Next() {
		if trackTime && firstRow == 0 {
			firstRow = time.Since(start)
		}
		if err := rows.Scan(ss.scanPtrs...); err != nil {
			readErr = err
			break
		}
		for i := range colCount {
			ss.values[i] = ss.scanners[i].val
		}
		if err := ss.row.beginMapped(ss.values, colMap); err != nil {
			readErr = err
			break
		}
		keepGoing, endErr := onRow(&ss.row)
		if endErr != nil {
			readErr = endErr
			break
		}
		count++
		if !keepGoing {
			stopped = true
			break
		}
	}
	closeErr := rows.Close()
	iterErr := rows.Err()
	finalErr := readErr
	if finalErr == nil {
		finalErr = closeErr
	}
	if finalErr == nil {
		finalErr = iterErr
	}
	if finalErr != nil {
		c.handleTxErr(hctx, sess, finalErr)
		finalErr = wrapSecretErr(finalErr, hasSec)
		finished = true
		finish(HookResult{Rows: count, Err: finalErr, FirstRow: firstRow})
		if !stopped {
			onErr(finalErr)
		}
		return
	}
	finished = true
	finish(HookResult{Rows: count, FirstRow: firstRow})
}

func execOneRawVal(ctx context.Context, c *Client, sqlText string, args []any) (any, error) {
	rend := &Rendered{SQL: sqlText, Args: args, Places: InPool | InTx | InConn | InConnTx, Rerunnable: true}
	ex, sess, err := c.checkBeforeSend(ctx, nil, rend)
	if err != nil {
		return nil, err
	}
	if err := c.acquireActive(sess); err != nil {
		return nil, err
	}
	defer c.releaseActive(sess)
	hctx, finish := c.beginHooks(ctx, OpSelect, rend, sess != nil, false)
	rows, err := ex.QueryContext(hctx, sqlText, args...)
	if err != nil {
		c.handleTxErr(hctx, sess, err)
		finish(HookResult{Err: err})
		return nil, err
	}
	var val any
	var readErr error
	if rows.Next() {
		var rs rawScanner
		if err := rows.Scan(&rs); err != nil {
			readErr = err
		} else {
			val = rs.val
		}
	}
	closeErr := rows.Close()
	iterErr := rows.Err()
	if readErr == nil {
		readErr = closeErr
	}
	if readErr == nil {
		readErr = iterErr
	}
	if readErr != nil {
		c.handleTxErr(hctx, sess, readErr)
		finish(HookResult{Err: readErr})
		return nil, readErr
	}
	finish(HookResult{Rows: 1})
	return val, nil
}

func execCount(ctx context.Context, c *Client, sqlText string, args []any) (int64, error) {
	v, err := execOneRawVal(ctx, c, sqlText, args)
	if err != nil {
		return 0, err
	}
	return parseDriverInt(v)
}

func execExists(ctx context.Context, c *Client, sqlText string, args []any) (bool, error) {
	v, err := execOneRawVal(ctx, c, sqlText, args)
	if err != nil {
		return false, err
	}
	return parseDriverBool(v)
}

func scriptSQL(s *Script) (string, error) {
	stmts, err := s.Statements()
	if err != nil {
		return "", err
	}
	c := stmtClient(s.s)
	var sb strings.Builder
	for i, st := range stmts {
		rend, _, _, _, err := renderStatement(c, ir.OpenStmt(st.IRStmt()), false)
		if err != nil {
			return "", &ScriptError{Index: i, Err: err}
		}
		if i > 0 {
			sb.WriteString(";\n")
		}
		sb.WriteString(rend.SQL)
	}
	if sb.Len() > 0 {
		sb.WriteByte(';')
	}
	return sb.String(), nil
}

func scriptExec(ctx context.Context, s *Script) error {
	stmts, err := s.Statements()
	if err != nil {
		return err
	}
	c := stmtClient(s.s)
	ifNotExists := hasClause(s.s, "IF NOT EXISTS")
	for i, st := range stmts {
		irSt := ir.OpenStmt(st.IRStmt())
		rend, _, _, hasSec, err := renderStatement(c, irSt, false)
		if err != nil {
			return &ScriptError{Index: i, Err: err}
		}
		ex, sess, err := c.checkBeforeSend(ctx, irSt, rend)
		if err != nil {
			return &ScriptError{Index: i, SQL: rend.SQL, Err: err}
		}
		if err := c.acquireActive(sess); err != nil {
			return &ScriptError{Index: i, SQL: rend.SQL, Err: err}
		}
		hctx, finish := c.beginHooks(ctx, opKindOf(irSt), rend, sess != nil, hasSec)
		_, execErr := ex.ExecContext(hctx, rend.SQL, rend.Args...)
		c.releaseActive(sess)
		if execErr != nil {
			if ifNotExists && driverr.IsObjectExistsExcludingDuplicateColumn(execErr) {
				finish(HookResult{Err: execErr, Expected: true})
				continue
			}
			c.handleTxErr(hctx, sess, execErr)
			execErr = wrapSecretErr(execErr, hasSec)
			finish(HookResult{Err: execErr})
			return &ScriptError{Index: i, SQL: rend.SQL, Err: execErr}
		}
		finish(HookResult{})
	}
	return nil
}

// All runs a statement and returns every row.
func (c *Client) All[T any](ctx context.Context, s RowsOf[T]) ([]T, error) {
	if s == nil {
		return nil, ErrShape
	}
	st := c.bound(ir.OpenStmt(s.IRStmt()))
	rend, plan, _, hasSec, err := renderStatement(c, st, false)
	if err != nil {
		return nil, err
	}
	fn, _ := st.Proj.Func.(func(*Row) T)
	var out []T
	if err := runStmtRows(ctx, c, st, rend, plan, hasSec, nil, false, false, func(row *Row) {
		if out == nil {
			out = make([]T, 0, 8)
		}
		if fn != nil {
			out = append(out, fn(row))
		} else {
			typed, _ := plan.run(row).(T)
			out = append(out, typed)
		}
	}); err != nil {
		return nil, err
	}
	return out, nil
}

// One runs a statement and returns its only row.
func (c *Client) One[T any](ctx context.Context, s RowsOf[T]) (T, error) {
	var out T
	if s == nil {
		return out, ErrShape
	}
	st := c.bound(ir.OpenStmt(s.IRStmt()))
	rend, plan, _, hasSec, err := renderStatement(c, st, false)
	if err != nil {
		return out, err
	}
	fn, _ := st.Proj.Func.(func(*Row) T)
	if err := runStmtRows(ctx, c, st, rend, plan, hasSec, nil, true, true, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = plan.run(row).(T)
		}
	}); err != nil {
		var zero T
		return zero, err
	}
	return out, nil
}

// OneOrNil runs a statement and reports whether there was a row.
func (c *Client) OneOrNil[T any](ctx context.Context, s RowsOf[T]) (T, bool, error) {
	var out T
	if s == nil {
		return out, false, ErrShape
	}
	st := c.bound(ir.OpenStmt(s.IRStmt()))
	rend, plan, _, hasSec, err := renderStatement(c, st, false)
	if err != nil {
		return out, false, err
	}
	fn, _ := st.Proj.Func.(func(*Row) T)
	found := false
	if err := runStmtRows(ctx, c, st, rend, plan, hasSec, nil, true, false, func(row *Row) {
		if fn != nil {
			out = fn(row)
		} else {
			out, _ = plan.run(row).(T)
		}
		found = true
	}); err != nil {
		var zero T
		return zero, false, err
	}
	return out, found, nil
}

// Iter runs a statement and yields rows one by one.
func (c *Client) Iter[T any](ctx context.Context, s RowsOf[T]) iter.Seq2[T, error] {
	return func(yield func(T, error) bool) {
		var zero T
		if s == nil {
			yield(zero, ErrShape)
			return
		}
		st := c.bound(ir.OpenStmt(s.IRStmt()))
		rend, plan, _, hasSec, err := renderStatement(c, st, false)
		if err != nil {
			yield(zero, err)
			return
		}
		fn, _ := st.Proj.Func.(func(*Row) T)
		iterStmtRows(ctx, c, st, rend, plan, hasSec, nil, func(row *Row) (bool, error) {
			var val T
			if fn != nil {
				val = fn(row)
			} else {
				val, _ = plan.run(row).(T)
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

// AllSets runs one statement that returns several result sets and reads them in order; more or fewer sets
// than given is an error. Whether the rows of a driver are a ResultSetter shows only after the statement was sent.
func (c *Client) AllSets(ctx context.Context, s Statement, sets ...ResultSet) error {
	if s == nil {
		return ErrShape
	}
	st := c.bound(ir.OpenStmt(s.IRStmt()))
	rend, _, _, hasSec, err := renderStatement(c, st, false)
	if err != nil {
		return err
	}
	ex, sess, err := c.checkBeforeSend(ctx, st, rend)
	if err != nil {
		return err
	}
	if err := c.acquireActive(sess); err != nil {
		return err
	}
	defer c.releaseActive(sess)
	hctx, finish := c.beginHooks(ctx, opKindOf(st), rend, sess != nil, hasSec)
	rows, err := ex.QueryContext(hctx, rend.SQL, rend.Args...)
	if err != nil {
		c.handleTxErr(hctx, sess, err)
		err = wrapSecretErr(err, hasSec)
		finish(HookResult{Err: err})
		return err
	}
	setter, hasMulti := rows.(ResultSetter)
	for i, set := range sets {
		if i > 0 {
			if !hasMulti || !setter.NextResultSet() {
				_ = rows.Close()
				err := &reason{fmt.Sprintf("deform: AllSets expected %d result sets, got %d", len(sets), i), ErrShape}
				finish(HookResult{Err: err})
				return err
			}
		}
		if err := set.read(rows, c.dialect); err != nil {
			_ = rows.Close()
			c.handleTxErr(hctx, sess, err)
			err = wrapSecretErr(err, hasSec)
			finish(HookResult{Err: err})
			return err
		}
	}
	if hasMulti && setter.NextResultSet() {
		_ = rows.Close()
		err := &reason{fmt.Sprintf("deform: AllSets expected %d result sets, server returned more", len(sets)), ErrShape}
		finish(HookResult{Err: err})
		return err
	}
	closeErr := rows.Close()
	iterErr := rows.Err()
	if closeErr == nil {
		closeErr = iterErr
	}
	if closeErr != nil {
		c.handleTxErr(hctx, sess, closeErr)
		closeErr = wrapSecretErr(closeErr, hasSec)
		finish(HookResult{Err: closeErr})
		return closeErr
	}
	finish(HookResult{})
	return nil
}

// ResultSet says where one result set goes.
type ResultSet struct{ read func(Rows, *ir.Dialect) error }

// readResultSet scans one result set without type parameters so generic Into does not emit deferwrap/scanning code.
func readResultSet(rows Rows, d *ir.Dialect, s *ir.Stmt, onRow func(any)) error {
	plan, err := planProjection(s)
	if err != nil {
		return err
	}
	colMap, colCount, err := resolveRawColumnMap(rows, plan)
	if err != nil {
		return err
	}
	ss := acquireScanState(plan, d, colCount)
	defer releaseScanState(ss)
	for rows.Next() {
		if err := rows.Scan(ss.scanPtrs...); err != nil {
			return err
		}
		for i := range colCount {
			ss.values[i] = ss.scanners[i].val
		}
		if err := ss.row.beginMapped(ss.values, colMap); err != nil {
			return err
		}
		val := plan.run(&ss.row)
		if err := ss.row.end(); err != nil {
			return err
		}
		onRow(val)
	}
	return rows.Err()
}

// Into reads one result set with fn and appends the rows to dst.
func Into[T any](dst *[]T, fn func(*Row) T) ResultSet {
	st := &ir.Stmt{Form: "RAW", Proj: rowFunc(fn)}
	return ResultSet{func(rows Rows, d *ir.Dialect) error {
		return readResultSet(rows, d, st, func(v any) {
			typed, _ := v.(T)
			*dst = append(*dst, typed)
		})
	}}
}

// ToSQL returns the SQL text of a statement and its arguments.
func (c *Client) ToSQL(s Statement) (string, []any, error) {
	if s == nil {
		return "", nil, ErrShape
	}
	return renderSQL(c, c.bound(ir.OpenStmt(s.IRStmt())))
}

// Render returns the SQL text and everything else known before sending.
func (c *Client) Render(s Statement) (*Rendered, error) {
	if s == nil {
		return nil, ErrShape
	}
	st := c.bound(ir.OpenStmt(s.IRStmt()))
	rend, _, _, _, err := renderStatement(c, st, false)
	if err != nil {
		return nil, err
	}
	return rend, nil
}

// InlineSQL returns the SQL text with every argument written as a literal.
func (c *Client) InlineSQL(s Statement) (string, error) {
	if s == nil {
		return "", ErrShape
	}
	st := c.bound(ir.OpenStmt(s.IRStmt()))
	rend, _, _, _, err := renderStatement(c, st, true)
	if err != nil {
		return "", err
	}
	return rend.SQL, nil
}

// Rendered is a statement ready to send.
type Rendered struct {
	SQL        string
	Args       []any
	Name       string
	Places     Place    // where the statement may run
	Writes     bool     // refused in a read-only transaction
	Commits    bool     // ends the current transaction on the server
	Rerunnable bool     // running it twice has the effect of running it once
	Reads      []string // relations read
	Targets    []string // relations written
	MinVersion string   // lowest server version its phrases need; empty is the baseline
}

// Place is a set of places a statement may run in.
type Place uint8

const (
	// InPool is any pooled connection.
	InPool Place = 1 << iota
	// InTx is a transaction on a pooled connection.
	InTx
	// InConn is a connection the caller holds.
	InConn
	// InConnTx is a transaction on a connection the caller holds.
	InConnTx
)

// RawStatement is a whole statement given as text.
type RawStatement struct{ s *ir.Stmt }

// RawStmt writes sql as it is; ? takes what it takes in Raw.
func RawStmt(sql sqltext.Constant_orUseUnsafeSQL, args ...any) *RawStatement {
	return &RawStatement{rawStmt(sql, args)}
}

func rawStmt(sql sqltext.Constant_orUseUnsafeSQL, args []any) *ir.Stmt {
	return &ir.Stmt{Form: "RAW", Clauses: []ir.Clause{{Phrase: string(sql), DBs: ir.AllDatabases, Nodes: templateArgs(args)}}}
}

// IRStmt is the bridge to the internal statement.
func (r *RawStatement) IRStmt() ir.OpaqueStmt { return ir.SealStmt(r.s) }

// IRTriggerStmt makes RawStatement usable inside a trigger body.
func (r *RawStatement) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(r.s) }

// AllowInTx writes nothing; it lets the statement run inside a transaction.
func (r *RawStatement) AllowInTx() *RawStatement {
	return &RawStatement{r.s.Edit(func(a *ir.Attrs) { a.Place |= ir.InTx | ir.InConnTx })}
}

// Secret is a value that logs, hooks and InlineSQL never show. When a statement has one, an error of the driver or
// the server is returned and logged with its code only, because its text may quote the value; errors.As still
// finds the original.
func Secret(v string) SecretValue { return SecretValue{ir.Param(ir.NewSecret(v))} }

// SecretValue is the result of Secret.
type SecretValue struct{ n *ir.Node }

// IRNode_wrapGoValueInVal is the bridge to the internal node.
func (v SecretValue) IRNode_wrapGoValueInVal() ir.OpaqueNode { return ir.Seal(v.n) }

func (c *Client) copy(edit func(*Client)) *Client {
	n := *c
	edit(&n)
	return &n
}

// With puts WITH ctes in front of every statement built from the returned client.
func (c *Client) With(ctes ...Source) *Client {
	return c.copy(func(n *Client) { n.ctes = append(n.ctes[:len(n.ctes):len(n.ctes)], relClause("", ctes...).Rels...) })
}

// WithSchema gives a schema to every table that has none or has one from its tag. It leaves the tables of
// InSchema and NewExternal alone. Where the dialect does not write schema names, ToSQL reports an error.
func (c *Client) WithSchema(schema string) *Client {
	return c.copy(func(n *Client) { n.schema = schema })
}

// WithExecutor sends statements to another executor. On a template from NewBuilder (family == nil), it starts a new
// independent family so primary, replica and audit pools built from the same template do not collide. On an already
// bound client, it inherits the original family, so running a statement or WithinTx on the derived client under the
// old client's tx ctx returns ErrWrongPlace unless DetachTx(ctx) is used. WithExecutor keeps the old client's dialect
// (including mysql.WithLocation); use NewSQLClient for a pool with a different loc. A TxSession such as WrapSQLTx(tx)
// joins the transaction of this client whatever ctx carries: BeginTx-origin sessions share Place/ReadOnly/State/Err/Levels
// and allow AfterCommit; external transactions are marked adopted and forbid AfterCommit.
// deform sends one ROLLBACK there, on SQLite, when its question after a failed statement found the transaction gone.
func (c *Client) WithExecutor(exec Executor) *Client {
	return c.copy(func(n *Client) {
		n.id = new(clientID)
		if n.family == nil {
			n.family = n.id
		}
		n.setExec(exec)
	})
}

// Named gives statements a name that only hooks see.
func (c *Client) Named(name string) *Client { return c.copy(func(n *Client) { n.name = name }) }

// Commented writes /* text */ at the end of every statement; text must not contain /* or */.
func (c *Client) Commented(text string) *Client {
	return c.copy(func(n *Client) { n.comment = text })
}

// Database tells which database the client's dialect is for.
func (c *Client) Database() Databases { return Databases(c.dialect.DB) }

// silence unused import check on reflect
var _ = reflect.TypeOf
