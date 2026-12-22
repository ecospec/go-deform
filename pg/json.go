package pg

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// ---------------------------------------------------------------------------
// Classic PostgreSQL JSON / JSONB Functions
// ---------------------------------------------------------------------------

func ToJSON(val deform.Node) deform.ScalarExpr[RawJSON] {
	return funcExpr[RawJSON]("TO_JSON", sanitizeASTNode(val))
}

func ToJSONB(val deform.Node) deform.ScalarExpr[RawJSON] {
	return funcExpr[RawJSON]("TO_JSONB", sanitizeASTNode(val))
}

func ArrayToJSON(arr deform.Node, prettyBool ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	if len(prettyBool) > 1 {
		return errorExpr[RawJSON](fmt.Errorf("pg: ArrayToJSON accepts at most 1 pretty_bool argument"))
	}
	args := []ast.Node{sanitizeASTNode(arr)}
	if len(prettyBool) == 1 {
		args = append(args, unwrapExpr(prettyBool[0]))
	}
	return funcExpr[RawJSON]("ARRAY_TO_JSON", args...)
}

func RowToJSON(record deform.Node, prettyBool ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	if len(prettyBool) > 1 {
		return errorExpr[RawJSON](fmt.Errorf("pg: RowToJSON accepts at most 1 pretty_bool argument"))
	}
	args := []ast.Node{sanitizeASTNode(record)}
	if len(prettyBool) == 1 {
		args = append(args, unwrapExpr(prettyBool[0]))
	}
	return funcExpr[RawJSON]("ROW_TO_JSON", args...)
}

func JSONBuildArray(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return funcExpr[RawJSON]("JSON_BUILD_ARRAY", args...)
}

func JSONBBuildArray(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return funcExpr[RawJSON]("JSONB_BUILD_ARRAY", args...)
}

func JSONBuildObject(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	if len(args)%2 != 0 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONBuildObject requires an even number of key/value arguments, got %d", len(args)))
	}
	return funcExpr[RawJSON]("JSON_BUILD_OBJECT", args...)
}

func JSONBBuildObject(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	if len(args)%2 != 0 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONBBuildObject requires an even number of key/value arguments, got %d", len(args)))
	}
	return funcExpr[RawJSON]("JSONB_BUILD_OBJECT", args...)
}

// JSONObjectFromArray emits classic PostgreSQL JSON_OBJECT(text[]) or JSON_OBJECT(keys, values).
func JSONObjectFromArray(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	if len(args) < 1 || len(args) > 2 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONObjectFromArray requires 1 or 2 arguments, got %d", len(args)))
	}
	return funcExpr[RawJSON]("JSON_OBJECT", args...)
}

// JSONBObject emits classic PostgreSQL JSONB_OBJECT(text[]) or JSONB_OBJECT(keys, values).
func JSONBObject(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	if len(args) < 1 || len(args) > 2 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONBObject requires 1 or 2 arguments, got %d", len(args)))
	}
	return funcExpr[RawJSON]("JSONB_OBJECT", args...)
}

func JSONArrayLength(doc deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("JSON_ARRAY_LENGTH", sanitizeASTNode(doc))
}

func JSONBArrayLength(doc deform.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("JSONB_ARRAY_LENGTH", sanitizeASTNode(doc))
}

func JSONTypeof(doc deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("JSON_TYPEOF", sanitizeASTNode(doc))
}

func JSONBTypeof(doc deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("JSONB_TYPEOF", sanitizeASTNode(doc))
}

func JSONStripNulls(doc deform.Node, stripInArrays ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	if len(stripInArrays) > 1 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONStripNulls accepts at most 1 strip_in_arrays argument"))
	}
	args := []ast.Node{sanitizeASTNode(doc)}
	if len(stripInArrays) == 1 {
		args = append(args, unwrapExpr(stripInArrays[0]))
	}
	return funcExpr[RawJSON]("JSON_STRIP_NULLS", args...)
}

func JSONBStripNulls(doc deform.Node, stripInArrays ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	if len(stripInArrays) > 1 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONBStripNulls accepts at most 1 strip_in_arrays argument"))
	}
	args := []ast.Node{sanitizeASTNode(doc)}
	if len(stripInArrays) == 1 {
		args = append(args, unwrapExpr(stripInArrays[0]))
	}
	return funcExpr[RawJSON]("JSONB_STRIP_NULLS", args...)
}

func JSONBSet(target, path, newVal deform.Node, createIfMissing ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	if len(createIfMissing) > 1 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONBSet accepts at most 1 create_if_missing argument"))
	}
	args := []ast.Node{sanitizeASTNode(target), sanitizeASTNode(path), sanitizeASTNode(newVal)}
	if len(createIfMissing) == 1 {
		args = append(args, unwrapExpr(createIfMissing[0]))
	}
	return funcExpr[RawJSON]("JSONB_SET", args...)
}

func JSONBSetLax(target, path, newVal deform.Node, opts ...deform.Node) deform.ScalarExpr[RawJSON] {
	if len(opts) > 2 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONBSetLax accepts at most 2 optional arguments"))
	}
	args := []ast.Node{sanitizeASTNode(target), sanitizeASTNode(path), sanitizeASTNode(newVal)}
	args = append(args, opts...)
	return funcExpr[RawJSON]("JSONB_SET_LAX", args...)
}

func JSONBInsert(target, path, newVal deform.Node, insertAfter ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	if len(insertAfter) > 1 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONBInsert accepts at most 1 insert_after argument"))
	}
	args := []ast.Node{sanitizeASTNode(target), sanitizeASTNode(path), sanitizeASTNode(newVal)}
	if len(insertAfter) == 1 {
		args = append(args, unwrapExpr(insertAfter[0]))
	}
	return funcExpr[RawJSON]("JSONB_INSERT", args...)
}

func JSONBPretty(doc deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("JSONB_PRETTY", sanitizeASTNode(doc))
}

func JSONExtractPath(target deform.Node, pathElems ...deform.Expr[string]) deform.ScalarExpr[RawJSON] {
	args := make([]ast.Node, 1+len(pathElems))
	args[0] = sanitizeASTNode(target)
	for i, p := range pathElems {
		args[i+1] = unwrapExpr(p)
	}
	return funcExpr[RawJSON]("JSON_EXTRACT_PATH", args...)
}

func JSONBExtractPath(target deform.Node, pathElems ...deform.Expr[string]) deform.ScalarExpr[RawJSON] {
	args := make([]ast.Node, 1+len(pathElems))
	args[0] = sanitizeASTNode(target)
	for i, p := range pathElems {
		args[i+1] = unwrapExpr(p)
	}
	return funcExpr[RawJSON]("JSONB_EXTRACT_PATH", args...)
}

func JSONExtractPathText(target deform.Node, pathElems ...deform.Expr[string]) deform.ScalarExpr[string] {
	args := make([]ast.Node, 1+len(pathElems))
	args[0] = sanitizeASTNode(target)
	for i, p := range pathElems {
		args[i+1] = unwrapExpr(p)
	}
	return funcExpr[string]("JSON_EXTRACT_PATH_TEXT", args...)
}

