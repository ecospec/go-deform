package deform

import (
	"fmt"
	"strings"
	"unique"

	"github.com/ecospec/go-deform/internal/ast"
)

type boolNodeWrapper struct{ node ast.Node }

func (boolNodeWrapper) boolNode() {}
func (b boolNodeWrapper) AppendSQL(w *ast.Writer) error {
	return appendNode(w, b.node)
}
func (b boolNodeWrapper) appendOperandSQL(w *ast.Writer) error {
	return appendOperand(w, b.node)
}
func (b boolNodeWrapper) unwrapNode() ast.Node { return b.node }

// ExprFromNode wraps an ast.Node as a typed ScalarExpr[V].
func ExprFromNode[V any](n ast.Node) ScalarExpr[V] {
	return ScalarExpr[V]{node: sanitizeNode(n)}
}

// BoolFromNode wraps an ast.Node as a BoolExpr.
func BoolFromNode(n ast.Node) BoolExpr {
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
func NewAggExpr[V any](name string, args ...ast.Node) AggExpr[V] {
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

// WindowFuncFromNode wraps an ast.Node as a WindowFuncExpr[V] requiring .Over or .OverNamed.
func WindowFuncFromNode[V any](n ast.Node) WindowFuncExpr[V] {
	return WindowFuncExpr[V]{node: sanitizeNode(n)}
}

// OrderFromNode constructs an OrderExpr from an arbitrary ast.Node, direction, and NULL placement.
func OrderFromNode(n ast.Node, dir, nulls string) OrderExpr {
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

// TableSourceFromNode wraps a self-aliased table-valued AST node (such as VALUES,
// UNNEST, ROWS FROM, or JSON_TABLE) as a TableSource with registered table identity.
func TableSourceFromNode(name string, n ast.Node) TableSource {
	err := validateSubIdent(name, "table source name")
	if err == nil && (n == nil || isNilUnknown(n)) {
		err = errNilExpr
	}
	return &nodeTableSource{
		Meta: namedQueryMeta(name),
		node: sanitizeNode(n),
		err:  err,
	}
}

func bindColumnMeta(tableName, colName string) columnMeta {
	err := validateSubIdent(tableName, "table name")
	if err == nil {
		err = validateSubIdent(colName, "column name")
	}
	meta := namedQueryMeta(tableName)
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

// UnwrapExprNode extracts the underlying ast.Node from a typed Expr[V].
func UnwrapExprNode[V any](e Expr[V]) ast.Node {
	return unwrapExprNode(e)
}

// UnwrapBoolNode extracts the underlying ast.Node from a BoolExpr.
func UnwrapBoolNode(b BoolExpr) ast.Node {
	if b == nil || isNilUnknown(b) {
		return errorNode{err: errNilExpr}
	}
	if u, ok := b.(nodeUnwrapper); ok {
		inner := u.unwrapNode()
		if inner == nil {
			return errorNode{err: errNilExpr}
		}
		return inner
	}
	return b
}

// AppendNode writes n to w, guarding against nil AST nodes.
func AppendNode(w *ast.Writer, n ast.Node) error {
	return appendNode(w, n)
}

// AppendOperand writes n as an expression operand, applying parenthesization
// when n implements ast.OperandNode or internal operandNode.
func AppendOperand(w *ast.Writer, n ast.Node) error {
	return appendOperand(w, n)
}

// SanitizeNode normalizes nil, typed-nil, and wrapper AST nodes into safe nodes.
func SanitizeNode(n ast.Node) ast.Node {
	return sanitizeNode(n)
}

// RegisterTableMeta creates a named query Meta with SchemaExplicit set.
func RegisterTableMeta(name string) Meta {
	m := namedQueryMeta(name)
	if err := validateSubIdent(name, "table name"); err != nil {
		m.meta.err = err
	}
	return m
}

// ColMetaName returns the database column name for col when valid and unoverridden.
func ColMetaName(col ColumnRef) (string, bool) {
	m := colMeta(col)
	if m == nil || m.override != nil || m.name == "" {
		return "", false
	}
	return m.name, true
}

// HasAggregateNode reports whether n contains an unwindowed aggregate under dialectName.
func HasAggregateNode(n ast.Node, dialectName string) bool {
	return hasAggregateNode(n, dialectName)
}

// SameOrder reports structural equality for compound ORDER BY rewriting.
func SameOrder(a, b ast.Node) bool {
	return sameOrderNode(a, b)
}
