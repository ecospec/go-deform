// Package driverr extracts structured database errors from driver errors without importing any driver.
package driverr

import (
	"context"
	"database/sql/driver"
	"errors"
	"io"
	"net"
	"reflect"
	"strconv"
	"strings"
)

// Kind mirrors deform.ErrorKind values so root package deform maps them directly.
type Kind uint8

const (
	Other Kind = iota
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
	ObjectExists
	ConnectionLost
	RaisedByUser
	PermissionDenied
)

// Info holds normalized server error metadata extracted from a driver error.
type Info struct {
	Kind       Kind
	Code       string
	Message    string
	Table      string
	Constraint string
	Columns    []string
}

type sqlStater interface{ SQLState() string }
type pgErrFields interface {
	SQLState() string
}
type codeError interface{ Code() int }

// Classify inspects err (walking Unwrap chains) and returns normalized error metadata.
func Classify(err error) (Info, bool) {
	if err == nil {
		return Info{}, false
	}
	if errors.Is(err, driver.ErrBadConn) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return Info{Kind: ConnectionLost, Message: err.Error()}, true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return Info{Kind: ConnectionLost, Message: err.Error()}, true
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return Info{Kind: QueryCanceled, Message: err.Error()}, true
	}

	// Walk error tree to find concrete driver error structs/interfaces.
	var info Info
	if walkError(err, func(e error) bool {
		if got, ok := classifyPG(e); ok {
			info = got
			return true
		}
		if got, ok := classifyMySQL(e); ok {
			info = got
			return true
		}
		if got, ok := classifySQLite(e); ok {
			info = got
			return true
		}
		if got, ok := classifyConnLostMsg(e); ok {
			info = got
			return true
		}
		return false
	}) {
		return info, true
	}
	return Info{}, false
}

func walkError(err error, fn func(error) bool) bool {
	if err == nil {
		return false
	}
	if fn(err) {
		return true
	}
	switch u := err.(type) {
	case interface{ Unwrap() error }:
		return walkError(u.Unwrap(), fn)
	case interface{ Unwrap() []error }:
		for _, sub := range u.Unwrap() {
			if walkError(sub, fn) {
				return true
			}
		}
	}
	return false
}

func stringField(rv reflect.Value, name string) string {
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return ""
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return ""
	}
	f := rv.FieldByName(name)
	if !f.IsValid() || f.Kind() != reflect.String {
		return ""
	}
	return f.String()
}

func classifyConnLostMsg(err error) (Info, bool) {
	if err == nil {
		return Info{}, false
	}
	msg := strings.TrimSpace(err.Error())
	lower := strings.ToLower(msg)
	// go-sql-driver/mysql exports ErrInvalidConn = errors.New("invalid connection") (distinct from driver.ErrBadConn)
	// when a pinned *sql.Tx / *sql.Conn socket is severed by MySQL KILL or server disconnect.
	if lower == "invalid connection" || lower == "bad connection" || lower == "driver: bad connection" ||
		strings.HasSuffix(lower, ": invalid connection") || strings.Contains(lower, "connection reset by peer") ||
		strings.Contains(lower, "broken pipe") || strings.Contains(lower, "conn closed") {
		return Info{Kind: ConnectionLost, Message: msg}, true
	}
	return Info{}, false
}

func classifyPG(err error) (Info, bool) {
	st, ok := err.(sqlStater)
	if !ok {
		return Info{}, false
	}
	code := st.SQLState()
	if len(code) != 5 {
		return Info{}, false
	}
	rv := reflect.ValueOf(err)
	msg := stringField(rv, "Message")
	if msg == "" {
		msg = err.Error()
	}
	info := Info{
		Code:       code,
		Message:    msg,
		Table:      stringField(rv, "TableName"),
		Constraint: stringField(rv, "ConstraintName"),
		Kind:       pgKind(code),
	}
	return info, true
}

func pgKind(code string) Kind {
	switch code {
	case "23505":
		return UniqueViolation
	case "23503":
		return ForeignKeyViolation
	case "23514":
		return CheckViolation
	case "23502":
		return NotNullViolation
	case "23P01":
		return ExclusionViolation
	case "40001":
		return SerializationFailure
	case "40P01":
		return Deadlock
	case "55P03":
		return LockTimeout
	case "57014":
		return QueryCanceled
	case "25006":
		return ReadOnlyViolation
	case "42P07", "42710", "42723", "42P04", "42P06":
		// Note: 42701 (duplicate_column) is intentionally excluded from ObjectExists per Q15/G-3.
		return ObjectExists
	case "08000", "08003", "08006", "08001", "08004", "57P01", "57P02", "57P03":
		return ConnectionLost
	case "P0001":
		return RaisedByUser
	case "42501":
		return PermissionDenied
	}
	return Other
}

