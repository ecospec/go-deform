package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// Void represents a PostgreSQL VOID return value (e.g. from pg_advisory_xact_lock).
// It implements sql.Scanner so it scans cleanly across database/sql and pgx drivers.
type Void struct{}

func (v *Void) Scan(any) error { return nil }

func pgFuncExpr[V any](kind, sqlPrefix string, args ...any) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](&customASTNode{
		kind: kind,
		key:  args,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString(sqlPrefix)
			for i, a := range args {
				if i > 0 {
					w.WriteString(", ")
				}
				w.AddArg(a)
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func pgHashedLockExpr[V any](kind, fnName, key string) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](&customASTNode{
		kind: kind,
		key:  key,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString(fnName)
			w.WriteString("(HASHTEXTEXTENDED(")
			w.AddArg(key)
			w.WriteString(", 0))")
			return nil
		},
	})
}

// AdvisoryXactLock emits PG_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED($1, 0)).
func AdvisoryXactLock(key string) deform.ScalarExpr[Void] {
	return pgHashedLockExpr[Void]("pg_advisory_xact_lock_key", "PG_ADVISORY_XACT_LOCK", key)
}

// AdvisoryXactLockShared emits PG_ADVISORY_XACT_LOCK_SHARED(HASHTEXTEXTENDED($1, 0)).
func AdvisoryXactLockShared(key string) deform.ScalarExpr[Void] {
	return pgHashedLockExpr[Void]("pg_advisory_xact_lock_shared_key", "PG_ADVISORY_XACT_LOCK_SHARED", key)
}

// AdvisoryXactLockInt64 emits PG_ADVISORY_XACT_LOCK($1).
func AdvisoryXactLockInt64(k int64) deform.ScalarExpr[Void] {
	return pgFuncExpr[Void]("pg_advisory_xact_lock_int64", "PG_ADVISORY_XACT_LOCK(", k)
}

// AdvisoryXactLockPair emits PG_ADVISORY_XACT_LOCK($1, $2).
func AdvisoryXactLockPair(k1, k2 int32) deform.ScalarExpr[Void] {
	return pgFuncExpr[Void]("pg_advisory_xact_lock_pair", "PG_ADVISORY_XACT_LOCK(", k1, k2)
}

// TryAdvisoryXactLock emits PG_TRY_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED($1, 0)).
func TryAdvisoryXactLock(key string) deform.ScalarExpr[bool] {
	return pgHashedLockExpr[bool]("pg_try_advisory_xact_lock_key", "PG_TRY_ADVISORY_XACT_LOCK", key)
}

// TryAdvisoryXactLockInt64 emits PG_TRY_ADVISORY_XACT_LOCK($1).
func TryAdvisoryXactLockInt64(k int64) deform.ScalarExpr[bool] {
	return pgFuncExpr[bool]("pg_try_advisory_xact_lock_int64", "PG_TRY_ADVISORY_XACT_LOCK(", k)
}

// SetConfig emits SET_CONFIG($1, $2, $3).
func SetConfig(name, val string, isLocal bool) deform.ScalarExpr[string] {
	return pgFuncExpr[string]("pg_set_config", "SET_CONFIG(", name, val, isLocal)
}
