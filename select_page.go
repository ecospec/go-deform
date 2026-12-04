package deform

import (
	"context"
	"fmt"

	"github.com/ecospec/go-deform/internal/ast"
)

func (q *SelectQuery[R]) countQuery() *SelectQuery[int64] {
	// Reuse the regular typed scan plan, executor resolution, hooks and row cleanup.
	count := (&Client{}).SelectCol(CountAll()).SelectQuery
	count.client = q.client
	e := q.extra
	if len(q.groups) == 0 && isNoOp(q.having) && (e == nil || (!e.distinct && len(e.distinctOn) == 0 && len(e.setOps) == 0)) {
		count.from, count.joins, count.where = q.from, ast.CloneSlice(q.joins), q.where
		if e != nil && len(e.ctes) > 0 {
			count.extra = &selectExtra{ctes: ast.CloneSlice(e.ctes)}
		}
		return count
	}
	if e != nil && len(e.ctes) > 0 {
		count.extra = &selectExtra{ctes: ast.CloneSlice(e.ctes)}
	}
	stripped := *q
	stripped.orders = nil
	stripped.hasLimit, stripped.hasOffset = false, false
	if e != nil {
		se := *e
		se.ctes, se.lock, se.limitExpr, se.offsetExpr = nil, "", nil, nil
		stripped.extra = &se
	}
	count.from = countSource{Meta: namedQueryMeta("_deform_cnt"), query: &stripped}
	return count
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
	w.Dialect().WriteIdent(w, s.TableAST().Name)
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
