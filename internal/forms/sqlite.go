package forms

import "github.com/ecospec/go-deform/internal/ir"

// SQLite returns the static statement-form table for SQLite (baseline 3.45).
func SQLite() map[ir.FormID]*ir.Form {
	return FormMap([]ir.FormSpec{
		{ID: "SELECT", Place: anyP, Since: 34500, Phrases: []ir.PhraseSpec{
			{Text: "DISTINCT ON", Go: "SelectQuery.DistinctOn", Verdict: ir.Unsupported, Instead: "use a window function (ROW_NUMBER) in a derived table"},
			{Text: "FETCH FIRST", Go: "SelectQuery.FetchFirst", Verdict: ir.Unsupported, Instead: "use Limit"},
			{Text: "FOR UPDATE", Go: "SelectQuery.ForUpdate", Verdict: ir.Unsupported, Instead: "use lite.WithImmediate() on WithinTx"},
			{Text: "FOR NO KEY UPDATE", Go: "SelectQuery.ForNoKeyUpdate", Verdict: ir.Unsupported, Instead: "use lite.WithImmediate() on WithinTx"},
			{Text: "FOR SHARE", Go: "SelectQuery.ForShare", Verdict: ir.Unsupported, Instead: "use a read transaction"},
			{Text: "FOR KEY SHARE", Go: "SelectQuery.ForKeyShare", Verdict: ir.Unsupported, Instead: "use a read transaction"},
			{Text: "SKIP LOCKED", Go: "RowLock.SkipLocked", Verdict: ir.Unsupported, Instead: "not supported by SQLite"},
			{Text: "NOWAIT", Go: "RowLock.NoWait", Verdict: ir.Unsupported, Instead: "use busy_timeout"},
			{Text: "TABLESAMPLE", Go: "deform.TableSample", Verdict: ir.Unsupported, Instead: "use ORDER BY RANDOM() LIMIT n"},
			{Text: "ONLY", Go: "deform.Only", Verdict: ir.Unsupported, Instead: "remove Only"},
			{Text: "MATERIALIZED", Go: "deform.Materialized", Verdict: ir.Supported},
			{Text: "FULL JOIN", Go: "SelectQuery.FullJoin", Verdict: ir.Supported},
			{Text: "RIGHT JOIN", Go: "SelectQuery.RightJoin", Verdict: ir.Supported},
		}},
		{ID: "UNION", Place: anyP, Since: 34500},
		{ID: "UNION ALL", Place: anyP, Since: 34500},
		{ID: "INTERSECT", Place: anyP, Since: 34500},
		{ID: "INTERSECT ALL", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "use Intersect or window counting"}}},
		{ID: "EXCEPT", Place: anyP, Since: 34500},
		{ID: "EXCEPT ALL", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "use Except or window counting"}}},
		{ID: "INSERT", Place: anyP, Since: 34500, Phrases: []ir.PhraseSpec{
			{Text: "ON CONFLICT", Go: "InsertQuery.OnConflict", Verdict: ir.Supported},
			{Text: "RETURNING", Go: "InsertQuery.Returning", Verdict: ir.Supported},
			{Text: "DEFAULT VALUES", Go: "InsertQuery.DefaultValues", Verdict: ir.Supported},
			{Text: "ON DUPLICATE KEY UPDATE", Go: "InsertQuery.OnDuplicateKeyUpdate", Verdict: ir.Unsupported, Instead: "use OnConflict"},
		}},
		{ID: "UPDATE", Place: anyP, Since: 34500, Phrases: []ir.PhraseSpec{
			{Text: "RETURNING", Go: "UpdateQuery.Returning", Verdict: ir.Supported},
			{Text: "FROM", Go: "UpdateQuery.From", Verdict: ir.Supported},
		}},
		{ID: "DELETE", Place: anyP, Since: 34500, Phrases: []ir.PhraseSpec{
			{Text: "RETURNING", Go: "DeleteQuery.Returning", Verdict: ir.Supported},
			{Text: "USING", Go: "DeleteQuery.Using", Verdict: ir.Unsupported, Instead: "use Where(col.In(subquery))"},
		}},
		{ID: "MERGE", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "use Insert(...).OnConflict(...) or explicit Update/Insert"}}},
		{ID: "TRUNCATE", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "use Delete(T).AllowGlobal()"}}},
		{ID: "CREATE TABLE", Place: anyP, Since: 34500},
		{ID: "CREATE TABLE AS", Place: anyP, Since: 34500},
		{ID: "DROP TABLE", Place: anyP, Since: 34500},
		{ID: "ALTER TABLE", Place: anyP, Since: 34500},
		{ID: "RENAME TABLE", Place: anyP, Since: 34500},
		{ID: "CREATE INDEX", Place: anyP, Since: 34500, Phrases: []ir.PhraseSpec{
			{Text: "CONCURRENTLY", Go: "CreateIndexStmt.Concurrently", Verdict: ir.Unsupported, Instead: "remove Concurrently"},
			{Text: "INCLUDE", Go: "IndexSpec.Include", Verdict: ir.Unsupported, Instead: "append columns to the index key"},
		}},
		{ID: "DROP INDEX", Place: anyP, Since: 34500},
		{ID: "CREATE VIEW", Place: anyP, Since: 34500},
		{ID: "DROP VIEW", Place: anyP, Since: 34500},
		{ID: "RENAME VIEW", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "drop and recreate the view"}}},
		{ID: "CREATE TRIGGER", Place: anyP, Since: 34500},
		{ID: "DROP TRIGGER", Place: anyP, Since: 34500},
		{ID: "CREATE VIRTUAL TABLE", Place: anyP, Since: 34500},
		{ID: "EXPLAIN", Place: anyP, Since: 34500},
		{ID: "VACUUM", Place: noTx, Since: 34500},
		{ID: "VACUUM INTO", Place: noTx, Since: 34500},
		{ID: "ANALYZE", Place: anyP, Since: 34500},
		{ID: "PRAGMA", Place: onlyC, Since: 34500},
		{ID: "ATTACH DATABASE", Place: onlyC, Since: 34500},
		{ID: "DETACH DATABASE", Place: onlyC, Since: 34500},
		{ID: "COPY FROM", Place: anyP, Phrases: []ir.PhraseSpec{{Verdict: ir.Unsupported, Instead: "use InsertBatch with slices.Chunk"}}},
		{ID: "RAW", Place: anyP, Since: 34500},
	})
}

// SQLiteSpellings lists SQLite's documented automatic rewrites (Ch. 6 §2.2–2.3).
func SQLiteSpellings() []ir.Spelling {
	return []ir.Spelling{
		{Op: ir.OpJSONSet, Text: "json_set(doc, path, json(?))", Condition: "JSONSet / JSONSetExpr"},
		{Op: ir.OpJSONRemove, Text: "json_remove(doc, path)", Condition: "JSONRemove"},
		{Op: ir.OpJSONRows, Text: "COALESCE(json_group_array(json_array(...)), json_array())", Condition: "JSONRows"},
		{Op: ir.OpIntDiv, Text: "CAST(a / b AS INTEGER)", Condition: "IntDiv"},
		{Op: ir.OpDiv, Text: "CAST(x AS REAL) / y", Condition: "decimal Div left operand"},
		{Op: ir.OpKeysetAfter, Text: "(a, b) > (?, ?)", Condition: "Keyset.After same direction all non-null"},
	}
}
