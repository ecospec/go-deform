package pg

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ir"
)

// ExplainFormatType enumerates valid PostgreSQL EXPLAIN FORMAT values.
type ExplainFormatType string

const (
	// ExplainFormatText writes FORMAT TEXT.
	ExplainFormatText ExplainFormatType = "TEXT"
	// ExplainFormatXML writes FORMAT XML.
	ExplainFormatXML ExplainFormatType = "XML"
	// ExplainFormatJSON writes FORMAT JSON.
	ExplainFormatJSON ExplainFormatType = "JSON"
	// ExplainFormatYAML writes FORMAT YAML.
	ExplainFormatYAML ExplainFormatType = "YAML"
)

type explainConfig struct {
	options []string
	err     error
}

// ExplainOption configures PostgreSQL EXPLAIN options.
type ExplainOption func(*explainConfig)

func explainWord(format string, args ...any) ExplainOption {
	return func(c *explainConfig) { c.options = append(c.options, fmt.Sprintf(format, args...)) }
}

func explainChoice(option, value string, allowed ...string) ExplainOption {
	return func(c *explainConfig) {
		upper := strings.ToUpper(strings.TrimSpace(value))
		if !slices.Contains(allowed, upper) {
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid EXPLAIN %s %q", option, value)
			}
			return
		}
		c.options = append(c.options, option+" "+upper)
	}
}

// ExplainAnalyze writes ANALYZE: the statement really runs.
func ExplainAnalyze() ExplainOption { return explainWord("ANALYZE") }

// ExplainAnalyzeBool writes ANALYZE on.
func ExplainAnalyzeBool(on bool) ExplainOption { return explainWord("ANALYZE %t", on) }

// ExplainVerbose writes VERBOSE.
func ExplainVerbose() ExplainOption { return explainWord("VERBOSE") }

// ExplainCosts writes COSTS on.
func ExplainCosts(on bool) ExplainOption { return explainWord("COSTS %t", on) }

// ExplainSettings writes SETTINGS.
func ExplainSettings() ExplainOption { return explainWord("SETTINGS") }

// ExplainGenericPlan writes GENERIC_PLAN: the plan for parameters that have no value yet. When values are sent along,
// the server plans for them and does not say so. A statement with parameters is therefore refused with ErrShape by every
// method that would send it; send the text of ToSQL without arguments and with the simple protocol of the driver.
func ExplainGenericPlan() ExplainOption { return explainWord("GENERIC_PLAN") }

// ExplainBuffers writes BUFFERS.
func ExplainBuffers() ExplainOption { return explainWord("BUFFERS") }

// ExplainSerialize emits SERIALIZE NONE|TEXT|BINARY (PostgreSQL 17+).
func ExplainSerialize(mode string) ExplainOption {
	return explainChoice("SERIALIZE", mode, "NONE", "TEXT", "BINARY")
}

// ExplainWAL writes WAL.
func ExplainWAL() ExplainOption { return explainWord("WAL") }

// ExplainTiming writes TIMING on.
func ExplainTiming(on bool) ExplainOption { return explainWord("TIMING %t", on) }

// ExplainSummary writes SUMMARY on.
func ExplainSummary(on bool) ExplainOption { return explainWord("SUMMARY %t", on) }

// ExplainMemory emits MEMORY (PostgreSQL 17+).
func ExplainMemory() ExplainOption { return explainWord("MEMORY") }

// ExplainFormat writes FORMAT format.
func ExplainFormat(format ExplainFormatType) ExplainOption {
	return explainChoice("FORMAT", string(format), "TEXT", "XML", "JSON", "YAML")
}

// ExplainTarget is implemented by any query builder that compiles to SQL.
type ExplainTarget interface {
	ToSQL() (string, []any, error)
}

type planLines = deform.RowsOf[string]

// ExplainQuery is EXPLAIN of one statement: db.All reads it, one string per line of the plan.
type ExplainQuery struct{ planLines }

// Explain writes EXPLAIN (opts) target: db.All(ctx, pg.Explain(q, pg.ExplainAnalyze())). The kind of the target is not
// checked: the server refuses what EXPLAIN does not take. A statement of deform that writes counts as a write only when
// ANALYZE is on, because without it nothing runs. The text of a builder from outside deform is not looked at, not even for
// a second statement after a semicolon.
func Explain(target ExplainTarget, opts ...ExplainOption) *ExplainQuery {
	c := db.Clause("STATEMENT")
	var client any
	if s, ok := target.(deform.Statement); ok {
		inner := ir.OpenStmt(s.IRStmt())
		c.Stmts = []*ir.Stmt{inner}
		if inner != nil {
			client = inner.Client
		}
	} else { // a builder from outside: its text and arguments are taken when the statement is rendered
		n := db.Keyword("")
		n.SetVal(target)
		c.Nodes = []*ir.Node{n}
	}
	return explain(c, client, opts)
}

// ExplainNode writes EXPLAIN (opts) followed by a raw expression, such as deform.Raw with a whole statement. The kind of the
// statement is not checked; the text follows the rules of every raw fragment, so it holds no semicolon.
//
// With ANALYZE, CREATE TABLE … AS, SELECT … INTO and CREATE MATERIALIZED VIEW really create their object, and PostgreSQL
// lets them do so in a read-only transaction too. Leave ANALYZE out, or send them in a transaction that you roll back.
func ExplainNode(n deform.Node, opts ...ExplainOption) *ExplainQuery {
	return explain(db.Clause("STATEMENT", n), nil, opts)
}

func explain(target ir.Clause, client any, opts []ExplainOption) *ExplainQuery {
	var c explainConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&c)
		}
	}
	s := db.Stmt("EXPLAIN", target)
	s.Client = client
	s.Err = c.err
	for _, o := range c.options {
		s = s.With(db.Clause("OPTION", db.Keyword(o)))
	}
	return &ExplainQuery{deform.IRRowsFromStmt(s, func(r *deform.Row) string {
		return r.Get(deform.Field[string]("QUERY PLAN"))
	})}
}

// ToSQL returns the SQL text and its arguments without running anything.
func (q *ExplainQuery) ToSQL() (string, []any, error) {
	if q == nil || q.planLines == nil {
		return "", nil, deform.ErrShape
	}
	return q.planLines.(interface{ ToSQL() (string, []any, error) }).ToSQL()
}
