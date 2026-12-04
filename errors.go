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
)