func JSONBExtractPathText(target deform.Node, pathElems ...deform.Expr[string]) deform.ScalarExpr[string] {
	args := make([]ast.Node, 1+len(pathElems))
	args[0] = sanitizeASTNode(target)
	for i, p := range pathElems {
		args[i+1] = unwrapExpr(p)
	}
	return funcExpr[string]("JSONB_EXTRACT_PATH_TEXT", args...)
}

func jsonbPathArgs(name string, target, path ast.Node, extra []ast.Node) ([]ast.Node, error) {
	if len(extra) > 2 {
		return nil, fmt.Errorf("pg: %s accepts at most 2 optional arguments (vars, silent)", name)
	}
	args := make([]ast.Node, 2+len(extra))
	args[0] = sanitizeASTNode(target)
	args[1] = sanitizeASTNode(path)
	for i, e := range extra {
		args[i+2] = sanitizeASTNode(e)
	}
	return args, nil
}

func JSONBPathExists(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	args, err := jsonbPathArgs("JSONBPathExists", target, path, extra)
	if err != nil {
		return errorBool(err)
	}
	return funcBool("JSONB_PATH_EXISTS", args...)
}

func JSONBPathMatch(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	args, err := jsonbPathArgs("JSONBPathMatch", target, path, extra)
	if err != nil {
		return errorBool(err)
	}
	return funcBool("JSONB_PATH_MATCH", args...)
}

func JSONBPathQuery(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	args, err := jsonbPathArgs("JSONBPathQuery", target, path, extra)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	return funcExpr[RawJSON]("JSONB_PATH_QUERY", args...)
}

func JSONBPathQueryArray(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	args, err := jsonbPathArgs("JSONBPathQueryArray", target, path, extra)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	return funcExpr[RawJSON]("JSONB_PATH_QUERY_ARRAY", args...)
}

func JSONBPathQueryFirst(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	args, err := jsonbPathArgs("JSONBPathQueryFirst", target, path, extra)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	return funcExpr[RawJSON]("JSONB_PATH_QUERY_FIRST", args...)
}

func JSONBPathExistsTZ(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	args, err := jsonbPathArgs("JSONBPathExistsTZ", target, path, extra)
	if err != nil {
		return errorBool(err)
	}
	return funcBool("JSONB_PATH_EXISTS_TZ", args...)
}

func JSONBPathMatchTZ(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	args, err := jsonbPathArgs("JSONBPathMatchTZ", target, path, extra)
	if err != nil {
		return errorBool(err)
	}
	return funcBool("JSONB_PATH_MATCH_TZ", args...)
}

func JSONBPathQueryTZ(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	args, err := jsonbPathArgs("JSONBPathQueryTZ", target, path, extra)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	return funcExpr[RawJSON]("JSONB_PATH_QUERY_TZ", args...)
}

func JSONBPathQueryArrayTZ(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	args, err := jsonbPathArgs("JSONBPathQueryArrayTZ", target, path, extra)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	return funcExpr[RawJSON]("JSONB_PATH_QUERY_ARRAY_TZ", args...)
}

func JSONBPathQueryFirstTZ(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	args, err := jsonbPathArgs("JSONBPathQueryFirstTZ", target, path, extra)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	return funcExpr[RawJSON]("JSONB_PATH_QUERY_FIRST_TZ", args...)
}

// JSONScalar emits JSON_SCALAR(val) (PostgreSQL 16+).
func JSONScalar(val deform.Node) deform.ScalarExpr[RawJSON] {
	return funcExpr[RawJSON]("JSON_SCALAR", sanitizeASTNode(val))
}

// JSONSerialize emits JSON_SERIALIZE(val [RETURNING pgType]) (PostgreSQL 16+).
func JSONSerialize(val deform.Node, returning ...Type) deform.ScalarExpr[string] {
	if len(returning) > 1 {
		return errorExpr[string](fmt.Errorf("pg: JSONSerialize accepts at most 1 returning type"))
	}
	cv := sanitizeASTNode(val)
	if len(returning) == 0 {
		return funcExpr[string]("JSON_SERIALIZE", cv)
	}
	validType, err := validatePGType(string(returning[0]))
	if err != nil {
		return errorExpr[string](err)
	}
	return deform.ExprFromNode[string](&customASTNode{
		kind:     "json_serialize",
		key:      validType,
		children: []ast.Node{cv},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("JSON_SERIALIZE(")
			if err := appendNode(w, cv); err != nil {
				return err
			}
			w.WriteString(" RETURNING ")
			w.WriteString(validType)
			w.WriteByte(')')
			return nil
		},
	})
}

// Set-returning JSON/JSONB functions

func JSONEach(doc deform.Node) deform.Node {
	return funcNode("JSON_EACH", sanitizeASTNode(doc))
}

func JSONBEach(doc deform.Node) deform.Node {
	return funcNode("JSONB_EACH", sanitizeASTNode(doc))
}

func JSONEachText(doc deform.Node) deform.Node {
	return funcNode("JSON_EACH_TEXT", sanitizeASTNode(doc))
}

func JSONBEachText(doc deform.Node) deform.Node {
	return funcNode("JSONB_EACH_TEXT", sanitizeASTNode(doc))
}

func JSONObjectKeys(doc deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("JSON_OBJECT_KEYS", sanitizeASTNode(doc))
}

func JSONBObjectKeys(doc deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("JSONB_OBJECT_KEYS", sanitizeASTNode(doc))
}

func JSONArrayElements(doc deform.Node) deform.ScalarExpr[RawJSON] {
	return funcExpr[RawJSON]("JSON_ARRAY_ELEMENTS", sanitizeASTNode(doc))
}

func JSONBArrayElements(doc deform.Node) deform.ScalarExpr[RawJSON] {
	return funcExpr[RawJSON]("JSONB_ARRAY_ELEMENTS", sanitizeASTNode(doc))
}

func JSONArrayElementsText(doc deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("JSON_ARRAY_ELEMENTS_TEXT", sanitizeASTNode(doc))
}

func JSONBArrayElementsText(doc deform.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("JSONB_ARRAY_ELEMENTS_TEXT", sanitizeASTNode(doc))
}

func JSONPopulateRecord(base, doc deform.Node) deform.Node {
	return funcNode("JSON_POPULATE_RECORD", sanitizeASTNode(base), sanitizeASTNode(doc))
}

func JSONBPopulateRecord(base, doc deform.Node) deform.Node {
	return funcNode("JSONB_POPULATE_RECORD", sanitizeASTNode(base), sanitizeASTNode(doc))
}

func JSONToRecord(doc deform.Node) deform.Node {
	return funcNode("JSON_TO_RECORD", sanitizeASTNode(doc))
}

func JSONBToRecord(doc deform.Node) deform.Node {
	return funcNode("JSONB_TO_RECORD", sanitizeASTNode(doc))
}

// ---------------------------------------------------------------------------
// JSON / JSONB Operators & IS [NOT] JSON
// ---------------------------------------------------------------------------

func JSONGet(lhs deform.Node, key string) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("->", lhs, valNode(key))
}

func JSONGetExpr(lhs deform.Node, key deform.Expr[string]) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("->", lhs, unwrapExpr(key))
}

func JSONGetText(lhs deform.Node, key string) deform.ScalarExpr[string] {
	return opExpr[string]("->>", lhs, valNode(key))
}

