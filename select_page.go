package deform

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/ecospec/go-deform/internal/ast"
)

var (
	countSourceMeta  = namedQueryMeta("_deform_cnt")
	existsSourceMeta = namedQueryMeta("_deform_exists")
)

func (q *SelectQuery[R]) countQuery() *SelectQuery[int64] {
	return q.wrappedCountOrExists(CountAll().node, countSourceMeta, false)
}

func (q *SelectQuery[R]) existsQuery() *SelectQuery[int64] {
	return q.wrappedCountOrExists(staticSQL("1"), existsSourceMeta, true)
}

func (q *SelectQuery[R]) wrappedCountOrExists(proj ast.Node, wrapperMeta Meta, limitOne bool) *SelectQuery[int64] {
	// Reuse the regular typed scan plan, executor resolution, hooks and row cleanup.
	out := (&Client{}).SelectCol(ScalarExpr[int64]{node: proj}).SelectQuery
	if q == nil {
		out.extra = &selectExtra{err: errNilQuery}
		return out
	}
	out.client = q.client
	cols := q.cols()
	var extraErr error
	e := q.extra
	if e != nil {
		extraErr = e.err
	}
	if extraErr != nil || len(cols) == 0 {
		err := extraErr
		if err == nil {
			err = fmt.Errorf("deform: SELECT requires a projection")
		}
		out.extra = &selectExtra{err: err}
		return out
	}
	if limitOne {
		out.limit, out.hasLimit = 1, true
	}
	if e != nil && len(e.ctes) > 0 {
		out.extra = &selectExtra{ctes: ast.CloneSlice(e.ctes)}
	}
	dialectName := ""
	if q.client != nil && q.client.dialect != nil {
		dialectName = q.client.dialect.Name()
	}
	hasAgg := hasAggregate(cols, dialectName)
	simple := len(q.groups) == 0 && isNoOp(q.having) && (e == nil || (!e.distinct && len(e.distinctOn) == 0 && len(e.setOps) == 0))
	if simple && !hasAgg {
		out.from, out.joins, out.where = q.from, ast.CloneSlice(q.joins), q.where
		return out
	}
	stripped := *q
	stripped.orders = nil
	stripped.hasLimit, stripped.hasOffset = false, false
	if stripped.plan != nil {
		sp := *stripped.plan
		if simple && hasAgg && !allDirectAggregateCols(cols) {
			sp.columns = []ast.Node{validatedAggregateCountNode{cols: cols}}
		} else {
			sp.columns = dedupeDerivedColumns(cols)
		}
		stripped.plan = &sp
	}
	if e != nil {
		se := *e
		se.ctes, se.lock, se.lockTables, se.lockWait, se.limitExpr, se.offsetExpr = nil, "", nil, "", nil, nil
		se.hasFetch, se.fetchCount, se.fetchWithTies = false, 0, false
		se.dedupeCols = true
		stripped.extra = &se
	}
	out.from = countSource{Meta: wrapperMeta, query: &stripped}
	return out
}

