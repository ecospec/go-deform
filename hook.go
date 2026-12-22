package deform

import (
	"context"
	"fmt"
)

type OperationKind string

const (
	OpSelect     OperationKind = "SELECT"
	OpInsert     OperationKind = "INSERT"
	OpUpdate     OperationKind = "UPDATE"
	OpDelete     OperationKind = "DELETE"
	OpMerge      OperationKind = "MERGE"
	OpTruncate   OperationKind = "TRUNCATE"
	OpTxBegin    OperationKind = "BEGIN"    // Enclosing transaction span in WithinTx; begin RPC in BeginTx.
	OpTxCommit   OperationKind = "COMMIT"   // Emitted by BeginTx sessions on Commit.
	OpTxRollback OperationKind = "ROLLBACK" // Emitted by BeginTx sessions on Rollback.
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

func noopHookAfter(HookResult) {}

func runHooks(ctx context.Context, hooks []Hook, info *HookInfo) (context.Context, func(HookResult)) {
	if len(hooks) == 0 {
		return ctx, noopHookAfter
	}
	if len(hooks) == 1 {
		ctx, done := hooks[0].Before(ctx, info)
		if done == nil {
			return ctx, noopHookAfter
		}
		return ctx, done
	}
	after := make([]func(HookResult), 0, len(hooks))
	completed := false
	defer func() {
		if !completed {
			if r := recover(); r != nil {
				panicErr := fmt.Errorf("deform: panic in hook Before: %v", r)
				for i := len(after) - 1; i >= 0; i-- {
					after[i](HookResult{Err: panicErr})
				}
				panic(r)
			}
		}
	}()
	for _, hook := range hooks {
		var done func(HookResult)
		ctx, done = hook.Before(ctx, info)
		if done != nil {
			after = append(after, done)
		}
	}
	completed = true
	if len(after) == 0 {
		return ctx, noopHookAfter
	}
	return ctx, func(result HookResult) {
		for i := len(after) - 1; i >= 0; i-- {
			after[i](result)
		}
	}
}

func runTxHooks(ctx context.Context, c *Client, op OperationKind, sql string) (context.Context, func(HookResult)) {
	if len(c.hooks) == 0 {
		return ctx, noopHookAfter
	}
	return runHooks(ctx, c.hooks, c.txHookInfo(op, sql))
}

func newHookInfo(c *Client, op OperationKind, target TableSource, sql string, args []any, inTx bool) *HookInfo {
	info := &HookInfo{Operation: op, Dialect: c.dialect.Name(), SQL: sql, Args: args, InTx: inTx}
	if target != nil {
		ident := target.TableAST()
		info.Schema, info.Table = ident.Schema, ident.Name
		if !ident.SchemaExplicit && c.schemaOverride != "" {
			info.Schema = c.schemaOverride
		}
	}
	return info
}
