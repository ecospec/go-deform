package pg

import (
	"fmt"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// TSConfig writes a validated regconfig literal cast ('name'::regconfig),
// accepting either an identifier (e.g. "english") or schema-qualified ("pg_catalog.english").
func TSConfig(name string) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Syntax("CAST", ir.Literal(name), db.Keyword("AS regconfig")))
}

// ToTSVector writes TO_TSVECTOR(doc).
func ToTSVector(doc deform.Expr[string]) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("TO_TSVECTOR", doc))
}

// ToTSVectorCfg writes TO_TSVECTOR(cfg, doc).
func ToTSVectorCfg(cfg deform.Node, doc deform.Expr[string]) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("TO_TSVECTOR", cfg, doc))
}

// ToTSQuery writes TO_TSQUERY(q). The words are an expression: deform.Val("typed & builder"). With a configuration
// use ToTSQueryCfg(pg.TSConfig("english"), q).
func ToTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("TO_TSQUERY", q))
}

// ToTSQueryCfg writes TO_TSQUERY(cfg, q).
func ToTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("TO_TSQUERY", cfg, q))
}

// PlaintoTSQuery writes PLAINTO_TSQUERY(q). The words are an expression: deform.Val("typed builder"). With a configuration
// use PlaintoTSQueryCfg(pg.TSConfig("english"), q).
func PlaintoTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("PLAINTO_TSQUERY", q))
}

// PlaintoTSQueryCfg writes PLAINTO_TSQUERY(cfg, q).
func PlaintoTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("PLAINTO_TSQUERY", cfg, q))
}

// PhrasetoTSQuery writes PHRASETO_TSQUERY(q). The words are an expression: deform.Val("typed builder"). With a configuration
// use PhrasetoTSQueryCfg(pg.TSConfig("english"), q).
func PhrasetoTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("PHRASETO_TSQUERY", q))
}

// PhrasetoTSQueryCfg writes PHRASETO_TSQUERY(cfg, q).
func PhrasetoTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("PHRASETO_TSQUERY", cfg, q))
}

// WebsearchToTSQuery writes WEBSEARCH_TO_TSQUERY(q). The words are an expression: deform.Val("typed -slow"). With a configuration
// use WebsearchToTSQueryCfg(pg.TSConfig("english"), q).
func WebsearchToTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("WEBSEARCH_TO_TSQUERY", q))
}

// WebsearchToTSQueryCfg writes WEBSEARCH_TO_TSQUERY(cfg, q).
func WebsearchToTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("WEBSEARCH_TO_TSQUERY", cfg, q))
}

// TSVectorToArray writes TSVECTOR_TO_ARRAY(vec).
func TSVectorToArray(vec deform.Expr[TSVector]) deform.ScalarExpr[Array[string]] {
	return deform.ExprFromNode[Array[string]](db.Call("TSVECTOR_TO_ARRAY", vec))
}

// ArrayToTSVector writes ARRAY_TO_TSVECTOR(arr).
func ArrayToTSVector(arr deform.Expr[Array[string]]) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("ARRAY_TO_TSVECTOR", arr))
}

// SetWeight writes SETWEIGHT(vec, 'A'|'B'|'C'|'D' [, lexemes]).
func SetWeight(vec deform.Expr[TSVector], weight string, lexemes ...deform.Expr[Array[string]]) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("SETWEIGHT", vec, weight, build.List(lexemes)))
}

// StripTSVector writes STRIP(vec).
func StripTSVector(vec deform.Expr[TSVector]) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("STRIP", vec))
}

// TSDelete writes TS_DELETE(vec, lexeme).
func TSDelete(vec deform.Expr[TSVector], lexeme deform.Node) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("TS_DELETE", vec, lexeme))
}

// TSFilter writes TS_FILTER(vec, weights).
func TSFilter(vec deform.Expr[TSVector], weights deform.Expr[Array[string]]) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("TS_FILTER", vec, weights))
}

