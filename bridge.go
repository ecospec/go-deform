package deform

import (
	"context"
	"fmt"
	"strings"
	"unique"

	"github.com/ecospec/go-deform/internal/ast"
	"github.com/ecospec/go-deform/internal/pgbridge"
)

func init() {
	pgbridge.Register(pgbridge.Hooks{
		InspectClient:       inspectClientBridge,
		ExecOnClient:        execOnClientBridge,
		ColSQLType:          colSQLTypeBridge,
		AppendNode:          appendNode,
		AppendOperand:       appendOperand,
		SanitizeNode:        sanitizeNode,
		UnwrapNode:          unwrapAnyExprBridge,
		UnwrapBoolNode:      unwrapAnyBoolBridge,
		HasAggregateNode:    hasAggregateNode,
		SameOrder:           sameOrderNode,
		TableSourceFromNode: func(name string, n ast.Node) any { return tableSourceFromNode(name, n) },
	})
}

func inspectClientBridge(client any) (string, string, error) {
	c, ok := client.(*Client)
	if !ok || c == nil {
		return "", "", nil
	}
	if c.err != nil {
		return "", "", c.err
	}
	if c.dialect == nil {
		return "", "", fmt.Errorf("deform: query has no dialect configured")
	}
	return c.dialect.Name(), c.schemaOverride, nil
}

func execOnClientBridge(ctx context.Context, client any, op, table, query string, args []any) (int64, int64, error, error) {
	if ctx == nil {
		return 0, 0, nil, errNilContext
	}
	c, ok := client.(*Client)
	if !ok || c == nil {
		return 0, 0, nil, ErrNoExecutor
	}
	exec, root, inTx, err := c.resolveExec(ctx, accessWrite)
	if err != nil {
		return 0, 0, nil, err
	}
	if err := root.acquire(); err != nil {
		return 0, 0, nil, err
	}
	defer root.release()
	callCtx := ctx
	var after func(HookResult)
	if len(c.hooks) > 0 {
		dialectName := ""
		if c.dialect != nil {
			dialectName = c.dialect.Name()
		}
		info := &HookInfo{
			Operation: OperationKind(op),
			Dialect:   dialectName,
			Schema:    c.schemaOverride,
			Table:     table,
			SQL:       query,
			Args:      args,
			InTx:      inTx,
		}
		callCtx, after = runHooks(ctx, c.hooks, info)
	}
	preCanceled := callCtx != nil && callCtx.Err() != nil
	res, err := exec.ExecContext(callCtx, query, args...)
	if err != nil {
		root.observeExecErr(callCtx, err, preCanceled)
	}
	var rowsAffected, lastID int64
	var lastIDErr error
	if err == nil {
		if res == nil {
			err = fmt.Errorf("deform: executor returned a nil result")
		} else {
			rowsAffected, err = res.RowsAffected()
			if err == nil {
				lastID, lastIDErr = res.LastInsertId()
			}
		}
	}
	if after != nil {
		after(HookResult{Rows: rowsAffected, Err: err})
	}
	return rowsAffected, lastID, lastIDErr, err
}

func colSQLTypeBridge(col any) string {
	if col == nil {
		return ""
	}
	if cr, ok := col.(ColumnRef); ok {
		if m := colMeta(cr); m != nil && m.override == nil {
			return m.sqlType
		}
	}
	if u, ok := col.(nodeUnwrapper); ok {
		if m, ok := u.unwrapNode().(*columnMeta); ok && m != nil && m.override == nil {
			return m.sqlType
		}
	}
	return ""
}

func unwrapAnyExprBridge(v any) ast.Node {
	if v == nil || isNilUnknown(v) {
		return errorNode{err: errNilExpr}
	}
	if u, ok := v.(nodeUnwrapper); ok {
		inner := u.unwrapNode()
		if inner == nil {
			return errorNode{err: errNilExpr}
		}
		if cm, ok := inner.(*columnMeta); ok && cm == nil {
			return errorNode{err: errUninitializedCol}
		}
		return inner
	}
	if n, ok := v.(ast.Node); ok {
		return sanitizeNode(n)
	}
	return errorNode{err: errNilExpr}
}

func unwrapAnyBoolBridge(b any) ast.Node {
	be, ok := b.(BoolExpr)
	if !ok || be == nil || isNilUnknown(be) {
		return errorNode{err: errNilExpr}
	}
	if u, ok := be.(nodeUnwrapper); ok {
		inner := u.unwrapNode()
		if inner == nil {
			return errorNode{err: errNilExpr}
		}
		return inner
	}
	return be
}

type boolNodeWrapper struct{ node ast.Node }

func (boolNodeWrapper) boolNode() {}
func (b boolNodeWrapper) AppendSQL(w *ast.Writer) error {
	return appendNode(w, b.node)
}
func (b boolNodeWrapper) appendOperandSQL(w *ast.Writer) error {
	return appendOperand(w, b.node)
}
func (b boolNodeWrapper) unwrapNode() ast.Node { return b.node }

// ExprFromNode wraps a Node as a typed ScalarExpr[V].
func ExprFromNode[V any](n Node) ScalarExpr[V] {
	return ScalarExpr[V]{node: sanitizeNode(n)}
}