// Severity extracts PostgreSQL Severity (e.g. "FATAL", "PANIC", "ERROR") when present.
func Severity(err error) string {
	var sev string
	walkError(err, func(e error) bool {
		if _, ok := e.(pgErrFields); !ok {
			return false
		}
		if s := stringField(reflect.ValueOf(e), "Severity"); s != "" {
			sev = s
			return true
		}
		return false
	})
	return sev
}

func classifyMySQL(err error) (Info, bool) {
	rv := reflect.ValueOf(err)
	if rv.Kind() == reflect.Pointer {
		if rv.IsNil() {
			return Info{}, false
		}
		rv = rv.Elem()
	}
	if rv.Kind() != reflect.Struct {
		return Info{}, false
	}
	numField := rv.FieldByName("Number")
	if !numField.IsValid() || numField.Kind() != reflect.Uint16 {
		return Info{}, false
	}
	num := uint16(numField.Uint())
	msg := stringField(rv, "Message")
	if msg == "" {
		msg = err.Error()
	}
	info := Info{
		Code:    strconv.FormatUint(uint64(num), 10),
		Message: msg,
		Kind:    mysqlKind(num),
	}
	parseMySQLDetail(&info, num, msg)
	return info, true
}

func mysqlKind(num uint16) Kind {
	switch num {
	case 1062, 1169:
		return UniqueViolation
	case 1451, 1452, 1216, 1217:
		return ForeignKeyViolation
	case 3819:
		return CheckViolation
	case 1048, 1364:
		return NotNullViolation
	case 1213:
		return Deadlock
	case 1205, 3572:
		return LockTimeout
	case 3024, 1317:
		return QueryCanceled
	case 1290, 1792, 1836:
		return ReadOnlyViolation
	case 1007, 1050, 1061, 1304, 1359, 1537, 1826, 3822:
		// Note: 1060 (duplicate column name) is intentionally excluded from ObjectExists per Q15/G-3.
		return ObjectExists
	case 2002, 2003, 2006, 2013, 4031:
		return ConnectionLost
	case 1644:
		return RaisedByUser
	case 1044, 1142, 1143, 1227, 1370:
		return PermissionDenied
	}
	return Other
}

func parseMySQLDetail(info *Info, num uint16, msg string) {
	switch num {
	case 1062:
		// Duplicate entry '...' for key 'table.key' (or 'key')
		if _, after, ok := strings.Cut(msg, "for key '"); ok {
			key := strings.TrimSuffix(after, "'")
			if i := strings.IndexByte(key, '.'); i >= 0 {
				info.Table = key[:i]
				info.Constraint = key[i+1:]
			} else {
				info.Constraint = key
			}
		}
	case 3819:
		// Check constraint 'name' is violated.
		if _, after, ok := strings.Cut(msg, "Check constraint '"); ok {
			if name, _, ok := strings.Cut(after, "'"); ok {
				info.Constraint = name
			}
		}
	case 1451, 1452:
		// ... CONSTRAINT `name` FOREIGN KEY ... (or table `db`.`tbl`)
		if _, after, ok := strings.Cut(msg, "CONSTRAINT `"); ok {
			if name, _, ok := strings.Cut(after, "`"); ok {
				info.Constraint = name
			}
		}
		if _, after, ok := strings.Cut(msg, "fails (`"); ok {
			if rest, _, ok := strings.Cut(after, "`"); ok {
				_ = rest
			}
			// fails (`db`.`tbl`, CONSTRAINT ...)
			if _, afterDot, ok := strings.Cut(after, "`.`"); ok {
				if tbl, _, ok := strings.Cut(afterDot, "`"); ok {
					info.Table = tbl
				}
			}
		}
	}
}

func classifySQLite(err error) (Info, bool) {
	ce, ok := err.(codeError)
	if !ok {
		return Info{}, false
	}
	// Avoid misclassifying non-SQLite types unless they look like modernc/mattn sqlite errors.
	rv := reflect.ValueOf(err)
	typeName := rv.Type().String()
	if !strings.Contains(strings.ToLower(typeName), "sqlite") {
		return Info{}, false
	}
	code := ce.Code()
	msg := err.Error()
	info := Info{
		Code:    strconv.Itoa(code),
		Message: msg,
		Kind:    sqliteKind(code, msg),
	}
	parseSQLiteDetail(&info, code, msg)
	return info, true
}

