package pg

import (
	"fmt"
	"math"
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// TSConfig emits a validated regconfig literal cast ('name'::regconfig),
// accepting either an identifier (e.g. "english") or schema-qualified ("pg_catalog.english").
func TSConfig(name string) deform.ScalarExpr[string] {
	s := strings.TrimSpace(name)
	if s == "" || strings.IndexByte(s, 0) >= 0 {
		return errorExpr[string](fmt.Errorf("pg: invalid TSConfig name %q", name))
	}
	parts := strings.Split(s, ".")
	if len(parts) > 2 {
		return errorExpr[string](fmt.Errorf("pg: invalid TSConfig name %q", name))
	}
	for _, p := range parts {
		if !isValidUnquotedTypeIdent(p) {
			return errorExpr[string](fmt.Errorf("pg: invalid TSConfig identifier %q", name))
		}
	}
	return deform.ExprFromNode[string](&customASTNode{
		kind:         "ts_config",
		key:          s,
		operandParen: true,
		appendFn: func(w *ast.Writer) error {
			if err := ast.WriteSingleQuotedLiteral(w, s); err != nil {
				return err
			}
			w.WriteString("::regconfig")
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// Full-Text Search Functions
// ---------------------------------------------------------------------------

func ToTSVector(doc deform.Expr[string]) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("TO_TSVECTOR", unwrapExpr(doc))
}

func ToTSVectorCfg(cfg deform.Node, doc deform.Expr[string]) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("TO_TSVECTOR", sanitizeASTNode(cfg), unwrapExpr(doc))
}

func ToTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("TO_TSQUERY", unwrapExpr(q))
}

func ToTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("TO_TSQUERY", sanitizeASTNode(cfg), unwrapExpr(q))
}

func PlaintoTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("PLAINTO_TSQUERY", unwrapExpr(q))
}

func PlaintoTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("PLAINTO_TSQUERY", sanitizeASTNode(cfg), unwrapExpr(q))
}

func PhrasetoTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("PHRASETO_TSQUERY", unwrapExpr(q))
}

func PhrasetoTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("PHRASETO_TSQUERY", sanitizeASTNode(cfg), unwrapExpr(q))
}

func WebsearchToTSQuery(q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("WEBSEARCH_TO_TSQUERY", unwrapExpr(q))
}

func WebsearchToTSQueryCfg(cfg deform.Node, q deform.Expr[string]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("WEBSEARCH_TO_TSQUERY", sanitizeASTNode(cfg), unwrapExpr(q))
}

func TSVectorToArray(vec deform.Expr[TSVector]) deform.ScalarExpr[Array[string]] {
	return funcExpr[Array[string]]("TSVECTOR_TO_ARRAY", unwrapExpr(vec))
}

func ArrayToTSVector(arr deform.Expr[Array[string]]) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("ARRAY_TO_TSVECTOR", unwrapExpr(arr))
}

// SetWeight emits SETWEIGHT(vec, 'A'|'B'|'C'|'D' [, lexemes]).
func SetWeight(vec deform.Expr[TSVector], weight string, lexemes ...deform.Expr[Array[string]]) deform.ScalarExpr[TSVector] {
	if len(lexemes) > 1 {
		return errorExpr[TSVector](fmt.Errorf("pg: SetWeight accepts at most 1 lexemes array argument"))
	}
	wUpper := strings.ToUpper(strings.TrimSpace(weight))
	switch wUpper {
	case "A", "B", "C", "D":
	default:
		return errorExpr[TSVector](fmt.Errorf("pg: invalid SetWeight label %q (must be A, B, C, or D)", weight))
	}
	args := []ast.Node{unwrapExpr(vec), quotedLitNode(wUpper)}
	if len(lexemes) == 1 {
		args = append(args, unwrapExpr(lexemes[0]))
	}
	return funcExpr[TSVector]("SETWEIGHT", args...)
}

func StripTSVector(vec deform.Expr[TSVector]) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("STRIP", unwrapExpr(vec))
}

func TSDelete(vec deform.Expr[TSVector], lexeme deform.Node) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("TS_DELETE", unwrapExpr(vec), sanitizeASTNode(lexeme))
}

func TSFilter(vec deform.Expr[TSVector], weights deform.Expr[Array[string]]) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("TS_FILTER", unwrapExpr(vec), unwrapExpr(weights))
}

func TSHeadline(doc deform.Expr[string], q deform.Expr[TSQuery], opts ...deform.Node) deform.ScalarExpr[string] {
	if len(opts) > 1 {
		return errorExpr[string](fmt.Errorf("pg: TSHeadline accepts at most 1 options argument"))
	}
	args := []ast.Node{unwrapExpr(doc), unwrapExpr(q)}
	if len(opts) == 1 {
		args = append(args, sanitizeASTNode(opts[0]))
	}
	return funcExpr[string]("TS_HEADLINE", args...)
}

func TSHeadlineCfg(cfg deform.Node, doc deform.Expr[string], q deform.Expr[TSQuery], opts ...deform.Node) deform.ScalarExpr[string] {
	if len(opts) > 1 {
		return errorExpr[string](fmt.Errorf("pg: TSHeadlineCfg accepts at most 1 options argument"))
	}
	args := []ast.Node{sanitizeASTNode(cfg), unwrapExpr(doc), unwrapExpr(q)}
	if len(opts) == 1 {
		args = append(args, sanitizeASTNode(opts[0]))
	}
	return funcExpr[string]("TS_HEADLINE", args...)
}