func JSONGetTextExpr(lhs deform.Node, key deform.Expr[string]) deform.ScalarExpr[string] {
	return opExpr[string]("->>", lhs, unwrapExpr(key))
}

func JSONGetIndex(lhs deform.Node, idx int) deform.ScalarExpr[RawJSON] {
	if int64(idx) < math.MinInt32 || int64(idx) > math.MaxInt32 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONGetIndex index %d out of int32 range", idx))
	}
	return opExpr[RawJSON]("->", lhs, unwrapExpr(TypedVal(int32(idx), TypeInt)))
}

func JSONGetIndexExpr(lhs, idx deform.Node) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("->", lhs, idx)
}

func JSONGetIndexText(lhs deform.Node, idx int) deform.ScalarExpr[string] {
	if int64(idx) < math.MinInt32 || int64(idx) > math.MaxInt32 {
		return errorExpr[string](fmt.Errorf("pg: JSONGetIndexText index %d out of int32 range", idx))
	}
	return opExpr[string]("->>", lhs, unwrapExpr(TypedVal(int32(idx), TypeInt)))
}

func JSONGetIndexTextExpr(lhs, idx deform.Node) deform.ScalarExpr[string] {
	return opExpr[string]("->>", lhs, idx)
}

func JSONPath(lhs deform.Node, path []string) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("#>", lhs, valNode(Array[string](slices.Clone(path))))
}

func JSONPathExpr(lhs, path deform.Node) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("#>", lhs, path)
}

func JSONPathText(lhs deform.Node, path []string) deform.ScalarExpr[string] {
	return opExpr[string]("#>>", lhs, valNode(Array[string](slices.Clone(path))))
}

func JSONPathTextExpr(lhs, path deform.Node) deform.ScalarExpr[string] {
	return opExpr[string]("#>>", lhs, path)
}

func JSONContains(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("@>", lhs, rhs)
}

func JSONContainedBy(lhs, rhs deform.Node) deform.BoolExpr {
	return boolOpExpr("<@", lhs, rhs)
}

func JSONHasKey(lhs deform.Node, key string) deform.BoolExpr {
	return boolOpExpr("?", lhs, valNode(key))
}

func JSONHasKeyExpr(lhs deform.Node, key deform.Expr[string]) deform.BoolExpr {
	return boolOpExpr("?", lhs, unwrapExpr(key))
}

func JSONHasAnyKey(lhs deform.Node, keys []string) deform.BoolExpr {
	return boolOpExpr("?|", lhs, valNode(Array[string](slices.Clone(keys))))
}

func JSONHasAnyKeyExpr(lhs, keys deform.Node) deform.BoolExpr {
	return boolOpExpr("?|", lhs, keys)
}

func JSONHasAllKeys(lhs deform.Node, keys []string) deform.BoolExpr {
	return boolOpExpr("?&", lhs, valNode(Array[string](slices.Clone(keys))))
}

func JSONHasAllKeysExpr(lhs, keys deform.Node) deform.BoolExpr {
	return boolOpExpr("?&", lhs, keys)
}

func JSONConcat(lhs, rhs deform.Node) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("||", lhs, rhs)
}

func JSONDeleteKey(lhs deform.Node, key string) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("-", lhs, valNode(key))
}

func JSONDeleteKeyExpr(lhs deform.Node, key deform.Expr[string]) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("-", lhs, unwrapExpr(key))
}

func JSONDeleteIndex(lhs deform.Node, idx int) deform.ScalarExpr[RawJSON] {
	if int64(idx) < math.MinInt32 || int64(idx) > math.MaxInt32 {
		return errorExpr[RawJSON](fmt.Errorf("pg: JSONDeleteIndex index %d out of int32 range", idx))
	}
	return opExpr[RawJSON]("-", lhs, unwrapExpr(TypedVal(int32(idx), TypeInt)))
}

func JSONDeleteIndexExpr(lhs, idx deform.Node) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("-", lhs, idx)
}

func JSONDeleteKeys(lhs deform.Node, keys []string) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("-", lhs, valNode(Array[string](slices.Clone(keys))))
}

func JSONDeleteKeysExpr(lhs, keys deform.Node) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("-", lhs, keys)
}

func JSONDeletePath(lhs deform.Node, path []string) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("#-", lhs, valNode(Array[string](slices.Clone(path))))
}

func JSONDeletePathExpr(lhs, path deform.Node) deform.ScalarExpr[RawJSON] {
	return opExpr[RawJSON]("#-", lhs, path)
}

func JSONPathExistsOp(lhs deform.Node, jsonpath string) deform.BoolExpr {
	if strings.IndexByte(jsonpath, 0) >= 0 {
		return errorBool(fmt.Errorf("pg: jsonpath contains NUL byte"))
	}
	return boolOpExpr("@?", lhs, unwrapExpr(TypedVal(jsonpath, TypeJSONPath)))
}

func JSONPathExistsOpExpr(lhs, jsonpath deform.Node) deform.BoolExpr {
	return boolOpExpr("@?", lhs, jsonpath)
}

func JSONPathMatchOp(lhs deform.Node, jsonpath string) deform.BoolExpr {
	if strings.IndexByte(jsonpath, 0) >= 0 {
		return errorBool(fmt.Errorf("pg: jsonpath contains NUL byte"))
	}
	return boolOpExpr("@@", lhs, unwrapExpr(TypedVal(jsonpath, TypeJSONPath)))
}

func JSONPathMatchOpExpr(lhs, jsonpath deform.Node) deform.BoolExpr {
	return boolOpExpr("@@", lhs, jsonpath)
}

// IsJSONOption configures an IS [NOT] JSON predicate.
type IsJSONOption func(*isJSONConfig)

type isJSONConfig struct {
	not    bool
	kind   string
	unique string
	err    error
}

func IsJSONNot() IsJSONOption {
	return func(c *isJSONConfig) { c.not = true }
}

func setIsJSONKind(kind string) IsJSONOption {
	return func(c *isJSONConfig) {
		if c.kind != "" && c.kind != kind {
			c.err = fmt.Errorf("pg: conflicting IS JSON item types %q and %q", c.kind, kind)
			return
		}
		c.kind = kind
	}
}

func IsJSONValue() IsJSONOption  { return setIsJSONKind("VALUE") }
func IsJSONArray() IsJSONOption  { return setIsJSONKind("ARRAY") }
func IsJSONObject() IsJSONOption { return setIsJSONKind("OBJECT") }
func IsJSONScalar() IsJSONOption { return setIsJSONKind("SCALAR") }

func IsJSONWithUniqueKeys() IsJSONOption {
	return func(c *isJSONConfig) {
		if c.unique == "WITHOUT UNIQUE KEYS" {
			c.err = fmt.Errorf("pg: conflicting WITH/WITHOUT UNIQUE KEYS in IS JSON")
			return
		}
		c.unique = "WITH UNIQUE KEYS"
	}
}

func IsJSONWithoutUniqueKeys() IsJSONOption {
	return func(c *isJSONConfig) {
		if c.unique == "WITH UNIQUE KEYS" {
			c.err = fmt.Errorf("pg: conflicting WITH/WITHOUT UNIQUE KEYS in IS JSON")
			return
		}
		c.unique = "WITHOUT UNIQUE KEYS"
	}
}

