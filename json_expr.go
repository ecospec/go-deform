package deform

import (
	"database/sql"
	"reflect"
	"strings"

	"github.com/ecospec/go-deform/internal/ast"
)

var (
	jsonTypePkg = reflect.TypeFor[JSON[struct{}]]().PkgPath()
	sqlNullPkg  = reflect.TypeFor[sql.Null[int]]().PkgPath()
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
// Pointer and sql.Null[T] wrappers are unwrapped to resolve scalar extraction kinds,
// while deform.JSON[T] preserves raw JSON extraction.
func (c JSONCol[T]) Path[V any](path string) ScalarExpr[V] {
	return jsonPath[V](c.meta, path, jsonKindOf[V]())
}

func jsonKindOf[V any]() ast.JSONValueKind {
	var zero V
	switch any(zero).(type) {
	case string, *string, sql.NullString, *sql.NullString, sql.Null[string], *sql.Null[string]:
		return ast.JSONText
	case int, int64, int32, int16, int8, uint, uint64, uint32, uint16, uint8,
		*int, *int64, *int32, *int16, *int8, *uint, *uint64, *uint32, *uint16, *uint8,
		sql.NullInt64, *sql.NullInt64, sql.NullInt32, *sql.NullInt32, sql.NullInt16, *sql.NullInt16, sql.NullByte, *sql.NullByte,
		sql.Null[int64], sql.Null[int], sql.Null[int32], sql.Null[int16], sql.Null[int8],
		sql.Null[uint64], sql.Null[uint], sql.Null[uint32], sql.Null[uint16], sql.Null[uint8],
		*sql.Null[int64], *sql.Null[int]:
		return ast.JSONInt
	case float64, float32, *float64, *float32, sql.NullFloat64, *sql.NullFloat64,
		sql.Null[float64], sql.Null[float32], *sql.Null[float64]:
		return ast.JSONFloat
	case bool, *bool, sql.NullBool, *sql.NullBool, sql.Null[bool], *sql.Null[bool]:
		return ast.JSONBool
	}
	return jsonKindForType(reflect.TypeFor[V]())
}

func jsonKindForType(t reflect.Type) ast.JSONValueKind {
	for t.Kind() == reflect.Pointer {
		t = t.Elem()
	}
	if t.Kind() == reflect.Struct {
		pkg, name := t.PkgPath(), t.Name()
		if pkg == jsonTypePkg && strings.HasPrefix(name, "JSON[") {
			return ast.JSONRaw
		}
		if pkg == sqlNullPkg && strings.HasPrefix(name, "Null[") && t.NumField() >= 1 {
			return jsonKindForType(t.Field(0).Type)
		}
		switch t {
		case reflect.TypeFor[sql.NullString]():
			return ast.JSONText
		case reflect.TypeFor[sql.NullInt64](), reflect.TypeFor[sql.NullInt32](), reflect.TypeFor[sql.NullInt16](), reflect.TypeFor[sql.NullByte]():
			return ast.JSONInt
		case reflect.TypeFor[sql.NullFloat64]():
			return ast.JSONFloat
		case reflect.TypeFor[sql.NullBool]():
			return ast.JSONBool
		}
	}
	switch t.Kind() {
	case reflect.String:
		return ast.JSONText
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64, reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
		return ast.JSONInt
	case reflect.Float32, reflect.Float64:
		return ast.JSONFloat
	case reflect.Bool:
		return ast.JSONBool
	}
	return ast.JSONRaw
}

type jsonPathNode struct {
	col  *columnMeta
	path string
	kind ast.JSONValueKind
}

func (n *jsonPathNode) AppendSQL(w *ast.Writer) error {
	if n == nil || n.col == nil {
		return errUninitializedCol
	}
	return w.Dialect().WriteJSONPath(w, n.col, n.path, n.kind)
}

type jsonContainsNode struct {
	col *columnMeta
	val any
}

func (*jsonContainsNode) boolNode() {}
func (n *jsonContainsNode) AppendSQL(w *ast.Writer) error {
	if n == nil || n.col == nil {
		return errUninitializedCol
	}
	return w.Dialect().WriteJSONContains(w, n.col, n.val)
}

func jsonPath[V any](col *columnMeta, path string, kind ast.JSONValueKind) ScalarExpr[V] {
	return ScalarExpr[V]{node: &jsonPathNode{col: col, path: path, kind: kind}}
}
func (c JSONCol[T]) Contains(value any) BoolExpr {
	return &jsonContainsNode{col: c.meta, val: value}
}
