package my

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ir"
)

// ExplainFormatType is a format of EXPLAIN that gives the plan as one text column.
type ExplainFormatType string

const (
	// ExplainFormatJSON writes FORMAT=JSON.
	ExplainFormatJSON ExplainFormatType = "JSON"
	// ExplainFormatTree writes FORMAT=TREE.
	ExplainFormatTree ExplainFormatType = "TREE"
)

// ExplainOption is an option of Explain.
type ExplainOption func(*ir.Stmt) *ir.Stmt

func explainOption(phrase string) ExplainOption {
	return func(s *ir.Stmt) *ir.Stmt { return s.With(db.Clause(phrase)) }
}

// ExplainAnalyze writes ANALYZE: the query really runs. Of a statement that writes, only the part that reads runs. An
// UPDATE or DELETE of one table has no such part unless it uses IN (query), and the plan is then only
// "<not executable by iterator executor>".
func ExplainAnalyze() ExplainOption { return explainOption("ANALYZE") }

// ExplainFormat writes FORMAT=format.
func ExplainFormat(format ExplainFormatType) ExplainOption {
	return explainOption("FORMAT=" + string(format))
}

// Explain writes EXPLAIN opts q: db.All(ctx, my.Explain(q, my.ExplainAnalyze())) gives the plan as text. It needs
// ExplainAnalyze or ExplainFormat, because the default format differs between versions and is not text. A
// statement that writes counts as a write only with ExplainAnalyze. Without it deform sends the statement in a read-only
// transaction too, and MySQL itself refuses it with error 1792. ToSQL reports ErrShape for any statement but a query or
// a write.
func Explain(q deform.Statement, opts ...ExplainOption) deform.RowsOf[string] {
	s := db.Stmt("EXPLAIN", db.Clause("STATEMENT", q))
	for _, opt := range opts {
		s = opt(s)
	}
	return deform.IRRowsFromStmt(s, func(r *deform.Row) string { return r.Get(deform.Field[string]("EXPLAIN")) })
}
