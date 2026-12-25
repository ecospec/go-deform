package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// ToJSON writes TO_JSON(val).
func ToJSON(val deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Call("TO_JSON", val)))
}

// ToJSONB writes TO_JSONB(val).
func ToJSONB(val deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Call("TO_JSONB", val)))
}

// ArrayToJSON writes ARRAY_TO_JSON(arr, prettyBool).
func ArrayToJSON(arr deform.Node, prettyBool ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.Call("ARRAY_TO_JSON", arr, build.List(prettyBool)))
}

// RowToJSON writes ROW_TO_JSON(record, prettyBool).
func RowToJSON(record deform.Node, prettyBool ...deform.Expr[bool]) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.Call("ROW_TO_JSON", record, build.List(prettyBool)))
}

// JSONBuildArray writes JSON_BUILD_ARRAY(args).
func JSONBuildArray(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Call("JSON_BUILD_ARRAY", build.List(args))))
}

// JSONBBuildArray writes JSONB_BUILD_ARRAY(args).
func JSONBBuildArray(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Call("JSONB_BUILD_ARRAY", build.List(args))))
}

// JSONBuildObject writes JSON_BUILD_OBJECT(args).
func JSONBuildObject(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Call("JSON_BUILD_OBJECT", build.List(args))))
}

// JSONBBuildObject writes JSONB_BUILD_OBJECT(args).
func JSONBBuildObject(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Call("JSONB_BUILD_OBJECT", build.List(args))))
}

// JSONObjectFromArray writes classic PostgreSQL JSON_OBJECT(text[]) or JSON_OBJECT(keys, values).
func JSONObjectFromArray(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.Call("JSON_OBJECT", build.List(args)))
}

// JSONBObject writes classic PostgreSQL JSONB_OBJECT(text[]) or JSONB_OBJECT(keys, values).
func JSONBObject(args ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.Call("JSONB_OBJECT", build.List(args)))
}

// JSONArrayLength writes JSON_ARRAY_LENGTH(doc).
func JSONArrayLength(doc deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("JSON_ARRAY_LENGTH", doc))
}

// JSONBArrayLength writes JSONB_ARRAY_LENGTH(doc).
func JSONBArrayLength(doc deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("JSONB_ARRAY_LENGTH", doc))
}

// JSONTypeof writes JSON_TYPEOF(doc).
func JSONTypeof(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("JSON_TYPEOF", doc))
}

// JSONBTypeof writes JSONB_TYPEOF(doc).
func JSONBTypeof(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("JSONB_TYPEOF", doc))
}

// document marks a changed document as JSON of the Go type T. The functions that use it give back what they were
// given, the type and the nullability of their first argument: SetExpr(t.Doc, pg.JSONBSet(t.Doc, path, value)).
func document[T any](n *ir.Node) *ir.Node {
	n.SetKind(ir.KindJSON)
	return ir.NodeOf(deform.ExprFromNode[T](n))
}

// JSONStripNulls writes JSON_STRIP_NULLS(doc, stripInArrays).
func JSONStripNulls[T, Res any](doc deform.Operand[T, Res], stripInArrays ...deform.Expr[bool]) Res {
	return doc.IRWrap(ir.Seal(document[T](db.Call("JSON_STRIP_NULLS", doc, build.List(stripInArrays)))))
}

// JSONBStripNulls writes JSONB_STRIP_NULLS(doc, stripInArrays).
func JSONBStripNulls[T, Res any](doc deform.Operand[T, Res], stripInArrays ...deform.Expr[bool]) Res {
	return doc.IRWrap(ir.Seal(document[T](db.Call("JSONB_STRIP_NULLS", doc, build.List(stripInArrays)))))
}

// JSONBSet writes JSONB_SET(target, path, newVal, createIfMissing) and gives a document of the same Go type and
// nullability as target. PostgreSQL only: path is a text array and newVal a jsonb value. The function is strict: a
// newVal that is SQL NULL makes the whole result NULL, whatever target is; use JSONBSetLax, or JSONSetExpr of the
// column, whose value is never NULL. To change one key of a JSON column, SetExpr(t.Doc, t.Doc.JSONSet(path, v)) says
// the same with a typed path and a Go value, on every database.
func JSONBSet[T, Res any](target deform.Operand[T, Res], path, newVal deform.Node, createIfMissing ...deform.Expr[bool]) Res {
	return target.IRWrap(ir.Seal(document[T](db.Call("JSONB_SET", target, path, newVal, build.List(createIfMissing)))))
}