func sqliteKind(code int, msg string) Kind {
	primary := code & 0xff
	switch code {
	case 2067, 1555: // SQLITE_CONSTRAINT_UNIQUE, SQLITE_CONSTRAINT_PRIMARYKEY
		return UniqueViolation
	case 787: // SQLITE_CONSTRAINT_FOREIGNKEY
		return ForeignKeyViolation
	case 275: // SQLITE_CONSTRAINT_CHECK
		return CheckViolation
	case 1299: // SQLITE_CONSTRAINT_NOTNULL
		return NotNullViolation
	case 1811: // SQLITE_CONSTRAINT_TRIGGER
		return RaisedByUser
	}
	switch primary {
	case 5, 6: // BUSY, LOCKED
		return LockTimeout
	case 8: // READONLY
		return ReadOnlyViolation
	case 9: // INTERRUPT
		return QueryCanceled
	case 3, 23: // PERM, AUTH
		return PermissionDenied
	case 1:
		lower := strings.ToLower(msg)
		if strings.Contains(lower, "already exists") && !strings.Contains(lower, "duplicate column name") {
			return ObjectExists
		}
	}
	return Other
}

func parseSQLiteDetail(info *Info, code int, msg string) {
	// modernc formats: "constraint failed: UNIQUE constraint failed: users.email, users.tenant (2067)"
	if code == 2067 || code == 1555 {
		if idx := strings.LastIndex(msg, "constraint failed: "); idx >= 0 {
			rest := msg[idx+len("constraint failed: "):]
			if cut := strings.Index(rest, " ("); cut >= 0 {
				rest = rest[:cut]
			}
			parts := strings.Split(rest, ",")
			for _, p := range parts {
				p = strings.TrimSpace(p)
				if tbl, col, ok := strings.Cut(p, "."); ok {
					if info.Table == "" {
						info.Table = tbl
					}
					info.Columns = append(info.Columns, col)
				}
			}
		}
	}
}

// SQLitePrimaryCode extracts the SQLite primary error code (code & 0xff), returning -1 if not a SQLite error.
func SQLitePrimaryCode(err error) int {
	code := -1
	walkError(err, func(e error) bool {
		ce, ok := e.(codeError)
		if !ok {
			return false
		}
		if !strings.Contains(strings.ToLower(reflect.TypeOf(e).String()), "sqlite") {
			return false
		}
		code = ce.Code() & 0xff
		return true
	})
	return code
}

// IsMySQLDeadlock reports MySQL error 1213.
func IsMySQLDeadlock(err error) bool {
	info, ok := Classify(err)
	return ok && info.Code == "1213"
}

// IsMySQLLockTimeout reports MySQL error 1205.
func IsMySQLLockTimeout(err error) bool {
	info, ok := Classify(err)
	return ok && info.Code == "1205"
}

// IsMySQLLockTableFull reports MySQL error 1206.
func IsMySQLLockTableFull(err error) bool {
	info, ok := Classify(err)
	return ok && info.Code == "1206"
}

// ParseVersion parses "17", "18.7", "8.4.13", "3.50.2" into deform's single uint16 encoding:
// PostgreSQL 18 -> 18, MySQL 8.4 -> 804, SQLite 3.50.2 -> 35002.
func ParseVersion(db string, v string) (uint16, bool) {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0, false
	}
	parts := strings.Split(v, ".")
	nums := make([]int, 0, len(parts))
	for _, p := range parts {
		if p == "" {
			return 0, false
		}
		n, err := strconv.Atoi(p)
		if err != nil || n < 0 {
			return 0, false
		}
		nums = append(nums, n)
	}
	switch db {
	case "postgresql":
		if nums[0] > 655 {
			return 0, false
		}
		return uint16(nums[0]), true
	case "mysql":
		minor := 0
		if len(nums) > 1 {
			minor = nums[1]
		}
		if minor >= 100 {
			return 0, false
		}
		return uint16(nums[0]*100 + minor), true
	case "sqlite":
		minor, patch := 0, 0
		if len(nums) > 1 {
			minor = nums[1]
		}
		if len(nums) > 2 {
			patch = nums[2]
		}
		enc := nums[0]*10000 + minor*100 + patch
		if enc > 65535 {
			return 0, false
		}
		return uint16(enc), true
	}
	return 0, false
}

// IsObjectExistsExcludingDuplicateColumn reports whether err is ObjectExists excluding
// duplicate-column errors (PG 42701, MySQL 1060, SQLite "duplicate column name").
func IsObjectExistsExcludingDuplicateColumn(err error) bool {
	info, ok := Classify(err)
	if !ok || info.Kind != ObjectExists {
		return false
	}
	if info.Code == "42701" || info.Code == "1060" {
		return false
	}
	if strings.Contains(strings.ToLower(info.Message), "duplicate column name") {
		return false
	}
	return true
}