// BoolFromNode wraps a Node as a BoolExpr.
func BoolFromNode(n Node) BoolExpr {
	if n == nil || isNilUnknown(n) {
		return boolNodeWrapper{node: errorNode{err: errNilExpr}}
	}
	if b, ok := n.(BoolExpr); ok {
		return b
	}
	return boolNodeWrapper{node: sanitizeNode(n)}
}

// NewAggExpr constructs a typed AggExpr[V] backed by *aggregateNode so
// .Filter(), .Distinct(), .OrderBy(), .WithinGroup(), .Over(), and .OverNamed()
// work identically for all aggregate functions.
func NewAggExpr[V any](name string, args ...Node) AggExpr[V] {
	if err := validateSubIdent(name, "aggregate name"); err != nil {
		return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: &aggregateNode{name: name, err: err}}}
	}
	if len(args) == 0 {
		return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: &aggregateNode{
			name: name,
			err:  fmt.Errorf("deform: aggregate %s requires at least one argument", name),
		}}}
	}
	cleanArgs := make([]ast.Node, len(args))
	var argErr error
	for i, a := range args {
		if a == nil || isNilUnknown(a) {
			argErr = errNilExpr
			cleanArgs[i] = errorNode{err: errNilExpr}
		} else {
			cleanArgs[i] = sanitizeNode(a)
		}
	}
	return AggExpr[V]{ScalarExpr: ScalarExpr[V]{node: &aggregateNode{
		name: name,
		args: cleanArgs,
		err:  argErr,
	}}}
}

// WindowFuncFromNode wraps a Node as a WindowFuncExpr[V] requiring .Over or .OverNamed.
func WindowFuncFromNode[V any](n Node) WindowFuncExpr[V] {
	return WindowFuncExpr[V]{node: sanitizeNode(n)}
}

// OrderFromNode constructs an OrderExpr from an arbitrary Node, direction, and NULL placement.
func OrderFromNode(n Node, dir, nulls string) OrderExpr {
	normDir := ""
	switch strings.ToUpper(strings.TrimSpace(dir)) {
	case "":
	case "ASC":
		normDir = " ASC"
	case "DESC":
		normDir = " DESC"
	default:
		return OrderExpr{expr: errorNode{err: fmt.Errorf("deform: invalid order direction %q", dir)}}
	}
	normNulls := ""
	switch strings.ToUpper(strings.TrimSpace(nulls)) {
	case "":
	case "NULLS FIRST":
		normNulls = " NULLS FIRST"
	case "NULLS LAST":
		normNulls = " NULLS LAST"
	default:
		return OrderExpr{expr: errorNode{err: fmt.Errorf("deform: invalid nulls ordering %q", nulls)}}
	}
	return OrderExpr{expr: sanitizeNode(n), direction: normDir, nulls: normNulls}
}

type nodeTableSource struct {
	Meta
	node ast.Node
	err  error
}

func (s *nodeTableSource) tableSource() TableSource {
	if s == nil {
		return nil
	}
	return s
}

func (s *nodeTableSource) TableAST() ast.TableIdent {
	if s == nil {
		return ast.TableIdent{}
	}
	return s.Meta.TableAST()
}

func (s *nodeTableSource) TableHandle() unique.Handle[ast.TableIdent] {
	if s == nil {
		return unique.Handle[ast.TableIdent]{}
	}
	return s.Meta.TableHandle()
}

func (s *nodeTableSource) AppendTableSQL(w *ast.Writer) error {
	if s == nil {
		return fmt.Errorf("deform: nil table source")
	}
	if s.err != nil {
		return s.err
	}
	return appendNode(w, s.node)
}

func tableSourceFromNode(name string, n ast.Node) TableSource {
	err := validateSubIdent(name, "table source name")
	if err == nil && (n == nil || isNilUnknown(n)) {
		err = errNilExpr
	}
	return &nodeTableSource{
		Meta: namedQueryMetaShared(name),
		node: sanitizeNode(n),
		err:  err,
	}
}

func bindColumnMeta(tableName, colName string) columnMeta {
	err := validateSubIdent(tableName, "table name")
	if err == nil {
		err = validateSubIdent(colName, "column name")
	}
	meta := namedQueryMetaShared(tableName)
	info := columnMeta{
		ident:          meta.TableAST(),
		handle:         meta.TableHandle(),
		name:           colName,
		quotedDouble:   ast.QuoteIdent('"', colName),
		quotedBacktick: ast.QuoteIdent('`', colName),
	}
	if err != nil {
		info.override = errorNode{err: err}
	}
	return info
}

// BindCol constructs a typed non-null column reference bound to tableName.
func BindCol[V any](tableName, colName string) Col[V] {
	var out Col[V]
	out.setColumn(bindColumnMeta(tableName, colName))
	return out
}

// BindNullCol constructs a typed nullable column reference bound to tableName.
func BindNullCol[V any](tableName, colName string) NullCol[V] {
	var out NullCol[V]
	out.setColumn(bindColumnMeta(tableName, colName))
	return out
}

// ColMetaName returns the database column name for col when valid and unoverridden.
func ColMetaName(col ColumnRef) (string, bool) {
	m := colMeta(col)
	if m == nil || m.override != nil || m.name == "" {
		return "", false
	}
	return m.name, true
}
