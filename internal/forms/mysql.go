package forms

import "github.com/ecospec/go-deform/internal/ir"

// MySQL returns the static statement-form table for MySQL (baseline 8.4).
func MySQL() map[ir.FormID]*ir.Form {
	return FormMap([]ir.FormSpec{
		{ID: "SELECT", Place: anyP, Since: 804, Phrases: []ir.PhraseSpec{
			{Text: "DISTINCT ON", Go: "SelectQuery.DistinctOn", Verdict: ir.Unsupported, Instead: "use a window function (ROW_NUMBER) in a derived table"},
			{Text: "FETCH FIRST", Go: "SelectQuery.FetchFirst", Verdict: ir.Unsupported, Instead: "use Limit"},
			{Text: "FOR UPDATE", Go: "SelectQuery.ForUpdate", Verdict: ir.Supported},
			{Text: "FOR NO KEY UPDATE", Go: "SelectQuery.ForNoKeyUpdate", Verdict: ir.Unsupported, Instead: "use ForUpdate"},
			{Text: "FOR SHARE", Go: "SelectQuery.ForShare", Verdict: ir.Supported},
			{Text: "FOR KEY SHARE", Go: "SelectQuery.ForKeyShare", Verdict: ir.Unsupported, Instead: "use ForShare"},
			{Text: "SKIP LOCKED", Go: "RowLock.SkipLocked", Verdict: ir.Supported},
			{Text: "NOWAIT", Go: "RowLock.NoWait", Verdict: ir.Supported},
			{Text: "TABLESAMPLE", Go: "deform.TableSample", Verdict: ir.Unsupported, Instead: "use ORDER BY RAND() LIMIT n or primary-key sampling"},
			{Text: "ONLY", Go: "deform.Only", Verdict: ir.Unsupported, Instead: "remove Only"},
			{Text: "MATERIALIZED", Go: "deform.Materialized", Verdict: ir.Unsupported, Instead: "remove Materialized"},
			{Text: "FULL JOIN", Go: "SelectQuery.FullJoin", Verdict: ir.Unsupported, Instead: "emulate with LEFT JOIN UNION RIGHT JOIN"},
			{Text: "RIGHT JOIN", Go: "SelectQuery.RightJoin", Verdict: ir.Supported},
			{Text: "WITH ROLLUP", Go: "my.WithRollup", Verdict: ir.Supported},
		}},
		{ID: "UNION", Place: anyP, Since: 804},
		{ID: "UNION ALL", Place: anyP, Since: 804},
		{ID: "INTERSECT", Place: anyP, Since: 804},
		{ID: "INTERSECT ALL", Place: anyP, Since: 804},
		{ID: "EXCEPT", Place: anyP, Since: 804},
		{ID: "EXCEPT ALL", Place: anyP, Since: 804},
		{ID: "INSERT", Place: anyP, Since: 804, Phrases: []ir.PhraseSpec{
			{Text: "ON CONFLICT", Go: "InsertQuery.OnConflict", Verdict: ir.Unsupported, Instead: "use OnDuplicateKeyUpdate"},
			{Text: "ON DUPLICATE KEY UPDATE", Go: "InsertQuery.OnDuplicateKeyUpdate", Verdict: ir.Supported},
			{Text: "RETURNING", Go: "InsertQuery.Returning", Verdict: ir.Unsupported, Instead: "use Result.LastInsertId after checking RowsAffected"},
			{Text: "IGNORE", Go: "my.Ignore", Verdict: ir.Supported},
		}},
		{ID: "UPDATE", Place: anyP, Since: 804, Phrases: []ir.PhraseSpec{
			{Text: "RETURNING", Go: "UpdateQuery.Returning", Verdict: ir.Unsupported, Instead: "select the updated rows inside the same transaction"},
			{Text: "IGNORE", Go: "my.Ignore", Verdict: ir.Supported},
		}},
		{ID: "DELETE", Place: anyP, Since: 804, Phrases: []ir.PhraseSpec{
			{Text: "RETURNING", Go: "DeleteQuery.Returning", Verdict: ir.Unsupported, Instead: "select rows before deleting inside the same transaction"},
			{Text: "IGNORE", Go: "my.Ignore", Verdict: ir.Supported},
		}},
		{ID: "MERGE", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "use Insert(...).OnDuplicateKeyUpdate() or explicit Update/Insert"}}},
		{ID: "TRUNCATE", Place: noTx, Commits: true, Since: 804},
		{ID: "CREATE TABLE", Place: noTx, Commits: true, Since: 804, Phrases: []ir.PhraseSpec{
			{Text: "IF NOT EXISTS", Go: "CreateTableStmt.IfNotExists", Verdict: ir.Supported},
		}},
		{ID: "CREATE TABLE AS", Place: noTx, Commits: true, Since: 804},
		{ID: "DROP TABLE", Place: noTx, Commits: true, Since: 804, Phrases: []ir.PhraseSpec{
			{Text: "CASCADE", Go: "DropStmt.Cascade", Verdict: ir.Ignored, Instead: "drop the dependent objects yourself"},
		}},
		{ID: "ALTER TABLE", Place: noTx, Commits: true, Since: 804},
		{ID: "ALTER TABLE ADD PARTITION", Place: noTx, Commits: true, Since: 804},
		{ID: "ALTER TABLE DROP PARTITION", Place: noTx, Commits: true, Since: 804},
		{ID: "ALTER TABLE TRUNCATE PARTITION", Place: noTx, Commits: true, Since: 804},
		{ID: "ALTER TABLE REORGANIZE PARTITION", Place: noTx, Commits: true, Since: 804},
		{ID: "RENAME TABLE", Place: noTx, Commits: true, Since: 804},
		{ID: "CREATE INDEX", Place: noTx, Commits: true, Since: 804, Phrases: []ir.PhraseSpec{
			{Text: "IF NOT EXISTS", Go: "CreateIndexStmt.IfNotExists", Verdict: ir.Unsupported, Instead: "use CreateAll(...).IfNotExists()"},
			{Text: "CONCURRENTLY", Go: "CreateIndexStmt.Concurrently", Verdict: ir.Unsupported, Instead: "use my.Algorithm(\"INPLACE\") and my.Lock(\"NONE\")"},
			{Text: "INCLUDE", Go: "IndexSpec.Include", Verdict: ir.Unsupported, Instead: "append columns to the index key"},
		}},
		{ID: "DROP INDEX", Place: noTx, Commits: true, Since: 804},
		{ID: "CREATE VIEW", Place: noTx, Commits: true, Since: 804},
		{ID: "DROP VIEW", Place: noTx, Commits: true, Since: 804},
		{ID: "RENAME VIEW", Place: noTx, Commits: true, Since: 804},
		{ID: "CREATE TRIGGER", Place: noTx, Commits: true, Since: 804},
		{ID: "DROP TRIGGER", Place: noTx, Commits: true, Since: 804},
		{ID: "CREATE SCHEMA", Place: noTx, Commits: true, Since: 804},
		{ID: "DROP SCHEMA", Place: noTx, Commits: true, Since: 804},
		{ID: "CREATE DATABASE", Place: noTx, Commits: true, Since: 804},
		{ID: "DROP DATABASE", Place: noTx, Commits: true, Since: 804},
		{ID: "CREATE ROLE", Place: noTx, Commits: true, Since: 804},
		{ID: "DROP ROLE", Place: noTx, Commits: true, Since: 804},
		{ID: "GRANT", Place: noTx, Commits: true, Since: 804},
		{ID: "REVOKE", Place: noTx, Commits: true, Since: 804},
		{ID: "EXPLAIN", Place: anyP, Since: 804},
		{ID: "ANALYZE TABLE", Place: noTx, Commits: true, Since: 804},
		{ID: "CHECK TABLE", Place: noTx, Commits: true, Since: 804},
		{ID: "OPTIMIZE TABLE", Place: noTx, Commits: true, Since: 804},
		{ID: "KILL", Place: anyP, Since: 804},
		{ID: "SET SESSION", Place: onlyC, Since: 804},
		{ID: "LOCK TABLES", Place: onlyC, Since: 804},
		{ID: "UNLOCK TABLES", Place: onlyC, Since: 804},
		{ID: "COPY FROM", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "use InsertBatch with slices.Chunk or my.JSONTableRows"}}},
		{ID: "RAW", Place: anyP, Since: 804},
	})
}

