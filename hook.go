package deform

import "context"

type OperationKind string

const (
	OpSelect     OperationKind = "SELECT"
	OpInsert     OperationKind = "INSERT"
	OpUpdate     OperationKind = "UPDATE"
	OpDelete     OperationKind = "DELETE"
	OpTxBegin    OperationKind = "BEGIN"
	OpTxCommit   OperationKind = "COMMIT"
	OpTxRollback OperationKind = "ROLLBACK"
	OpSavepoint  OperationKind = "SAVEPOINT"
)

type HookInfo struct {
	Operation                   OperationKind
	Dialect, Schema, Table, SQL string
	Args                        []any
	InTx                        bool
}

type HookResult struct {
	Rows int64
	Err  error
}

type Hook interface {
	Before(ctx context.Context, info *HookInfo) (context.Context, func(HookResult))
}

func runHooks(ctx context.Context, hooks []Hook, info *HookInfo) (context.Context, func(HookResult)) {
	after := make([]func(HookResult), 0, len(hooks))
	for _, hook := range hooks {
		var done func(HookResult)
		ctx, done = hook.Before(ctx, info)
		if done != nil {
			after = append(after, done)
		}
	}
	return ctx, func(result HookResult) {
		for i := len(after) - 1; i >= 0; i-- {
			after[i](result)
		}
	}
}