func TSRank(vec deform.Expr[TSVector], q deform.Expr[TSQuery], extra ...deform.Node) deform.ScalarExpr[float64] {
	if len(extra) > 1 {
		return errorExpr[float64](fmt.Errorf("pg: TSRank accepts at most 1 normalization argument"))
	}
	args := []ast.Node{unwrapExpr(vec), unwrapExpr(q)}
	for _, e := range extra {
		args = append(args, sanitizeASTNode(e))
	}
	return funcExpr[float64]("TS_RANK", args...)
}

func TSRankWeights(weights deform.Expr[Array[float32]], vec deform.Expr[TSVector], q deform.Expr[TSQuery], extra ...deform.Node) deform.ScalarExpr[float64] {
	if len(extra) > 1 {
		return errorExpr[float64](fmt.Errorf("pg: TSRankWeights accepts at most 1 normalization argument"))
	}
	args := []ast.Node{unwrapExpr(weights), unwrapExpr(vec), unwrapExpr(q)}
	for _, e := range extra {
		args = append(args, sanitizeASTNode(e))
	}
	return funcExpr[float64]("TS_RANK", args...)
}

func TSRankCD(vec deform.Expr[TSVector], q deform.Expr[TSQuery], extra ...deform.Node) deform.ScalarExpr[float64] {
	if len(extra) > 1 {
		return errorExpr[float64](fmt.Errorf("pg: TSRankCD accepts at most 1 normalization argument"))
	}
	args := []ast.Node{unwrapExpr(vec), unwrapExpr(q)}
	for _, e := range extra {
		args = append(args, sanitizeASTNode(e))
	}
	return funcExpr[float64]("TS_RANK_CD", args...)
}

func TSRewrite(q, target, substitute deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("TS_REWRITE", unwrapExpr(q), unwrapExpr(target), unwrapExpr(substitute))
}

func NumNode(q deform.Expr[TSQuery]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("NUMNODE", unwrapExpr(q))
}

func QueryTree(q deform.Expr[TSQuery]) deform.ScalarExpr[string] {
	return funcExpr[string]("QUERYTREE", unwrapExpr(q))
}

func GetCurrentTSConfig() deform.ScalarExpr[string] {
	return funcExpr[string]("GET_CURRENT_TS_CONFIG")
}

func JSONToTSVector(doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("JSON_TO_TSVECTOR", sanitizeASTNode(doc), sanitizeASTNode(filter))
}

func JSONToTSVectorCfg(cfg, doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("JSON_TO_TSVECTOR", sanitizeASTNode(cfg), sanitizeASTNode(doc), sanitizeASTNode(filter))
}

func JSONBToTSVector(doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("JSONB_TO_TSVECTOR", sanitizeASTNode(doc), sanitizeASTNode(filter))
}

func JSONBToTSVectorCfg(cfg, doc deform.Node, filter deform.Node) deform.ScalarExpr[TSVector] {
	return funcExpr[TSVector]("JSONB_TO_TSVECTOR", sanitizeASTNode(cfg), sanitizeASTNode(doc), sanitizeASTNode(filter))
}

// ---------------------------------------------------------------------------
// Full-Text Search Operators
// ---------------------------------------------------------------------------

func TSMatches(vec deform.Expr[TSVector], q deform.Expr[TSQuery]) deform.BoolExpr {
	return boolOpExpr("@@", unwrapExpr(vec), unwrapExpr(q))
}

func TSConcat(a, b deform.Expr[TSVector]) deform.ScalarExpr[TSVector] {
	return opExpr[TSVector]("||", unwrapExpr(a), unwrapExpr(b))
}

func TSAnd(a, b deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return opExpr[TSQuery]("&&", unwrapExpr(a), unwrapExpr(b))
}

func TSOr(a, b deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return opExpr[TSQuery]("||", unwrapExpr(a), unwrapExpr(b))
}

func TSNot(q deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return prefixOpExpr[TSQuery]("!! ", unwrapExpr(q))
}

// TSFollowedBy composes two tsquery expressions as an adjacent phrase query (TSQUERY_PHRASE(a, b)).
func TSFollowedBy(a, b deform.Expr[TSQuery]) deform.ScalarExpr[TSQuery] {
	return funcExpr[TSQuery]("TSQUERY_PHRASE", unwrapExpr(a), unwrapExpr(b))
}

// TSDistance composes two tsquery expressions separated by n words (TSQUERY_PHRASE(a, b, n)).
func TSDistance(a, b deform.Expr[TSQuery], n int) deform.ScalarExpr[TSQuery] {
	if n < 0 || int64(n) > math.MaxInt32 {
		return errorExpr[TSQuery](fmt.Errorf("pg: TSDistance distance %d out of int32 range", n))
	}
	return funcExpr[TSQuery]("TSQUERY_PHRASE", unwrapExpr(a), unwrapExpr(b), valNode(int32(n)))
}
