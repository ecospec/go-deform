package deform

import (
	"database/sql"
	"errors"
	"fmt"
)

var (
	ErrNoRows               = fmt.Errorf("deform: %w", sql.ErrNoRows)
	ErrNoExecutor           = errors.New("deform: no executor configured")
	ErrEmptyValues          = errors.New("deform: empty values")
	ErrEmptyUpdateSet       = errors.New("deform: empty update set")
	ErrUnsafeMissingWhere   = errors.New("deform: update or delete requires a WHERE clause")
	ErrForeignColumn        = errors.New("deform: column does not belong to target table")
	ErrUnsupportedByDialect = errors.New("deform: operation unsupported by dialect")
	ErrInconsistentRowRead  = errors.New("deform: row reads do not match the projection plan")
	ErrRawArgMismatch       = errors.New("deform: raw SQL placeholder and argument counts do not match")
)
