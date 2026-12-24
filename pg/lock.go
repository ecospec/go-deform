package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ir"
)

// AdvisoryXactLock writes PG_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED($1, 0)).
func AdvisoryXactLock(key string) deform.ScalarExpr[Void] {
	return deform.ExprFromNode[Void](inTx(db.Call("pg_advisory_xact_lock", lockKey(key))))
}

// AdvisoryXactLockShared writes PG_ADVISORY_XACT_LOCK_SHARED(HASHTEXTEXTENDED($1, 0)).
func AdvisoryXactLockShared(key string) deform.ScalarExpr[Void] {
	return deform.ExprFromNode[Void](inTx(db.Call("pg_advisory_xact_lock_shared", lockKey(key))))
}

// AdvisoryXactLockInt64 writes PG_ADVISORY_XACT_LOCK($1).
func AdvisoryXactLockInt64(k int64) deform.ScalarExpr[Void] {
	return deform.ExprFromNode[Void](inTx(db.Call("pg_advisory_xact_lock", k)))
}

// AdvisoryXactLockPair writes PG_ADVISORY_XACT_LOCK($1, $2).
func AdvisoryXactLockPair(k1, k2 int32) deform.ScalarExpr[Void] {
	return deform.ExprFromNode[Void](inTx(db.Call("pg_advisory_xact_lock", k1, k2)))
}

// TryAdvisoryXactLock writes PG_TRY_ADVISORY_XACT_LOCK(HASHTEXTEXTENDED($1, 0)).
func TryAdvisoryXactLock(key string) deform.ScalarExpr[bool] {
	return deform.ExprFromNode[bool](inTx(db.Call("pg_try_advisory_xact_lock", lockKey(key))))
}

// TryAdvisoryXactLockInt64 writes PG_TRY_ADVISORY_XACT_LOCK($1).
func TryAdvisoryXactLockInt64(k int64) deform.ScalarExpr[bool] {
	return deform.ExprFromNode[bool](inTx(db.Call("pg_try_advisory_xact_lock", k)))
}

// inTx marks a function whose effect ends with the transaction: outside one it would end at once.
func inTx(n *ir.Node) *ir.Node {
	n.SetPlace(ir.InTx | ir.InConnTx)
	return n
}