// TSHeadline writes TS_HEADLINE(doc, q, opts).
func TSHeadline(doc deform.Expr[string], q deform.Expr[TSQuery], opts ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TS_HEADLINE", doc, q, build.List(opts)))
}

// TSHeadlineCfg writes TS_HEADLINE(cfg, doc, q, opts).
func TSHeadlineCfg(cfg deform.Node, doc deform.Expr[string], q deform.Expr[TSQuery], opts ...deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("TS_HEADLINE", cfg, doc, q, build.List(opts)))
}

// TSRank writes TS_RANK(vec, q, extra).
func TSRank(vec deform.Expr[TSVector], q deform.Expr[TSQuery], extra ...deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("TS_RANK", vec, q, build.List(extra)))
}

// TSRankWeights writes TS_RANK(weights, vec, q, extra).
func TSRankWeights(weights deform.Expr[Array[float32]], vec deform.Expr[TSVector], q deform.Expr[TSQuery], extra ...deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("TS_RANK", weights, vec, q, build.List(extra)))
}

// TSRankCD writes TS_RANK_CD(vec, q, extra).
func TSRankCD(vec deform.Expr[TSVector], q deform.Expr[TSQuery], extra ...deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("TS_RANK_CD", vec, q, build.List(extra)))
}

// TSRewrite writes TS_REWRITE(q, target, substitute).
func TSRewrite(q, target, substitute deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("TS_REWRITE", q, target, substitute))
}

// NumNode writes NUMNODE(q).
func NumNode(q deform.Expr[TSQuery]) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("NUMNODE", q))
}

// QueryTree writes QUERYTREE(q).
func QueryTree(q deform.Expr[TSQuery]) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("QUERYTREE", q))
}

// GetCurrentTSConfig writes GET_CURRENT_TS_CONFIG().
func GetCurrentTSConfig() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("GET_CURRENT_TS_CONFIG"))
}

// JSONToTSVector writes JSON_TO_TSVECTOR(doc, filter).
func JSONToTSVector(doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("JSON_TO_TSVECTOR", doc, filter))
}

// JSONToTSVectorCfg writes JSON_TO_TSVECTOR(cfg, doc, filter).
func JSONToTSVectorCfg(cfg, doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("JSON_TO_TSVECTOR", cfg, doc, filter))
}

// JSONBToTSVector writes JSONB_TO_TSVECTOR(doc, filter).
func JSONBToTSVector(doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("JSONB_TO_TSVECTOR", doc, filter))
}

// JSONBToTSVectorCfg writes JSONB_TO_TSVECTOR(cfg, doc, filter).
func JSONBToTSVectorCfg(cfg, doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Call("JSONB_TO_TSVECTOR", cfg, doc, filter))
}

// TSMatches writes vec @@ q.
func TSMatches(vec deform.Expr[TSVector], q deform.Expr[TSQuery]) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("@@", vec, q))
}

// TSConcat writes a || b.
func TSConcat(a, b deform.Expr[TSVector]) deform.ScalarExpr[TSVector] {
	return deform.ExprFromNode[TSVector](db.Infix("||", a, b))
}

// TSAnd writes a && b.
func TSAnd(a, b deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Infix("&&", a, b))
}

// TSOr writes a || b.
func TSOr(a, b deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Infix("||", a, b))
}

// TSNot writes !!  q.
func TSNot(q deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Prefix("!! ", q))
}

// TSFollowedBy composes two tsquery expressions as an adjacent phrase query (TSQUERY_PHRASE(a, b)).
func TSFollowedBy(a, b deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Call("TSQUERY_PHRASE", a, b))
}

// TSDistance composes two tsquery expressions separated by n words (TSQUERY_PHRASE(a, b, n)).
func TSDistance(a, b deform.Expr[TSQuery], n int) deform.ScalarExpr[TSQuery] {
	return deform.ExprFromNode[TSQuery](db.Infix(fmt.Sprintf("<%d>", n), a, b))
}