// IsJSON emits PostgreSQL 16+ expr IS [NOT] JSON [VALUE|ARRAY|OBJECT|SCALAR] [WITH|WITHOUT UNIQUE KEYS].
func IsJSON(expr deform.Node, opts ...IsJSONOption) deform.BoolExpr {
	var cfg isJSONConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.err != nil {
		return errorBool(cfg.err)
	}
	ce := sanitizeASTNode(expr)
	return deform.BoolFromNode(&customASTNode{
		kind:         "is_json",
		key:          [3]any{cfg.not, cfg.kind, cfg.unique},
		children:     []ast.Node{ce},
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := appendOperand(w, ce); err != nil {
				return err
			}
			if cfg.not {
				w.WriteString(" IS NOT JSON")
			} else {
				w.WriteString(" IS JSON")
			}
			if cfg.kind != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.kind)
			}
			if cfg.unique != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.unique)
			}
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// PostgreSQL 17 SQL/JSON Constructors & Query Functions
// ---------------------------------------------------------------------------

type sqlJSONPassing struct {
	name string
	val  ast.Node
}

type sqlJSONOnBehavior struct {
	mode string
	def  ast.Node
}

type sqlJSONConfig struct {
	passing   []sqlJSONPassing
	returning string
	wrapper   string
	quotes    string
	onNull    string
	unique    string
	onEmpty   *sqlJSONOnBehavior
	onError   *sqlJSONOnBehavior
	pathAlias string
	err       error
}

// SQLJSONOption configures PG17 SQL/JSON constructors and query functions.
type SQLJSONOption func(*sqlJSONConfig)

// JSONPassing binds a PASSING parameter safely via $N (or expression) with validated AS "name".
func JSONPassing(name string, val any) SQLJSONOption {
	return func(c *sqlJSONConfig) {
		if err := validatePGIdent(name); err != nil {
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid SQL/JSON PASSING name: %w", err)
			}
			return
		}
		var node ast.Node
		if n, ok := val.(ast.Node); ok {
			node = sanitizeASTNode(n)
		} else {
			node = valNode(val)
		}
		c.passing = append(c.passing, sqlJSONPassing{name: name, val: node})
	}
}

// JSONReturning sets RETURNING <pgType> on SQL/JSON functions/constructors.
func JSONReturning(pgType Type) SQLJSONOption {
	return func(c *sqlJSONConfig) {
		valid, err := validatePGType(string(pgType))
		if err != nil {
			if c.err == nil {
				c.err = err
			}
			return
		}
		c.returning = valid
	}
}

func JSONNullOnNull() SQLJSONOption {
	return func(c *sqlJSONConfig) {
		if c.onNull != "" && c.onNull != "NULL ON NULL" {
			if c.err == nil {
				c.err = fmt.Errorf("pg: conflicting NULL ON NULL / ABSENT ON NULL")
			}
			return
		}
		c.onNull = "NULL ON NULL"
	}
}

func JSONAbsentOnNull() SQLJSONOption {
	return func(c *sqlJSONConfig) {
		if c.onNull != "" && c.onNull != "ABSENT ON NULL" {
			if c.err == nil {
				c.err = fmt.Errorf("pg: conflicting NULL ON NULL / ABSENT ON NULL")
			}
			return
		}
		c.onNull = "ABSENT ON NULL"
	}
}

func JSONWithUniqueKeys() SQLJSONOption {
	return func(c *sqlJSONConfig) {
		if c.unique != "" && c.unique != "WITH UNIQUE KEYS" {
			if c.err == nil {
				c.err = fmt.Errorf("pg: conflicting WITH/WITHOUT UNIQUE KEYS")
			}
			return
		}
		c.unique = "WITH UNIQUE KEYS"
	}
}

func JSONWithoutUniqueKeys() SQLJSONOption {
	return func(c *sqlJSONConfig) {
		if c.unique != "" && c.unique != "WITHOUT UNIQUE KEYS" {
			if c.err == nil {
				c.err = fmt.Errorf("pg: conflicting WITH/WITHOUT UNIQUE KEYS")
			}
			return
		}
		c.unique = "WITHOUT UNIQUE KEYS"
	}
}

var validSQLJSONWrappers = map[string]string{
	"WITHOUT":                          "WITHOUT WRAPPER",
	"WITHOUT WRAPPER":                  "WITHOUT WRAPPER",
	"WITHOUT ARRAY":                    "WITHOUT ARRAY WRAPPER",
	"WITHOUT ARRAY WRAPPER":            "WITHOUT ARRAY WRAPPER",
	"WITH":                             "WITH WRAPPER",
	"WITH WRAPPER":                     "WITH WRAPPER",
	"WITH ARRAY":                       "WITH ARRAY WRAPPER",
	"WITH ARRAY WRAPPER":               "WITH ARRAY WRAPPER",
	"WITH CONDITIONAL":                 "WITH CONDITIONAL WRAPPER",
	"WITH CONDITIONAL WRAPPER":         "WITH CONDITIONAL WRAPPER",
	"WITH CONDITIONAL ARRAY":           "WITH CONDITIONAL ARRAY WRAPPER",
	"WITH CONDITIONAL ARRAY WRAPPER":   "WITH CONDITIONAL ARRAY WRAPPER",
	"WITH UNCONDITIONAL":               "WITH UNCONDITIONAL WRAPPER",
	"WITH UNCONDITIONAL WRAPPER":       "WITH UNCONDITIONAL WRAPPER",
	"WITH UNCONDITIONAL ARRAY":         "WITH UNCONDITIONAL ARRAY WRAPPER",
	"WITH UNCONDITIONAL ARRAY WRAPPER": "WITH UNCONDITIONAL ARRAY WRAPPER",
}

// JSONWrapper sets the WRAPPER clause on JSON_QUERY or JSON_TABLE columns.
func JSONWrapper(wrapper string) SQLJSONOption {
	return func(c *sqlJSONConfig) {
		norm := strings.Join(strings.Fields(strings.ToUpper(wrapper)), " ")
		canon, ok := validSQLJSONWrappers[norm]
		if !ok {
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid SQL/JSON WRAPPER clause %q", wrapper)
			}
			return
		}
		c.wrapper = canon
	}
}

var validSQLJSONQuotes = map[string]string{
	"KEEP":                         "KEEP QUOTES",
	"KEEP QUOTES":                  "KEEP QUOTES",
	"KEEP QUOTES ON SCALAR":        "KEEP QUOTES ON SCALAR STRING",
	"KEEP QUOTES ON SCALAR STRING": "KEEP QUOTES ON SCALAR STRING",
	"OMIT":                         "OMIT QUOTES",
	"OMIT QUOTES":                  "OMIT QUOTES",
	"OMIT QUOTES ON SCALAR":        "OMIT QUOTES ON SCALAR STRING",
	"OMIT QUOTES ON SCALAR STRING": "OMIT QUOTES ON SCALAR STRING",
}

// JSONQuotes sets KEEP/OMIT QUOTES [ON SCALAR STRING] on JSON_QUERY or JSON_TABLE columns.
func JSONQuotes(quotes string) SQLJSONOption {
	return func(c *sqlJSONConfig) {
		norm := strings.Join(strings.Fields(strings.ToUpper(quotes)), " ")
		canon, ok := validSQLJSONQuotes[norm]
		if !ok {
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid SQL/JSON QUOTES clause %q", quotes)
			}
			return
		}
		c.quotes = canon
	}
}

