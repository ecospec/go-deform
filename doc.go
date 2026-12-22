// Package deform is a type-safe SQL builder and row mapper for Go 1.27+.
//
// Tables are declared once as structs of typed columns with [NewTable]. Queries
// are immutable builders whose projections are plain Go functions:
// [Client.Select] calls the function once to plan the columns, then once per
// row to construct the result from typed scan slots. No reflection or unsafe
// code runs while building queries or scanning rows.
//
// SQL is rendered by a [dialect.Dialect] (PostgreSQL, MySQL, SQLite) and
// executed through [NewSQLClient] (database/sql) or [NewClient] (any [Executor]).
// Transactions propagate through context.Context with [Client.WithinTx],
// [Client.Savepoint], [Client.BeginTx], and [DetachTx].
package deform
