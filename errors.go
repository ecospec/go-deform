package deform

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/ecospec/go-deform/internal/ast"
)

var (
	ErrNoRows               = fmt.Errorf("deform: %w", sql.ErrNoRows)
	ErrNoExecutor           = errors.New("deform: no executor configured")
	ErrEmptyValues          = errors.New("deform: empty values")
	ErrEmptyUpdateSet       = errors.New("deform: empty update set")
	ErrUnsafeMissingWhere   = errors.New("deform: update or delete requires a WHERE clause")
	ErrForeignColumn        = errors.New("deform: column does not belong to target table")
	ErrUnsupportedByDialect = ast.ErrUnsupportedByDialect
	ErrInconsistentRowRead  = errors.New("deform: row reads do not match the projection plan")
	ErrRawArgMismatch       = errors.New("deform: raw SQL placeholder and argument counts do not match")
	ErrStmtClosed           = errors.New("deform: prepared statement is closed")
	ErrForeignParam         = errors.New("deform: parameter belongs to another compiled query")
	ErrDetachedParam        = errors.New("deform: parameter placeholder used outside compilation")
	ErrNoActiveTx           = errors.New("deform: operation requires an active transaction")
	ErrTxClosed             = errors.New("deform: transaction is already closed")
	ErrTxAborted            = errors.New("deform: transaction is aborted")
	ErrTxRollbackOnly       = errors.New("deform: transaction marked rollback-only by failed nested call; use Savepoint for partial rollback")
	ErrNestedTxOptions      = errors.New("deform: nested WithinTx cannot set isolation or read-only options")
	ErrReadOnlyTx           = errors.New("deform: write or exclusive lock is not allowed in a read-only transaction")
	ErrConcurrentTxAccess   = errors.New("deform: concurrent or re-entrant operation on active transaction")
)