func parseOnBehavior(clause, behavior string, def []any) (*sqlJSONOnBehavior, error) {
	norm := strings.Join(strings.Fields(strings.ToUpper(behavior)), " ")
	switch norm {
	case "ERROR", "NULL", "EMPTY", "EMPTY ARRAY", "EMPTY OBJECT", "TRUE", "FALSE", "UNKNOWN":
		if len(def) > 0 {
			return nil, fmt.Errorf("pg: %s %s does not accept a default expression", clause, norm)
		}
		return &sqlJSONOnBehavior{mode: norm}, nil
	case "DEFAULT":
		if len(def) != 1 {
			return nil, fmt.Errorf("pg: %s DEFAULT requires exactly 1 default expression", clause)
		}
		var node ast.Node
		if n, ok := def[0].(ast.Node); ok {
			node = sanitizeASTNode(n)
		} else {
			var err error
			node, err = sqlJSONDefaultLiteralNode(def[0])
			if err != nil {
				return nil, fmt.Errorf("pg: %s DEFAULT: %w", clause, err)
			}
		}
		return &sqlJSONOnBehavior{mode: "DEFAULT", def: node}, nil
	default:
		return nil, fmt.Errorf("pg: invalid %s behavior %q", clause, behavior)
	}
}

// JSONOnEmpty sets ON EMPTY behavior (ERROR, NULL, EMPTY, EMPTY ARRAY, EMPTY OBJECT, or DEFAULT val).
func JSONOnEmpty(behavior string, def ...any) SQLJSONOption {
	return func(c *sqlJSONConfig) {
		b, err := parseOnBehavior("ON EMPTY", behavior, def)
		if err != nil {
			if c.err == nil {
				c.err = err
			}
			return
		}
		c.onEmpty = b
	}
}

// JSONOnError sets ON ERROR behavior (TRUE/FALSE/UNKNOWN/ERROR/NULL/EMPTY/EMPTY ARRAY/EMPTY OBJECT/DEFAULT val).
func JSONOnError(behavior string, def ...any) SQLJSONOption {
	return func(c *sqlJSONConfig) {
		b, err := parseOnBehavior("ON ERROR", behavior, def)
		if err != nil {
			if c.err == nil {
				c.err = err
			}
			return
		}
		c.onError = b
	}
}

func sqlJSONDefaultLiteralNode(v any) (ast.Node, error) {
	var lit string
	switch x := v.(type) {
	case nil:
		lit = "NULL"
	case bool:
		if x {
			lit = "TRUE"
		} else {
			lit = "FALSE"
		}
	case int:
		lit = strconv.FormatInt(int64(x), 10)
	case int8:
		lit = strconv.FormatInt(int64(x), 10)
	case int16:
		lit = strconv.FormatInt(int64(x), 10)
	case int32:
		lit = strconv.FormatInt(int64(x), 10)
	case int64:
		lit = strconv.FormatInt(x, 10)
	case uint:
		lit = strconv.FormatUint(uint64(x), 10)
	case uint8:
		lit = strconv.FormatUint(uint64(x), 10)
	case uint16:
		lit = strconv.FormatUint(uint64(x), 10)
	case uint32:
		lit = strconv.FormatUint(uint64(x), 10)
	case uint64:
		lit = strconv.FormatUint(x, 10)
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			return nil, fmt.Errorf("non-finite float %v cannot be used as SQL literal", x)
		}
		lit = strconv.FormatFloat(f, 'g', -1, 32)
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("non-finite float %v cannot be used as SQL literal", x)
		}
		lit = strconv.FormatFloat(x, 'g', -1, 64)
	case string:
		if strings.IndexByte(x, 0) >= 0 {
			return nil, fmt.Errorf("string literal contains NUL byte")
		}
		return &customASTNode{
			kind: "sql_json_default_lit",
			key:  x,
			appendFn: func(w *ast.Writer) error {
				return ast.WriteSingleQuotedLiteral(w, x)
			},
		}, nil
	default:
		return nil, fmt.Errorf("unsupported DEFAULT literal type %T", v)
	}
	return &customASTNode{
		kind: "sql_json_default_lit",
		key:  v,
		appendFn: func(w *ast.Writer) error {
			w.WriteString(lit)
			return nil
		},
	}, nil
}

// JSONPair represents a key-value entry in PG17 JSON_OBJECT(...).
type JSONPair struct {
	Key deform.Node
	Val deform.Node
}

// JSONKV constructs a key/value pair for PG17 JSONObject(...).
func JSONKV(key, val deform.Node) JSONPair {
	return JSONPair{Key: sanitizeASTNode(key), Val: sanitizeASTNode(val)}
}

func validateOnMode(clause, mode string, allowed ...string) error {
	for _, a := range allowed {
		if mode == a {
			return nil
		}
	}
	return fmt.Errorf("pg: %s mode %q is not valid in this SQL/JSON construct", clause, mode)
}

func writeSQLJSONPassing(w *ast.Writer, passing []sqlJSONPassing) error {
	if len(passing) == 0 {
		return nil
	}
	w.WriteString(" PASSING ")
	for i, p := range passing {
		if i > 0 {
			w.WriteString(", ")
		}
		if err := appendNode(w, p.val); err != nil {
			return err
		}
		w.WriteString(" AS ")
		w.Dialect().WriteIdent(w, p.name)
	}
	return nil
}

func writeSQLJSONBehavior(w *ast.Writer, suffix string, b *sqlJSONOnBehavior) error {
	if b == nil {
		return nil
	}
	w.WriteByte(' ')
	w.WriteString(b.mode)
	if b.mode == "DEFAULT" {
		w.WriteByte(' ')
		if err := appendNode(w, b.def); err != nil {
			return err
		}
	}
	w.WriteByte(' ')
	w.WriteString(suffix)
	return nil
}

func applySQLJSONOptions(opts []SQLJSONOption) (sqlJSONConfig, error) {
	var cfg sqlJSONConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	return cfg, cfg.err
}