// JSONBSetLax writes JSONB_SET_LAX(target, path, newVal, opts).
func JSONBSetLax[T, Res any](target deform.Operand[T, Res], path, newVal deform.Node, opts ...deform.Node) Res {
	return target.IRWrap(ir.Seal(document[T](db.Call("JSONB_SET_LAX", target, path, newVal, build.List(opts)))))
}

// JSONBInsert writes JSONB_INSERT(target, path, newVal, insertAfter).
func JSONBInsert[T, Res any](target deform.Operand[T, Res], path, newVal deform.Node, insertAfter ...deform.Expr[bool]) Res {
	return target.IRWrap(ir.Seal(document[T](db.Call("JSONB_INSERT", target, path, newVal, build.List(insertAfter)))))
}

// JSONBPretty writes JSONB_PRETTY(doc).
func JSONBPretty(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("JSONB_PRETTY", doc))
}

// JSONExtractPath writes JSON_EXTRACT_PATH(target, pathElems).
func JSONExtractPath(target deform.Node, pathElems ...deform.Expr[string]) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Call("JSON_EXTRACT_PATH", target, build.List(pathElems))))
}

// JSONBExtractPath writes JSONB_EXTRACT_PATH(target, pathElems).
func JSONBExtractPath(target deform.Node, pathElems ...deform.Expr[string]) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Call("JSONB_EXTRACT_PATH", target, build.List(pathElems))))
}

// JSONExtractPathText writes JSON_EXTRACT_PATH_TEXT(target, pathElems).
func JSONExtractPathText(target deform.Node, pathElems ...deform.Expr[string]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("JSON_EXTRACT_PATH_TEXT", target, build.List(pathElems))))
}

// JSONBExtractPathText writes JSONB_EXTRACT_PATH_TEXT(target, pathElems).
func JSONBExtractPathText(target deform.Node, pathElems ...deform.Expr[string]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Call("JSONB_EXTRACT_PATH_TEXT", target, build.List(pathElems))))
}

// JSONBPathExists writes JSONB_PATH_EXISTS(target, path, extra).
func JSONBPathExists(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSONB_PATH_EXISTS", target, path, build.List(extra)))
}

// JSONBPathMatch writes JSONB_PATH_MATCH(target, path, extra).
func JSONBPathMatch(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSONB_PATH_MATCH", target, path, build.List(extra)))
}

// JSONBPathQuery writes JSONB_PATH_QUERY(target, path, extra).
func JSONBPathQuery(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.CallRows("JSONB_PATH_QUERY", target, path, build.List(extra)))
}

// JSONBPathQueryArray writes JSONB_PATH_QUERY_ARRAY(target, path, extra).
func JSONBPathQueryArray(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.Call("JSONB_PATH_QUERY_ARRAY", target, path, build.List(extra)))
}

// JSONBPathQueryFirst writes JSONB_PATH_QUERY_FIRST(target, path, extra).
func JSONBPathQueryFirst(target, path deform.Node, extra ...deform.Node) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Call("JSONB_PATH_QUERY_FIRST", target, path, build.List(extra))))
}

// JSONBPathExistsTZ writes JSONB_PATH_EXISTS_TZ(target, path, extra).
func JSONBPathExistsTZ(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSONB_PATH_EXISTS_TZ", target, path, build.List(extra)))
}

// JSONBPathMatchTZ writes JSONB_PATH_MATCH_TZ(target, path, extra).
func JSONBPathMatchTZ(target, path deform.Node, extra ...deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("JSONB_PATH_MATCH_TZ", target, path, build.List(extra)))
}

// JSONBPathQueryTZ writes JSONB_PATH_QUERY_TZ(target, path, extra).
func JSONBPathQueryTZ(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.CallRows("JSONB_PATH_QUERY_TZ", target, path, build.List(extra)))
}

// JSONBPathQueryArrayTZ writes JSONB_PATH_QUERY_ARRAY_TZ(target, path, extra).
func JSONBPathQueryArrayTZ(target, path deform.Node, extra ...deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.Call("JSONB_PATH_QUERY_ARRAY_TZ", target, path, build.List(extra)))
}

// JSONBPathQueryFirstTZ writes JSONB_PATH_QUERY_FIRST_TZ(target, path, extra).
func JSONBPathQueryFirstTZ(target, path deform.Node, extra ...deform.Node) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Call("JSONB_PATH_QUERY_FIRST_TZ", target, path, build.List(extra))))
}