// Exists reports whether the query matches at least one row without applying pagination or ordering.
func (q *SelectQuery[R]) Exists(ctx context.Context) (bool, error) {
	_, err := q.existsQuery().readOneRow(ctx)
	if errors.Is(err, ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

type derivedAliasNode struct {
	expr      ast.Node
	alias     string
	inner     ast.Node
	origAlias string
}

func (n *derivedAliasNode) containsAggregate(d string) bool {
	return n != nil && hasAggregateNode(n.expr, d)
}

func (n *derivedAliasNode) AppendSQL(w *ast.Writer) error {
	if n == nil {
		return errNilExpr
	}
	w.Check(appendNode(w, n.expr))
	w.WriteString(" AS ")
	w.WriteValidatedIdent(n.alias)
	return nil
}

func allDirectAggregateCols(cols []ast.Node) bool {
	for _, c := range cols {
		n := unwrapProjectionNode(c)
		switch v := n.(type) {
		case *aliasNode:
			if v == nil {
				return false
			}
			n = unwrapProjectionNode(v.expr)
		case *derivedAliasNode:
			if v == nil {
				return false
			}
			n = unwrapProjectionNode(v.expr)
		}
		agg, ok := n.(*aggregateNode)
		if !ok || agg == nil {
			return false
		}
	}
	return len(cols) > 0
}

type validatedAggregateCountNode struct {
	cols []ast.Node
}

func (n validatedAggregateCountNode) AppendSQL(w *ast.Writer) error {
	if err := w.DiscardAfter(func() error { return appendSQLList(w, n.cols) }); err != nil {
		return err
	}
	w.WriteString("COUNT(*)")
	return nil
}

func unwrapProjectionNode(n ast.Node) ast.Node {
	for n != nil {
		u, ok := n.(interface{ unwrapNode() ast.Node })
		if !ok {
			break
		}
		n = u.unwrapNode()
	}
	return n
}

func projectedColInfo(n ast.Node) (name string, expr ast.Node, inner ast.Node, ok bool) {
	unwrapped := unwrapProjectionNode(n)
	switch v := unwrapped.(type) {
	case *derivedAliasNode:
		if v == nil {
			return "", n, nil, false
		}
		return v.alias, v.expr, v.inner, true
	case *aliasNode:
		if v == nil {
			return "", n, nil, false
		}
		return v.alias, v.expr, unwrapProjectionNode(v.expr), true
	case *columnMeta:
		if v == nil {
			return "", n, nil, false
		}
		if v.override != nil {
			return projectedColInfo(v.override)
		}
		return v.name, n, v, v.name != ""
	default:
		return "", n, nil, false
	}
}

func dedupeDerivedColumns(cols []ast.Node) []ast.Node {
	if len(cols) <= 1 {
		return cols
	}
	used := make(map[string]struct{}, len(cols))
	unnamed := 0
	for _, col := range cols {
		name, _, _, ok := projectedColInfo(col)
		if ok {
			used[strings.ToLower(name)] = struct{}{}
		} else {
			unnamed++
		}
	}
	seen := make(map[string]struct{}, len(cols))
	var out []ast.Node
	nextIdx := 0
	allocAlias := func() string {
		for {
			cand := fmt.Sprintf("_deform_c%d", nextIdx)
			nextIdx++
			if _, exists := used[cand]; !exists {
				used[cand] = struct{}{}
				return cand
			}
		}
	}
	ensureOut := func(upto int) {
		if out == nil {
			out = make([]ast.Node, len(cols))
			copy(out[:upto], cols[:upto])
		}
	}
	for i, col := range cols {
		name, expr, inner, ok := projectedColInfo(col)
		if ok {
			key := strings.ToLower(name)
			if _, dup := seen[key]; !dup {
				seen[key] = struct{}{}
				if out != nil {
					out[i] = col
				}
				continue
			}
			ensureOut(i)
			out[i] = &derivedAliasNode{expr: expr, alias: allocAlias(), inner: inner, origAlias: name}
			continue
		}
		// Unnamed expressions collide in MySQL derived tables (e.g. multiple literals/params or raw fragments).
		needAlias := unnamed > 1
		if !needAlias {
			if rn, isRaw := unwrapProjectionNode(col).(rawNode); isRaw {
				key := strings.ToLower(strings.TrimSpace(rn.tpl))
				if _, dup := used[key]; dup {
					needAlias = true
				}
			}
		}
		if needAlias {
			ensureOut(i)
			out[i] = &derivedAliasNode{expr: expr, alias: allocAlias(), inner: nil}
			continue
		}
		if out != nil {
			out[i] = col
		}
	}
	if out == nil {
		return cols
	}
	return out
}

func hasAggregate(cols []ast.Node, dialectName string) bool {
	for _, col := range cols {
		if hasAggregateNode(col, dialectName) {
			return true
		}
	}
	return false
}

type aggregateAware interface {
	containsAggregate(dialectName string) bool
}

func hasAggregateNode(node ast.Node, dialectName string) bool {
	node = unwrapProjectionNode(node)
	if node == nil {
		return false
	}
	if agg, ok := node.(aggregateAware); ok {
		return agg.containsAggregate(dialectName)
	}
	if agg, ok := node.(ast.AggregateAware); ok {
		return agg.ContainsAggregate(dialectName)
	}
	return false
}

func isAggregateFuncName(name string) bool {
	switch strings.ToUpper(name) {
	case "COUNT", "SUM", "AVG", "MIN", "MAX", "TOTAL",
		"STRING_AGG", "ARRAY_AGG", "GROUP_CONCAT",
		"BOOL_AND", "BOOL_OR", "EVERY", "ANY_VALUE",
		"JSON_AGG", "JSON_AGG_STRICT", "JSONB_AGG", "JSONB_AGG_STRICT",
		"JSON_OBJECT_AGG", "JSON_OBJECT_AGG_STRICT", "JSONB_OBJECT_AGG", "JSONB_OBJECT_AGG_STRICT",
		"JSON_ARRAYAGG", "JSON_OBJECTAGG",
		"JSON_GROUP_ARRAY", "JSON_GROUP_OBJECT",
		"RANGE_AGG", "RANGE_INTERSECT_AGG", "XMLAGG",
		"BIT_AND", "BIT_OR", "BIT_XOR",
		"STDDEV", "STDDEV_POP", "STDDEV_SAMP",
		"VARIANCE", "VAR_POP", "VAR_SAMP",
		"CORR", "COVAR_POP", "COVAR_SAMP",
		"REGR_AVGX", "REGR_AVGY", "REGR_COUNT", "REGR_INTERCEPT",
		"REGR_R2", "REGR_SLOPE", "REGR_SXX", "REGR_SXY", "REGR_SYY",
		"PERCENTILE_CONT", "PERCENTILE_DISC", "MEDIAN", "MODE":
		return true
	}
	return false
}

func skipRawSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r') {
		i++
	}
	return i
}