// JSONConstructor emits PostgreSQL 17 SQL/JSON JSON(expr [WITH|WITHOUT UNIQUE KEYS]).
func JSONConstructor(expr deform.Node, opts ...SQLJSONOption) deform.ScalarExpr[RawJSON] {
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	if len(cfg.passing) > 0 || cfg.returning != "" || cfg.wrapper != "" || cfg.quotes != "" || cfg.onNull != "" || cfg.onEmpty != nil || cfg.onError != nil {
		return errorExpr[RawJSON](fmt.Errorf("pg: unsupported option for JSON() constructor"))
	}
	ce := sanitizeASTNode(expr)
	return deform.ExprFromNode[RawJSON](&customASTNode{
		kind:     "sqljson_ctor",
		key:      cfg.unique,
		children: []ast.Node{ce},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("JSON(")
			if err := appendNode(w, ce); err != nil {
				return err
			}
			if cfg.unique != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.unique)
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// JSONArray emits PostgreSQL 17 SQL/JSON JSON_ARRAY([items...] [NULL|ABSENT ON NULL] [RETURNING type]).
// Each arg may be a deform.Node expression or a SQLJSONOption (JSONNullOnNull, JSONAbsentOnNull, JSONReturning).
func JSONArray(args ...any) deform.ScalarExpr[RawJSON] {
	var items []ast.Node
	var opts []SQLJSONOption
	for i, a := range args {
		switch v := a.(type) {
		case SQLJSONOption:
			if v != nil {
				opts = append(opts, v)
			}
		case ast.Node:
			items = append(items, sanitizeASTNode(v))
		default:
			return errorExpr[RawJSON](fmt.Errorf("pg: JSONArray arg %d has unsupported type %T", i, a))
		}
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	if len(cfg.passing) > 0 || cfg.wrapper != "" || cfg.quotes != "" || cfg.unique != "" || cfg.onEmpty != nil || cfg.onError != nil {
		return errorExpr[RawJSON](fmt.Errorf("pg: unsupported option for JSON_ARRAY()"))
	}
	return deform.ExprFromNode[RawJSON](&customASTNode{
		kind:     "sqljson_array",
		key:      [2]string{cfg.onNull, cfg.returning},
		children: items,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("JSON_ARRAY(")
			for i, item := range items {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := appendNode(w, item); err != nil {
					return err
				}
			}
			if cfg.onNull != "" {
				if len(items) > 0 {
					w.WriteByte(' ')
				}
				w.WriteString(cfg.onNull)
			}
			if cfg.returning != "" {
				if len(items) > 0 || cfg.onNull != "" {
					w.WriteByte(' ')
				}
				w.WriteString("RETURNING ")
				w.WriteString(cfg.returning)
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// JSONObject emits PostgreSQL 17 SQL/JSON JSON_OBJECT([JSONKV(k, v)...] [NULL|ABSENT ON NULL] [WITH|WITHOUT UNIQUE KEYS] [RETURNING type]).
func JSONObject(args ...any) deform.ScalarExpr[RawJSON] {
	var pairs []JSONPair
	var opts []SQLJSONOption
	var children []ast.Node
	for i, a := range args {
		switch v := a.(type) {
		case JSONPair:
			pairs = append(pairs, v)
			children = append(children, v.Key, v.Val)
		case SQLJSONOption:
			if v != nil {
				opts = append(opts, v)
			}
		default:
			return errorExpr[RawJSON](fmt.Errorf("pg: JSONObject arg %d has unsupported type %T (expected JSONPair or SQLJSONOption)", i, a))
		}
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return errorExpr[RawJSON](err)
	}
	if len(cfg.passing) > 0 || cfg.wrapper != "" || cfg.quotes != "" || cfg.onEmpty != nil || cfg.onError != nil {
		return errorExpr[RawJSON](fmt.Errorf("pg: unsupported option for JSON_OBJECT()"))
	}
	return deform.ExprFromNode[RawJSON](&customASTNode{
		kind:     "sqljson_object",
		key:      [3]string{cfg.onNull, cfg.unique, cfg.returning},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("JSON_OBJECT(")
			wrote := false
			for i, p := range pairs {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := appendOperand(w, p.Key); err != nil {
					return err
				}
				w.WriteString(" VALUE ")
				if err := appendNode(w, p.Val); err != nil {
					return err
				}
				wrote = true
			}
			if cfg.onNull != "" {
				if wrote {
					w.WriteByte(' ')
				}
				w.WriteString(cfg.onNull)
				wrote = true
			}
			if cfg.unique != "" {
				if wrote {
					w.WriteByte(' ')
				}
				w.WriteString(cfg.unique)
				wrote = true
			}
			if cfg.returning != "" {
				if wrote {
					w.WriteByte(' ')
				}
				w.WriteString("RETURNING ")
				w.WriteString(cfg.returning)
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// JSONExists emits PostgreSQL 17 SQL/JSON JSON_EXISTS(context, 'path' [PASSING ...] [{TRUE|FALSE|UNKNOWN|ERROR} ON ERROR]).
// The path argument is always emitted as a validated single-quoted SQL literal.
func JSONExists(context deform.Node, path string, opts ...SQLJSONOption) deform.BoolExpr {
	if strings.IndexByte(path, 0) >= 0 {
		return errorBool(fmt.Errorf("pg: JSON_EXISTS path cannot contain NUL byte"))
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return errorBool(err)
	}
	if cfg.returning != "" || cfg.wrapper != "" || cfg.quotes != "" || cfg.onNull != "" || cfg.unique != "" || cfg.onEmpty != nil {
		return errorBool(fmt.Errorf("pg: unsupported option for JSON_EXISTS()"))
	}
	if cfg.onError != nil {
		if err := validateOnMode("ON ERROR", cfg.onError.mode, "TRUE", "FALSE", "UNKNOWN", "ERROR"); err != nil {
			return errorBool(err)
		}
	}
	cc := sanitizeASTNode(context)
	children := []ast.Node{cc}
	passingKeys := make([]string, len(cfg.passing))
	for i, p := range cfg.passing {
		children = append(children, p.val)
		passingKeys[i] = p.name
	}
	var errMode string
	if cfg.onError != nil {
		errMode = cfg.onError.mode
	}
	return deform.BoolFromNode(&customASTNode{
		kind:     "sqljson_exists",
		key:      [3]any{path, passingKeys, errMode},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("JSON_EXISTS(")
			if err := appendNode(w, cc); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := ast.WriteSingleQuotedLiteral(w, path); err != nil {
				return err
			}
			if err := writeSQLJSONPassing(w, cfg.passing); err != nil {
				return err
			}
			if err := writeSQLJSONBehavior(w, "ON ERROR", cfg.onError); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// JSONValue emits PostgreSQL 17 SQL/JSON JSON_VALUE(context, 'path' [PASSING ...] [RETURNING type] [ON EMPTY] [ON ERROR]).
// The path argument is always emitted as a validated single-quoted SQL literal.
func JSONValue[Out any](context deform.Node, path string, opts ...SQLJSONOption) deform.ScalarExpr[Out] {
	if strings.IndexByte(path, 0) >= 0 {
		return errorExpr[Out](fmt.Errorf("pg: JSON_VALUE path cannot contain NUL byte"))
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return errorExpr[Out](err)
	}
	if cfg.wrapper != "" || cfg.quotes != "" || cfg.onNull != "" || cfg.unique != "" {
		return errorExpr[Out](fmt.Errorf("pg: unsupported option for JSON_VALUE()"))
	}
	if cfg.onEmpty != nil {
		if err := validateOnMode("ON EMPTY", cfg.onEmpty.mode, "ERROR", "NULL", "DEFAULT"); err != nil {
			return errorExpr[Out](err)
		}
	}
	if cfg.onError != nil {
		if err := validateOnMode("ON ERROR", cfg.onError.mode, "ERROR", "NULL", "DEFAULT"); err != nil {
			return errorExpr[Out](err)
		}
	}
	cc := sanitizeASTNode(context)
	children := []ast.Node{cc}
	passingKeys := make([]string, len(cfg.passing))
	for i, p := range cfg.passing {
		children = append(children, p.val)
		passingKeys[i] = p.name
	}
	var emptyMode, errMode string
	if cfg.onEmpty != nil {
		emptyMode = cfg.onEmpty.mode
		if cfg.onEmpty.def != nil {
			children = append(children, cfg.onEmpty.def)
		}
	}
	if cfg.onError != nil {
		errMode = cfg.onError.mode
		if cfg.onError.def != nil {
			children = append(children, cfg.onError.def)
		}
	}
	return deform.ExprFromNode[Out](&customASTNode{
		kind:     "sqljson_value",
		key:      [5]any{path, passingKeys, cfg.returning, emptyMode, errMode},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("JSON_VALUE(")
			if err := appendNode(w, cc); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := ast.WriteSingleQuotedLiteral(w, path); err != nil {
				return err
			}
			if err := writeSQLJSONPassing(w, cfg.passing); err != nil {
				return err
			}
			if cfg.returning != "" {
				w.WriteString(" RETURNING ")
				w.WriteString(cfg.returning)
			}
			if err := writeSQLJSONBehavior(w, "ON EMPTY", cfg.onEmpty); err != nil {
				return err
			}
			if err := writeSQLJSONBehavior(w, "ON ERROR", cfg.onError); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// JSONQuery emits PostgreSQL 17 SQL/JSON JSON_QUERY(context, 'path' [PASSING ...] [RETURNING type] [WRAPPER] [QUOTES] [ON EMPTY] [ON ERROR]).
func JSONQuery(context deform.Node, path string, opts ...SQLJSONOption) deform.ScalarExpr[RawJSON] {
	return JSONQueryAs[RawJSON](context, path, opts...)
}

// JSONQueryAs is like JSONQuery with an explicit Go return type Out.
func JSONQueryAs[Out any](context deform.Node, path string, opts ...SQLJSONOption) deform.ScalarExpr[Out] {
	if strings.IndexByte(path, 0) >= 0 {
		return errorExpr[Out](fmt.Errorf("pg: JSON_QUERY path cannot contain NUL byte"))
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return errorExpr[Out](err)
	}
	if cfg.onNull != "" || cfg.unique != "" {
		return errorExpr[Out](fmt.Errorf("pg: unsupported option for JSON_QUERY()"))
	}
	if cfg.onEmpty != nil {
		if err := validateOnMode("ON EMPTY", cfg.onEmpty.mode, "ERROR", "NULL", "EMPTY", "EMPTY ARRAY", "EMPTY OBJECT", "DEFAULT"); err != nil {
			return errorExpr[Out](err)
		}
	}
	if cfg.onError != nil {
		if err := validateOnMode("ON ERROR", cfg.onError.mode, "ERROR", "NULL", "EMPTY", "EMPTY ARRAY", "EMPTY OBJECT", "DEFAULT"); err != nil {
			return errorExpr[Out](err)
		}
	}
	cc := sanitizeASTNode(context)
	children := []ast.Node{cc}
	passingKeys := make([]string, len(cfg.passing))
	for i, p := range cfg.passing {
		children = append(children, p.val)
		passingKeys[i] = p.name
	}
	var emptyMode, errMode string
	if cfg.onEmpty != nil {
		emptyMode = cfg.onEmpty.mode
		if cfg.onEmpty.def != nil {
			children = append(children, cfg.onEmpty.def)
		}
	}
	if cfg.onError != nil {
		errMode = cfg.onError.mode
		if cfg.onError.def != nil {
			children = append(children, cfg.onError.def)
		}
	}
	return deform.ExprFromNode[Out](&customASTNode{
		kind:     "sqljson_query",
		key:      [7]any{path, passingKeys, cfg.returning, cfg.wrapper, cfg.quotes, emptyMode, errMode},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("JSON_QUERY(")
			if err := appendNode(w, cc); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := ast.WriteSingleQuotedLiteral(w, path); err != nil {
				return err
			}
			if err := writeSQLJSONPassing(w, cfg.passing); err != nil {
				return err
			}
			if cfg.returning != "" {
				w.WriteString(" RETURNING ")
				w.WriteString(cfg.returning)
			}
			if cfg.wrapper != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.wrapper)
			}
			if cfg.quotes != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.quotes)
			}
			if err := writeSQLJSONBehavior(w, "ON EMPTY", cfg.onEmpty); err != nil {
				return err
			}
			if err := writeSQLJSONBehavior(w, "ON ERROR", cfg.onError); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// PostgreSQL 17 JSON_TABLE Table Source
// ---------------------------------------------------------------------------

// JSONTableColumn defines a column or NESTED PATH inside JSONTable(...).
type JSONTableColumn struct {
	appendFn func(w *ast.Writer) error
	children []ast.Node
	key      any
	err      error
}

// JTPath sets the PATH 'literal' clause on a JSON_TABLE column.
func JTPath(path string) SQLJSONOption {
	return func(c *sqlJSONConfig) {
		if strings.IndexByte(path, 0) >= 0 {
			if c.err == nil {
				c.err = fmt.Errorf("pg: JSON_TABLE PATH cannot contain NUL byte")
			}
			return
		}
		c.pathAlias = path
	}
}

// JTForOrdinality creates a `<colName> FOR ORDINALITY` column in JSON_TABLE.
func JTForOrdinality(colName string) JSONTableColumn {
	if err := validatePGIdent(colName); err != nil {
		return JSONTableColumn{err: err}
	}
	return JSONTableColumn{
		key: [2]string{"ordinality", colName},
		appendFn: func(w *ast.Writer) error {
			w.Dialect().WriteIdent(w, colName)
			w.WriteString(" FOR ORDINALITY")
			return nil
		},
	}
}

// JTColumn creates a `<colName> <pgType> [PATH '...'] [WRAPPER] [QUOTES] [ON EMPTY] [ON ERROR]` column in JSON_TABLE.
func JTColumn(colName string, pgType Type, opts ...SQLJSONOption) JSONTableColumn {
	if err := validatePGIdent(colName); err != nil {
		return JSONTableColumn{err: err}
	}
	validType, err := validatePGType(string(pgType))
	if err != nil {
		return JSONTableColumn{err: err}
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return JSONTableColumn{err: err}
	}
	if len(cfg.passing) > 0 || cfg.returning != "" || cfg.onNull != "" || cfg.unique != "" {
		return JSONTableColumn{err: fmt.Errorf("pg: unsupported option for JSON_TABLE column %q", colName)}
	}
	if cfg.onEmpty != nil {
		if err := validateOnMode("ON EMPTY", cfg.onEmpty.mode, "ERROR", "NULL", "EMPTY", "EMPTY ARRAY", "EMPTY OBJECT", "DEFAULT"); err != nil {
			return JSONTableColumn{err: err}
		}
	}
	if cfg.onError != nil {
		if err := validateOnMode("ON ERROR", cfg.onError.mode, "ERROR", "NULL", "EMPTY", "EMPTY ARRAY", "EMPTY OBJECT", "DEFAULT"); err != nil {
			return JSONTableColumn{err: err}
		}
	}
	var children []ast.Node
	var emptyMode, errMode string
	if cfg.onEmpty != nil {
		emptyMode = cfg.onEmpty.mode
		if cfg.onEmpty.def != nil {
			children = append(children, cfg.onEmpty.def)
		}
	}
	if cfg.onError != nil {
		errMode = cfg.onError.mode
		if cfg.onError.def != nil {
			children = append(children, cfg.onError.def)
		}
	}
	return JSONTableColumn{
		key:      [7]any{colName, validType, cfg.pathAlias, cfg.wrapper, cfg.quotes, emptyMode, errMode},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.Dialect().WriteIdent(w, colName)
			w.WriteByte(' ')
			w.WriteString(validType)
			if cfg.pathAlias != "" {
				w.WriteString(" PATH ")
				if err := ast.WriteSingleQuotedLiteral(w, cfg.pathAlias); err != nil {
					return err
				}
			}
			if cfg.wrapper != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.wrapper)
			}
			if cfg.quotes != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.quotes)
			}
			if err := writeSQLJSONBehavior(w, "ON EMPTY", cfg.onEmpty); err != nil {
				return err
			}
			if err := writeSQLJSONBehavior(w, "ON ERROR", cfg.onError); err != nil {
				return err
			}
			return nil
		},
	}
}

// JTExistsColumn creates a `<colName> <pgType> EXISTS [PATH '...'] [{TRUE|FALSE|UNKNOWN|ERROR} ON ERROR]` column in JSON_TABLE.
func JTExistsColumn(colName string, pgType Type, opts ...SQLJSONOption) JSONTableColumn {
	if err := validatePGIdent(colName); err != nil {
		return JSONTableColumn{err: err}
	}
	validType, err := validatePGType(string(pgType))
	if err != nil {
		return JSONTableColumn{err: err}
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return JSONTableColumn{err: err}
	}
	if len(cfg.passing) > 0 || cfg.returning != "" || cfg.wrapper != "" || cfg.quotes != "" || cfg.onNull != "" || cfg.unique != "" || cfg.onEmpty != nil {
		return JSONTableColumn{err: fmt.Errorf("pg: unsupported option for JSON_TABLE EXISTS column %q", colName)}
	}
	if cfg.onError != nil {
		if err := validateOnMode("ON ERROR", cfg.onError.mode, "TRUE", "FALSE", "UNKNOWN", "ERROR"); err != nil {
			return JSONTableColumn{err: err}
		}
	}
	var errMode string
	if cfg.onError != nil {
		errMode = cfg.onError.mode
	}
	return JSONTableColumn{
		key: [4]string{"exists", colName, validType, cfg.pathAlias + "|" + errMode},
		appendFn: func(w *ast.Writer) error {
			w.Dialect().WriteIdent(w, colName)
			w.WriteByte(' ')
			w.WriteString(validType)
			w.WriteString(" EXISTS")
			if cfg.pathAlias != "" {
				w.WriteString(" PATH ")
				if err := ast.WriteSingleQuotedLiteral(w, cfg.pathAlias); err != nil {
					return err
				}
			}
			if err := writeSQLJSONBehavior(w, "ON ERROR", cfg.onError); err != nil {
				return err
			}
			return nil
		},
	}
}

// JTNested creates a `NESTED PATH '<path>' COLUMNS (...)` entry inside JSON_TABLE.
func JTNested(path string, cols ...JSONTableColumn) JSONTableColumn {
	if strings.IndexByte(path, 0) >= 0 {
		return JSONTableColumn{err: fmt.Errorf("pg: JTNested path cannot contain NUL byte")}
	}
	if len(cols) == 0 {
		return JSONTableColumn{err: fmt.Errorf("pg: JTNested requires at least one column")}
	}
	var children []ast.Node
	colKeys := make([]any, len(cols))
	for i, c := range cols {
		if c.err != nil {
			return JSONTableColumn{err: c.err}
		}
		if c.appendFn == nil {
			return JSONTableColumn{err: fmt.Errorf("pg: uninitialized JSON_TABLE column")}
		}
		children = append(children, c.children...)
		colKeys[i] = c.key
	}
	return JSONTableColumn{
		key:      [3]any{"nested", path, colKeys},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("NESTED PATH ")
			if err := ast.WriteSingleQuotedLiteral(w, path); err != nil {
				return err
			}
			w.WriteString(" COLUMNS (")
			for i, c := range cols {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := c.appendFn(w); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			return nil
		},
	}
}

// JSONTable emits a PostgreSQL 17 SQL/JSON JSON_TABLE(...) AS "<alias>" TableSource.
// Each item in args may be a JSONTableColumn or a SQLJSONOption (JSONPassing, JSONOnError).
// Path arguments are always emitted as single-quoted SQL literals; PASSING arguments bind via $N.
func JSONTable(alias string, context deform.Node, path string, args ...any) deform.TableSource {
	if err := validatePGIdent(alias); err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	if strings.IndexByte(path, 0) >= 0 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: JSON_TABLE path cannot contain NUL byte")))
	}
	var cols []JSONTableColumn
	var opts []SQLJSONOption
	for i, a := range args {
		switch v := a.(type) {
		case JSONTableColumn:
			if v.err != nil {
				return tableSourceFromNode(alias, errorASTNode(v.err))
			}
			if v.appendFn == nil {
				return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: uninitialized JSON_TABLE column")))
			}
			cols = append(cols, v)
		case SQLJSONOption:
			if v != nil {
				opts = append(opts, v)
			}
		default:
			return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: JSONTable arg %d has unsupported type %T", i, a)))
		}
	}
	if len(cols) == 0 {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: JSON_TABLE requires at least one column")))
	}
	cfg, err := applySQLJSONOptions(opts)
	if err != nil {
		return tableSourceFromNode(alias, errorASTNode(err))
	}
	if cfg.returning != "" || cfg.wrapper != "" || cfg.quotes != "" || cfg.onNull != "" || cfg.unique != "" || cfg.onEmpty != nil {
		return tableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: unsupported option on JSON_TABLE")))
	}
	if cfg.onError != nil {
		if err := validateOnMode("ON ERROR", cfg.onError.mode, "ERROR", "EMPTY", "EMPTY ARRAY"); err != nil {
			return tableSourceFromNode(alias, errorASTNode(err))
		}
	}
	cc := sanitizeASTNode(context)
	children := []ast.Node{cc}
	passingKeys := make([]string, len(cfg.passing))
	for i, p := range cfg.passing {
		children = append(children, p.val)
		passingKeys[i] = p.name
	}
	colKeys := make([]any, len(cols))
	for i, c := range cols {
		children = append(children, c.children...)
		colKeys[i] = c.key
	}
	var errMode string
	if cfg.onError != nil {
		errMode = cfg.onError.mode
	}
	node := &customASTNode{
		kind:     "sqljson_table",
		key:      [5]any{alias, path, passingKeys, colKeys, errMode},
		children: children,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString("JSON_TABLE(")
			if err := appendNode(w, cc); err != nil {
				return err
			}
			w.WriteString(", ")
			if err := ast.WriteSingleQuotedLiteral(w, path); err != nil {
				return err
			}
			if err := writeSQLJSONPassing(w, cfg.passing); err != nil {
				return err
			}
			w.WriteString(" COLUMNS (")
			for i, c := range cols {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := c.appendFn(w); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			if err := writeSQLJSONBehavior(w, "ON ERROR", cfg.onError); err != nil {
				return err
			}
			w.WriteString(") AS ")
			w.Dialect().WriteIdent(w, alias)
			return nil
		},
	}
	return tableSourceFromNode(alias, node)
}