// JSONScalar writes JSON_SCALAR(val) (PostgreSQL 16+).
func JSONScalar(val deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Call("JSON_SCALAR", val)))
}

// JSONSerialize writes JSON_SERIALIZE(val [RETURNING pgType]) (PostgreSQL 16+).
func JSONSerialize(val deform.Node, returning ...Type) deform.ScalarExpr[string] {
	if len(returning) == 0 {
		return deform.ExprFromNode[string](db.Syntax("JSON_SERIALIZE", val))
	}
	validType, err := validatePGType(string(returning[0]))
	if err != nil {
		n := ir.NewNode(ir.OpInvalid, ir.NullNever)
		n.SetDBs(ir.PostgreSQL)
		n.SetVal(err)
		return deform.ExprFromNode[string](n)
	}
	return deform.ExprFromNode[string](db.Syntax("JSON_SERIALIZE", val, db.Keyword("RETURNING "+validType)))
}

// JSONEach writes JSON_EACH(doc).
func JSONEach(doc deform.Node) deform.Node {
	return db.CallRows("JSON_EACH", doc)
}

// JSONBEach writes JSONB_EACH(doc).
func JSONBEach(doc deform.Node) deform.Node {
	return db.CallRows("JSONB_EACH", doc)
}

// JSONEachText writes JSON_EACH_TEXT(doc).
func JSONEachText(doc deform.Node) deform.Node {
	return db.CallRows("JSON_EACH_TEXT", doc)
}

// JSONBEachText writes JSONB_EACH_TEXT(doc).
func JSONBEachText(doc deform.Node) deform.Node {
	return db.CallRows("JSONB_EACH_TEXT", doc)
}

// JSONObjectKeys writes JSON_OBJECT_KEYS(doc).
func JSONObjectKeys(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.CallRows("JSON_OBJECT_KEYS", doc))
}

// JSONBObjectKeys writes JSONB_OBJECT_KEYS(doc).
func JSONBObjectKeys(doc deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.CallRows("JSONB_OBJECT_KEYS", doc))
}

// JSONArrayElements writes JSON_ARRAY_ELEMENTS(doc).
func JSONArrayElements(doc deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.CallRows("JSON_ARRAY_ELEMENTS", doc))
}

// JSONBArrayElements writes JSONB_ARRAY_ELEMENTS(doc).
func JSONBArrayElements(doc deform.Node) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.CallRows("JSONB_ARRAY_ELEMENTS", doc))
}

// JSONArrayElementsText writes JSON_ARRAY_ELEMENTS_TEXT(doc).
func JSONArrayElementsText(doc deform.Node) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.CallRows("JSON_ARRAY_ELEMENTS_TEXT", doc)))
}

// JSONBArrayElementsText writes JSONB_ARRAY_ELEMENTS_TEXT(doc).
func JSONBArrayElementsText(doc deform.Node) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.CallRows("JSONB_ARRAY_ELEMENTS_TEXT", doc)))
}

// JSONPopulateRecord writes JSON_POPULATE_RECORD(base, doc).
func JSONPopulateRecord(base, doc deform.Node) deform.Node {
	return db.Call("JSON_POPULATE_RECORD", base, doc)
}

// JSONBPopulateRecord writes JSONB_POPULATE_RECORD(base, doc).
func JSONBPopulateRecord(base, doc deform.Node) deform.Node {
	return db.Call("JSONB_POPULATE_RECORD", base, doc)
}

// JSONToRecord writes JSON_TO_RECORD(doc).
func JSONToRecord(doc deform.Node) deform.Node {
	return db.Call("JSON_TO_RECORD", doc)
}

// JSONBToRecord writes JSONB_TO_RECORD(doc).
func JSONBToRecord(doc deform.Node) deform.Node {
	return db.Call("JSONB_TO_RECORD", doc)
}

// JSONGet writes lhs -> key.
func JSONGet(lhs deform.Node, key string) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Infix("->", lhs, key)))
}

// JSONGetExpr writes lhs -> key.
func JSONGetExpr(lhs deform.Node, key deform.Expr[string]) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Infix("->", lhs, key)))
}

// JSONGetText writes lhs ->> key.
func JSONGetText(lhs deform.Node, key string) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Infix("->>", lhs, key)))
}

// JSONGetTextExpr writes lhs ->> key.
func JSONGetTextExpr(lhs deform.Node, key deform.Expr[string]) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Infix("->>", lhs, key)))
}

