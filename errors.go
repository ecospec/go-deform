package deform

import (
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"sync"

	"github.com/ecospec/go-deform/internal/driverr"
	"github.com/ecospec/go-deform/internal/ir"
)

func init() {
	RegisterErrorClassifier(func(err error) (DBError, bool) {
		info, ok := driverr.Classify(err)
		if !ok {
			return DBError{}, false
		}
		return DBError{
			Kind:       ErrorKind(info.Kind),
			Code:       info.Code,
			Message:    info.Message,
			Table:      info.Table,
			Constraint: info.Constraint,
			Columns:    info.Columns,
		}, true
	})
}

// placeError is one way of running a statement in the wrong place; it matches ErrWrongPlace.
type placeError struct{ text string }

func (e *placeError) Error() string        { return e.text }
func (e *placeError) Is(target error) bool { return target == ErrWrongPlace }

// reason is an error with its own text that matches one of the exported errors.
type reason struct {
	text string
	is   error
}

func (e *reason) Error() string        { return e.text }
func (e *reason) Is(target error) bool { return target == e.is || errors.Is(e.is, target) }

// Errors that exist today; none of them changes meaning.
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
	ErrStmtClosed           = errors.New("deform: prepared statement is closed")
	ErrForeignParam         = errors.New("deform: parameter belongs to another compiled query")
	ErrDetachedParam        = errors.New("deform: parameter placeholder used outside compilation")
	ErrTxClosed             = errors.New("deform: transaction is already closed")
	ErrTxAborted            = errors.New("deform: transaction is aborted")
	ErrTxRollbackOnly       = errors.New("deform: transaction marked rollback-only by failed nested call; use Savepoint for partial rollback")
	ErrNestedTxOptions      = errors.New("deform: nested WithinTx cannot set isolation or read-only options")
	ErrReadOnlyTx           = errors.New("deform: write or exclusive lock is not allowed in a read-only transaction")
	ErrConcurrentTxAccess   = errors.New("deform: concurrent or re-entrant operation on active transaction")

	ErrNoActiveTx error = &placeError{"deform: operation requires an active transaction"}

	errStrayTx error = &placeError{"deform: ctx carries the transaction of a client derived from this one; use that client, or deform.DetachTx(ctx) to run outside it"}
)

// Errors of ToSQL.
var (
	// ErrNeedsVersion also matches ErrUnsupportedByDialect.
	ErrNeedsVersion error = &reason{"deform: the declared minimum server version does not have this", ErrUnsupportedByDialect}
	ErrMayBeNull          = errors.New("deform: the expression can be NULL here")
	ErrNotVisible         = errors.New("deform: the relation, CTE or window is not part of this query")
	ErrShape              = errors.New("deform: the parts of the statement do not fit together")
	// ErrEmptyCond is a zero BoolExpr, Or() without members, and in a statement that writes every condition
	// the caller gave nothing for: And(), NotIn with an empty slice, LikeContains(""), pg.RangeContains with an
	// empty range, After(""), True().
	// Three things pass. In and pg.EqAny with an empty slice as a top member of the WHERE of the outermost
	// UPDATE or DELETE: it changes no row. True() alone in a clause; alone in the WHERE of the statement it
	// also needs AllowGlobal. The outermost WHERE without any member, with AllowGlobal.
	ErrEmptyCond = errors.New("deform: empty condition")
	// ErrOptionalCond is Opt anywhere in a statement that writes.
	ErrOptionalCond    = errors.New("deform: optional condition in a write statement")
	ErrMissingRequired = errors.New("deform: a required column is not constrained")
	ErrDuplicateColumn = errors.New("deform: the column is assigned twice")
	ErrNotWritable     = errors.New("deform: the relation cannot be written")
	ErrOperandType     = errors.New("deform: the operand has the wrong type for this operator")
	ErrAmbiguousResult = errors.New("deform: the result would depend on the database or the plan")
	ErrTooManyParams   = errors.New("deform: too many parameters")
	ErrArgsInDDL       = errors.New("deform: DDL cannot take parameters")
	ErrLiteral         = errors.New("deform: the value has no literal form")
	ErrIdentifier      = errors.New("deform: invalid identifier")
	ErrBadCursor       = errors.New("deform: the cursor does not fit this ordering")
	ErrDefinition      = errors.New("deform: invalid model definition")
)

