package deform

import (
	"context"
	"time"
)

// Hook runs before a statement; the function it returns runs after it. A hook sees the statement only. It has no client,
// so it cannot send one or call AfterCommit.
type Hook interface {
	Before(ctx context.Context, info *HookInfo) (context.Context, func(HookResult))
}

// HookInfo describes the statement about to run.
type HookInfo struct {
	Operation                   OperationKind
	Dialect, Schema, Table, SQL string
	Args                        []any
	InTx                        bool
	Name                        string   // from db.Named
	Reads                       []string // relations read
	Targets                     []string // relations written
	Writes                      bool     // the statement changes data or structure
	Places                      Place    // where the statement may run
}

// HookResult describes the outcome.
type HookResult struct {
	Rows     int64
	Err      error
	Expected bool          // true for expected rejections logged at Info (e.g. SQLite BEGIN probe code 1, Script.IfNotExists ObjectExists skip)
	Duration time.Duration // until the last row was read
	FirstRow time.Duration // until the first row arrived; 0 without rows
}

// OperationKind is the leading keywords of a statement; DDL uses e.g. "CREATE TABLE".
type OperationKind string

const (
	OpSelect     OperationKind = "SELECT"
	OpInsert     OperationKind = "INSERT"
	OpUpdate     OperationKind = "UPDATE"
	OpDelete     OperationKind = "DELETE"
	OpMerge      OperationKind = "MERGE"
	OpTruncate   OperationKind = "TRUNCATE"
	OpTxBegin    OperationKind = "BEGIN"
	OpTxCommit   OperationKind = "COMMIT"
	OpTxRollback OperationKind = "ROLLBACK"
	OpSavepoint  OperationKind = "SAVEPOINT"
)