// JSONGetIndex writes lhs -> idx.
func JSONGetIndex(lhs deform.Node, idx int) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Infix("->", lhs, idx)))
}

// JSONGetIndexExpr writes lhs -> idx.
func JSONGetIndexExpr(lhs, idx deform.Node) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Infix("->", lhs, idx)))
}

// JSONGetIndexText writes lhs ->> idx.
func JSONGetIndexText(lhs deform.Node, idx int) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Infix("->>", lhs, idx)))
}

// JSONGetIndexTextExpr writes lhs ->> idx.
func JSONGetIndexTextExpr(lhs, idx deform.Node) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Infix("->>", lhs, idx)))
}

// JSONPath writes lhs #> path.
func JSONPath(lhs deform.Node, path []string) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Infix("#>", lhs, ir.Param(path))))
}

// JSONPathExpr writes lhs #> path.
func JSONPathExpr(lhs, path deform.Node) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Infix("#>", lhs, path)))
}

// JSONPathText writes lhs #>> path.
func JSONPathText(lhs deform.Node, path []string) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Infix("#>>", lhs, ir.Param(path))))
}

// JSONPathTextExpr writes lhs #>> path.
func JSONPathTextExpr(lhs, path deform.Node) deform.NullScalarExpr[string] {
	return deform.IRNullExprFromNode[string](build.Nullable(db.Infix("#>>", lhs, path)))
}

// JSONContains writes lhs @> rhs.
func JSONContains(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenDocument(db.Infix("@>", lhs, rhs)))
}

// JSONContainedBy writes lhs <@ rhs.
func JSONContainedBy(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.GivenDocument(db.Infix("<@", lhs, rhs)))
}

// JSONHasKey writes lhs ? key.
func JSONHasKey(lhs deform.Node, key string) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("?", lhs, key))
}

// JSONHasKeyExpr writes lhs ? key.
func JSONHasKeyExpr(lhs deform.Node, key deform.Expr[string]) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("?", lhs, key))
}

// JSONHasAnyKey writes lhs ?| keys.
func JSONHasAnyKey(lhs deform.Node, keys []string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("?|", lhs, ir.Param(keys))))
}

// JSONHasAnyKeyExpr writes lhs ?| keys.
func JSONHasAnyKeyExpr(lhs, keys deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("?|", lhs, keys)))
}

// JSONHasAllKeys writes lhs ?& keys.
func JSONHasAllKeys(lhs deform.Node, keys []string) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("?&", lhs, ir.Param(keys))))
}

// JSONHasAllKeysExpr writes lhs ?& keys.
func JSONHasAllKeysExpr(lhs, keys deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(build.Given(db.Infix("?&", lhs, keys)))
}

// JSONConcat writes lhs || rhs.
func JSONConcat[T, Res any](lhs deform.Operand[T, Res], rhs deform.Node) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("||", lhs, rhs))))
}

// JSONDeleteKey writes lhs - key.
func JSONDeleteKey[T, Res any](lhs deform.Operand[T, Res], key string) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("-", lhs, key))))
}

// JSONDeleteKeyExpr writes lhs - key.
func JSONDeleteKeyExpr[T, Res any](lhs deform.Operand[T, Res], key deform.Expr[string]) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("-", lhs, key))))
}

// JSONDeleteIndex writes lhs - idx.
func JSONDeleteIndex[T, Res any](lhs deform.Operand[T, Res], idx int) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("-", lhs, idx))))
}

// JSONDeleteIndexExpr writes lhs - idx.
func JSONDeleteIndexExpr[T, Res any](lhs deform.Operand[T, Res], idx deform.Node) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("-", lhs, idx))))
}

// JSONDeleteKeys writes lhs - keys.
func JSONDeleteKeys[T, Res any](lhs deform.Operand[T, Res], keys []string) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("-", lhs, ir.Param(keys)))))
}

// JSONDeleteKeysExpr writes lhs - keys.
func JSONDeleteKeysExpr[T, Res any](lhs deform.Operand[T, Res], keys deform.Node) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("-", lhs, keys))))
}

// JSONDeletePath writes lhs #- path.
func JSONDeletePath[T, Res any](lhs deform.Operand[T, Res], path []string) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("#-", lhs, ir.Param(path)))))
}

// JSONDeletePathExpr writes lhs #- path.
func JSONDeletePathExpr[T, Res any](lhs deform.Operand[T, Res], path deform.Node) Res {
	return lhs.IRWrap(ir.Seal(document[T](db.Infix("#-", lhs, path))))
}