// Errors raised before sending. ErrTxLost means that the server has ended the transaction or that deform cannot tell.
// After a cancelled ctx it is lost on PostgreSQL and MySQL; on SQLite deform asks after a failed statement (see
// lite.OrRollback).
var (
	// ErrWrongPlace matches ErrNoActiveTx, ErrStatementInTx and ErrNeedsConn.
	ErrWrongPlace                = errors.New("deform: the statement cannot run here")
	ErrStatementInTx       error = &placeError{"deform: the statement cannot run inside a transaction"}
	ErrNeedsConn           error = &placeError{"deform: the statement needs a pinned connection"}
	ErrTxLost                    = errors.New("deform: the transaction is lost")
	ErrUnsupportedByDriver       = errors.New("deform: not supported by this driver")
)

// Errors raised after running.
var (
	ErrMultipleRows = errors.New("deform: more than one row")
	ErrAfterCommit  = errors.New("deform: committed, but an AfterCommit function failed")
)

// DBError is what the server said, read from the driver's error.
type DBError struct {
	Kind       ErrorKind
	Code       string // SQLSTATE, MySQL error number, or SQLite extended code
	Message    string
	Table      string
	Constraint string
	Columns    []string
}

// ErrorKind classifies a database error.
type ErrorKind uint8

const (
	OtherError ErrorKind = iota
	UniqueViolation
	ForeignKeyViolation
	CheckViolation
	NotNullViolation
	ExclusionViolation
	SerializationFailure
	Deadlock
	LockTimeout
	QueryCanceled
	ReadOnlyViolation
	// ObjectExists is a table, index, constraint, trigger, type or function that is already there. On
	// PostgreSQL that includes 42723 (function), on MySQL 3822 (check), 1359 (trigger) and 1537 (event).
	ObjectExists
	ConnectionLost
	RaisedByUser
	PermissionDenied
)

func (k ErrorKind) constraint() bool {
	switch k {
	case UniqueViolation, ForeignKeyViolation, CheckViolation, NotNullViolation, ExclusionViolation:
		return true
	}
	return false
}

var classifiers struct {
	sync.RWMutex
	fns []func(error) (DBError, bool)
}

// RegisterErrorClassifier teaches AsDBError the errors of another driver.
func RegisterErrorClassifier(fn func(error) (DBError, bool)) {
	classifiers.Lock()
	defer classifiers.Unlock()
	classifiers.fns = append(classifiers.fns, fn)
}

// AsDBError finds the database error inside err. An error that matches ErrAfterCommit has none: the
// transaction is committed, so nothing may be retried or reported as a conflict.
// When err was redacted because the statement carried a Secret, AsDBError preserves the classified
// Kind, Code, Table, Constraint and Columns while replacing Message with the redacted summary so
// secret values quoted by the server never leak through DBError.Message.
func AsDBError(err error) (DBError, bool) {
	if errors.Is(err, ErrAfterCommit) {
		return DBError{}, false
	}
	var re *redactedError
	isRedacted := errors.As(err, &re)
	classifiers.RLock()
	defer classifiers.RUnlock()
	for _, fn := range classifiers.fns {
		if e, ok := fn(err); ok {
			if isRedacted && re != nil {
				e.Message = re.msg
			}
			return e, true
		}
	}
	return DBError{}, false
}

func isKind(err error, kinds ...ErrorKind) bool {
	e, ok := AsDBError(err)
	if !ok {
		return false
	}
	for _, k := range kinds {
		if e.Kind == k {
			return true
		}
	}
	return false
}

// IsRetryable reports whether running the whole transaction again can succeed.
func IsRetryable(err error) bool {
	return isKind(err, SerializationFailure, Deadlock, LockTimeout)
}