func skipBalancedParens(s string, openIdx int) int {
	depth := 1
	p := openIdx + 1
	for p < len(s) && depth > 0 {
		switch s[p] {
		case '(':
			depth++
		case ')':
			depth--
		}
		p++
	}
	return p
}

func rawHasAggregate(tpl string, args []any, dialectName string) bool {
	for _, arg := range args {
		if node, ok := arg.(ast.Node); ok && hasAggregateNode(node, dialectName) {
			return true
		}
	}
	var unquoted strings.Builder
	_ = scanRawCodeAndLiterals(tpl, dialectName, false, func(seg string) {
		unquoted.WriteString(seg)
	}, func() {
		unquoted.WriteByte(' ')
	}, func() error {
		unquoted.WriteByte(' ')
		return nil
	})
	s := unquoted.String()
	for i := 0; i < len(s); {
		if s[i] == '(' {
			// Skip scalar subqueries such as (SELECT COUNT(*) ...) or (WITH ... SELECT ...).
			p := skipRawSpace(s, i+1)
			if p < len(s) && isRawIdentStart(s[p]) {
				q := p + 1
				for q < len(s) && isRawIdentChar(s[q]) {
					q++
				}
				if strings.EqualFold(s[p:q], "SELECT") || strings.EqualFold(s[p:q], "WITH") {
					i = skipBalancedParens(s, i)
					continue
				}
			}
			i++
			continue
		}
		if !isRawIdentStart(s[i]) {
			i++
			continue
		}
		j := i + 1
		for j < len(s) && isRawIdentChar(s[j]) {
			j++
		}
		word := s[i:j]
		k := skipRawSpace(s, j)
		if k < len(s) && s[k] == '(' && isAggregateFuncName(word) {
			// Check whether optional FILTER (...) and OVER follow the call's closing parenthesis.
			p := skipRawSpace(s, skipBalancedParens(s, k))
			if p+6 <= len(s) && strings.EqualFold(s[p:p+6], "FILTER") && (p+6 == len(s) || !isRawIdentChar(s[p+6])) {
				q := skipRawSpace(s, p+6)
				if q < len(s) && s[q] == '(' {
					p = skipRawSpace(s, skipBalancedParens(s, q))
				}
			}
			if p+4 <= len(s) && strings.EqualFold(s[p:p+4], "OVER") && (p+4 == len(s) || !isRawIdentChar(s[p+4])) {
				i = j
				continue
			}
			return true
		}
		i = j
	}
	return false
}

func isRawIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

type countSource struct {
	Meta
	query ast.Node
}

func (s countSource) tableSource() TableSource { return s }

func (s countSource) AppendTableSQL(w *ast.Writer) error {
	w.WriteByte('(')
	w.Append(s.query)
	w.WriteString(") AS ")
	w.WriteValidatedIdent(s.TableAST().Name)
	return nil
}

// ToCountSQL counts the unpaged result without modifying this query.
func (q *SelectQuery[R]) ToCountSQL() (string, []any, error) { return q.countQuery().ToSQL() }
func (q *SelectQuery[R]) Count(ctx context.Context) (int64, error) {
	return q.countQuery().readOneRow(ctx)
}

type Page[R any] struct {
	Total    int64
	Items    []R
	Page     int
	PageSize int
}

func (q *SelectQuery[R]) Page(ctx context.Context, page, pageSize int) (Page[R], error) {
	result := Page[R]{Page: max(1, page), PageSize: pageSize}
	if pageSize <= 0 {
		return result, fmt.Errorf("deform: page size must be positive")
	}
	total, err := q.Count(ctx)
	result.Total = total
	if err != nil {
		return result, err
	}
	// Compare before multiplication to avoid overflow for a very large page number.
	if total == 0 || int64(result.Page-1) > (total-1)/int64(pageSize) {
		return result, nil
	}
	if result.Page-1 > int(^uint(0)>>1)/pageSize {
		return result, fmt.Errorf("deform: page offset overflows int")
	}
	result.Items, err = q.Limit(pageSize).Offset((result.Page - 1) * pageSize).All(ctx)
	return result, err
}