// JSONPathExistsOp writes lhs @? jsonpath.
func JSONPathExistsOp(lhs deform.Node, jsonpath string) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("@?", lhs, jsonpath))
}

// JSONPathExistsOpExpr writes lhs @? jsonpath.
func JSONPathExistsOpExpr(lhs, jsonpath deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("@?", lhs, jsonpath))
}

// JSONPathMatchOp writes lhs @@ jsonpath.
func JSONPathMatchOp(lhs deform.Node, jsonpath string) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("@@", lhs, jsonpath))
}

// JSONPathMatchOpExpr writes lhs @@ jsonpath.
func JSONPathMatchOpExpr(lhs, jsonpath deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("@@", lhs, jsonpath))
}

// IsJSON writes PostgreSQL 16+ expr IS [NOT] JSON [VALUE|ARRAY|OBJECT|SCALAR] [WITH|WITHOUT UNIQUE KEYS].
func IsJSON(expr deform.Node, opts ...IsJSONOption) deform.BoolExpr {
	return deform.BoolFromNode(db.Postfix("IS JSON", expr, isJSONWords(opts)))
}

// JSONConstructor writes PostgreSQL 17 SQL/JSON JSON(expr [WITH|WITHOUT UNIQUE KEYS]).
func JSONConstructor(expr deform.Node, opts ...SQLJSONOption) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](db.Syntax("JSON", expr, sqlJSONNodes(opts)))
}

// JSONArray writes PostgreSQL 17 SQL/JSON JSON_ARRAY([items...] [NULL|ABSENT ON NULL] [RETURNING type]).
// Each arg may be a deform.Node expression or a SQLJSONOption (JSONNullOnNull, JSONAbsentOnNull, JSONReturning).
func JSONArray(args ...any) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Syntax("JSON_ARRAY", sqlJSONArgs(args))))
}

// JSONObject writes PostgreSQL 17 SQL/JSON JSON_OBJECT([JSONKV(k, v)...] [NULL|ABSENT ON NULL] [WITH|WITHOUT UNIQUE KEYS] [RETURNING type]).
func JSONObject(args ...any) deform.ScalarExpr[RawJSON] {
	return deform.ExprFromNode[RawJSON](build.TypeFromArgs(db.Syntax("JSON_OBJECT", sqlJSONArgs(args))))
}

// JSONExists writes PostgreSQL 17 SQL/JSON JSON_EXISTS(context, 'path' [PASSING ...] [{TRUE|FALSE|UNKNOWN|ERROR} ON ERROR]).
// The path argument is always emitted as a validated single-quoted SQL literal.
func JSONExists(context deform.Node, path string, opts ...SQLJSONOption) deform.BoolExpr {
	return deform.BoolFromNode(db.Syntax("JSON_EXISTS", context, ir.Literal(path), sqlJSONNodes(opts)))
}

// JSONValue writes PostgreSQL 17 SQL/JSON JSON_VALUE(context, 'path' [PASSING ...] [RETURNING type] [ON EMPTY] [ON ERROR]).
// The path argument is always emitted as a validated single-quoted SQL literal.
func JSONValue[Out any](context deform.Node, path string, opts ...SQLJSONOption) deform.NullScalarExpr[Out] {
	return deform.IRNullExprFromNode[Out](build.Nullable(db.Syntax("JSON_VALUE", context, ir.Literal(path), sqlJSONNodes(opts))))
}

// JSONQuery writes PostgreSQL 17 SQL/JSON JSON_QUERY(context, 'path' [PASSING ...] [RETURNING type] [WRAPPER] [QUOTES] [ON EMPTY] [ON ERROR]).
func JSONQuery(context deform.Node, path string, opts ...SQLJSONOption) deform.NullScalarExpr[RawJSON] {
	return deform.IRNullExprFromNode[RawJSON](build.Nullable(db.Syntax("JSON_QUERY", context, ir.Literal(path), sqlJSONNodes(opts))))
}

// JSONQueryAs is like JSONQuery with an explicit Go return type Out.
func JSONQueryAs[Out any](context deform.Node, path string, opts ...SQLJSONOption) deform.NullScalarExpr[Out] {
	return deform.IRNullExprFromNode[Out](build.Nullable(db.Syntax("JSON_QUERY", context, ir.Literal(path), sqlJSONNodes(opts))))
}
