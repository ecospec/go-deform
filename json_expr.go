package deform

import (
	"reflect"

	"github.com/ecospec/go-deform/internal/ast"
)

func (c JSONCol[T]) PathText(path string) ScalarExpr[string] {
	return jsonPath[string](c.meta, path, ast.JSONText)
}
func (c JSONCol[T]) PathInt(path string) ScalarExpr[int64] {
	return jsonPath[int64](c.meta, path, ast.JSONInt)
}
func (c JSONCol[T]) PathFloat(path string) ScalarExpr[float64] {
	return jsonPath[float64](c.meta, path, ast.JSONFloat)
}
func (c JSONCol[T]) PathBool(path string) ScalarExpr[bool] {
	return jsonPath[bool](c.meta, path, ast.JSONBool)
}

// Path extracts a JSON path as V, using raw JSON for composite value types.
func (c JSONCol[T]) Path[V any](path string) ScalarExpr[V] {
	kind := ast.JSONRaw
	switch reflect.TypeFor[V]().Kind() {
	case reflect.String:
		kind = ast.JSONText
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		kind = ast.JSONInt
	case reflect.Float32, reflect.Float64:
		kind = ast.JSONFloat
	case reflect.Bool:
		kind = ast.JSONBool
	}
	return jsonPath[V](c.meta, path, kind)
}

type jsonPathNode struct {
	col  ast.Node
	path string
	kind ast.JSONValueKind
}

func (n *jsonPathNode) AppendSQL(w *ast.Writer) error {
	return w.Dialect().WriteJSONPath(w, n.col, n.path, n.kind)
}

type jsonContainsNode struct {
	col ast.Node
	val any
}

func (*jsonContainsNode) boolNode() {}
func (n *jsonContainsNode) AppendSQL(w *ast.Writer) error {
	return w.Dialect().WriteJSONContains(w, n.col, n.val)
}

func jsonPath[V any](col ast.Node, path string, kind ast.JSONValueKind) ScalarExpr[V] {
	return ScalarExpr[V]{node: &jsonPathNode{col: col, path: path, kind: kind}}
}
func (c JSONCol[T]) Contains(value any) BoolExpr {
	return &jsonContainsNode{col: c.meta, val: value}
}