// IsUniqueViolation reports a duplicate key.
func IsUniqueViolation(err error) bool { return isKind(err, UniqueViolation) }

// IsForeignKeyViolation reports a broken foreign key.
func IsForeignKeyViolation(err error) bool { return isKind(err, ForeignKeyViolation) }

// IsCheckViolation reports a failed CHECK.
func IsCheckViolation(err error) bool { return isKind(err, CheckViolation) }

// IsNotNullViolation reports NULL in a NOT NULL column.
func IsNotNullViolation(err error) bool { return isKind(err, NotNullViolation) }

// IsExclusionViolation reports a failed EXCLUDE constraint (PostgreSQL).
func IsExclusionViolation(err error) bool { return isKind(err, ExclusionViolation) }

// IsPermissionDenied reports an authorization or privilege failure (PostgreSQL 42501, MySQL 1044/1142/1143/1227/1370, SQLite PERM/AUTH).
func IsPermissionDenied(err error) bool { return isKind(err, PermissionDenied) }

// Violates reports whether err comes from h; known is false when the server did not say enough to tell. MySQL
// calls every primary key PRIMARY. PrimaryKeyOf has no name to compare on PostgreSQL. A CHECK of SQLite is never
// known: the server names no table, two tables may use the same name, and a check without a name is reported by
// its expression.
func Violates(err error, h ConstraintTarget) (hit, known bool) {
	e, ok := AsDBError(err)
	if !ok || e.Kind == OtherError {
		return false, false // not an error this library can read
	}
	if !e.Kind.constraint() {
		return false, true // a deadlock, a timeout
	}
	o := ir.OpenObject(h.IRConstraintTarget())
	if o == nil || o.Owner == nil {
		return false, false // NewCheck, or a model that NewTable has not bound
	}
	table := o.Owner.ID.Name
	oldTable := ""
	if o.Owner.Of != nil {
		oldTable = o.Owner.Of.Name
	}
	objName := physicalObjectName(o.Name, oldTable, table)
	switch {
	case e.Code == sqliteCheck:
		return false, false
	case e.Constraint != "" && e.Table == "":
		if e.Constraint != objName {
			return false, objName != ""
		}
		return e.Code == mysqlCheck, e.Code == mysqlCheck // names of checks are unique in a MySQL database only
	case e.Constraint == "PRIMARY" && o.Kind == ir.ObjectPrimaryKey:
		return e.Table == table, e.Table == table
	case e.Constraint != "" && objName == "":
		return false, false
	case e.Constraint != "":
		// Compare the joined text: MySQL reports 'table.key', and either part may contain a dot.
		if e.Table+"."+e.Constraint == table+"."+objName {
			return true, true
		}
		return false, e.Table == table // another table: it may be a partition of ours
	case len(e.Columns) > 0: // SQLite names the columns of a unique key, not the key
		return sameColumns(o, e)
	}
	return false, false // a foreign key in SQLite
}

// Codes of a failed CHECK.
const (
	mysqlCheck  = "3819"
	sqliteCheck = "275"
)

// sameColumns compares a unique key by its columns; two keys on the same columns cannot be told apart.
func sameColumns(o *ir.Object, e DBError) (hit, known bool) {
	if e.Table != o.Owner.ID.Name || e.Kind != UniqueViolation {
		return false, true
	}
	def := o.Definition(ir.SQLite)
	if def == nil || (o.Kind != ir.ObjectUnique && o.Kind != ir.ObjectPrimaryKey && o.Kind != ir.ObjectIndex) {
		return false, true
	}
	if !slices.Equal(keyNames(def), e.Columns) {
		return false, true
	}
	twins := 0
	for _, x := range o.Owner.Table().Objects {
		if d := x.Definition(ir.SQLite); d != nil && x.Kind != ir.ObjectForeignKey && slices.Equal(keyNames(d), e.Columns) {
			twins++
		}
	}
	return twins < 2, twins < 2
}

func keyNames(d *ir.Def) []string {
	names := make([]string, len(d.Keys))
	for i, k := range d.Keys {
		names[i] = k.Name()
	}
	return names
}