// MySQLSpellings lists MySQL's documented automatic rewrites (Ch. 6 §2.2–2.3).
func MySQLSpellings() []ir.Spelling {
	return []ir.Spelling{
		{Op: ir.OpIsDistinctFrom, Text: "NOT (a <=> b)", Condition: "IsDistinctFrom / IsNotDistinctFrom"},
		{Op: ir.OpAggFilter, Text: "SUM(CASE WHEN c THEN x END)", Condition: "Filter(c) on supported aggregates"},
		{Op: ir.OpNullsLast, Text: "(x IS NULL) ASC, x ASC", Condition: "NullsFirst / NullsLast when non-default"},
		{Op: ir.OpJSONSet, Text: "JSON_SET(doc, path, CAST(? AS JSON))", Condition: "JSONSet / JSONSetExpr"},
		{Op: ir.OpJSONRemove, Text: "JSON_REMOVE(doc, path)", Condition: "JSONRemove"},
		{Op: ir.OpJSONContains, Text: "JSON_CONTAINS(doc, CAST(? AS JSON))", Condition: "Contains"},
		{Op: ir.OpJSONRows, Text: "COALESCE(JSON_ARRAYAGG(JSON_ARRAY(...)), JSON_ARRAY())", Condition: "JSONRows"},
		{Op: ir.OpIntDiv, Text: "a DIV b", Condition: "IntDiv"},
		{Op: ir.OpKeysetAfter, Text: "expanded OR/AND predicates", Condition: "Keyset.After"},
	}
}
