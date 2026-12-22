// Package ast contains the SQL emission contracts shared by builders and dialects.
package ast

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
)

var ErrUnsupportedByDialect = errors.New("deform: operation unsupported by dialect")

type Node interface {
	AppendSQL(w *Writer) error
}

// OperandNode is implemented by AST nodes that require parenthesization when
// embedded as operands inside larger expressions.
type OperandNode interface {
	Node
	AppendOperandSQL(w *Writer) error
}

// AggregateAware is implemented by AST nodes that report whether they contain
// an unwindowed aggregate call under the given dialect.
type AggregateAware interface {
	ContainsAggregate(dialectName string) bool
}

// SameOrderNode is implemented by AST nodes supporting structural equality for
// compound ORDER BY rewriting.
type SameOrderNode interface {
	SameOrderNode(other Node) bool
}

type NodeFunc func(w *Writer) error

func (f NodeFunc) AppendSQL(w *Writer) error {
	if f == nil {
		return errNilASTNode
	}
	return f(w)
}

// TableIdent is comparable so table metadata can use unique.Handle[TableIdent].
// SchemaExplicit is true when set via per-table override (e.g. deform.InSchema),
// which takes precedence over Writer.SchemaOverride; otherwise SchemaOverride
// overrides the table's static Meta schema.
type TableIdent struct {
	UID                 uint64
	Schema, Name, Alias string
	SchemaExplicit      bool
}

type JSONValueKind uint8

const (
	JSONText JSONValueKind = iota
	JSONInt
	JSONFloat
	JSONBool
	JSONRaw
)

type PlaceholderStyle uint8

const (
	PlaceholderCustom PlaceholderStyle = iota
	PlaceholderDollar
	PlaceholderQuestion
)

// DialectFast is optionally implemented by built-in dialects so Writer can emit
// identifiers, table qualifiers, and placeholders without per-token interface calls.
type DialectFast interface {
	QuoteChar() byte
	PlaceholderStyle() PlaceholderStyle
	IdentityQualifier() bool
}

// ArgNormalizer is optionally implemented by dialects that normalize parameter
// values (such as SQLite timestamps) during compilation and parameter binding.
type ArgNormalizer interface {
	NormalizeArg(v any) any
}

type DialectSpec interface {
	Name() string
	WriteIdent(w *Writer, ident string)
	WritePlaceholder(w *Writer, index int)
	WriteTableRef(w *Writer, schema, table, alias string)
	// TableQualifier maps logical names to physical schema/table identifiers.
	TableQualifier(schema, table string) (string, string)
	SupportsReturning() bool
	SupportsDeleteUsing() bool
	SupportsFilterClause() bool
	SupportsILike() bool
	WriteJSONPath(w *Writer, col Node, path string, targetKind JSONValueKind) error
	WriteJSONContains(w *Writer, col Node, val any) error
	MySQLUseLegacyValues() bool
}

// CloneSlice clips capacity so appending to a query branch cannot overwrite siblings.
// Existing elements remain shared and must be treated as immutable.
func CloneSlice[T any](s []T) []T { return s[:len(s):len(s)] }

func validJSONPathSegment(part string) bool {
	if part == "" {
		return false
	}
	for i, r := range part {
		if r != '_' && !unicode.IsLetter(r) && !(i > 0 && unicode.IsDigit(r)) {
			return false
		}
	}
	return true
}

// ValidateJSONPath checks that path uses the portable dotted-key subset without allocating.
func ValidateJSONPath(path string, kind JSONValueKind) error {
	if kind > JSONRaw {
		return fmt.Errorf("%w: JSON value kind %d", ErrUnsupportedByDialect, kind)
	}
	if path == "$" {
		return nil
	}
	rest, ok := strings.CutPrefix(path, "$.")
	if !ok || rest == "" {
		return fmt.Errorf("%w: JSON path %q", ErrUnsupportedByDialect, path)
	}
	for {
		dot := strings.IndexByte(rest, '.')
		part := rest
		if dot >= 0 {
			part = rest[:dot]
		}
		if !validJSONPathSegment(part) {
			return fmt.Errorf("%w: JSON path %q", ErrUnsupportedByDialect, path)
		}
		if dot < 0 {
			return nil
		}
		rest = rest[dot+1:]
	}
}

// JSONPathPartsInto parses the portable dotted-key subset into buf to avoid heap
// allocations on short paths.
func JSONPathPartsInto(path string, kind JSONValueKind, buf *[8]string) ([]string, error) {
	if kind > JSONRaw {
		return nil, fmt.Errorf("%w: JSON value kind %d", ErrUnsupportedByDialect, kind)
	}
	if path == "$" {
		return nil, nil
	}
	rest, ok := strings.CutPrefix(path, "$.")
	if !ok || rest == "" {
		return nil, fmt.Errorf("%w: JSON path %q", ErrUnsupportedByDialect, path)
	}
	var parts []string
	if buf != nil {
		parts = buf[:0]
	}
	for {
		dot := strings.IndexByte(rest, '.')
		part := rest
		if dot >= 0 {
			part = rest[:dot]
		}
		if !validJSONPathSegment(part) {
			return nil, fmt.Errorf("%w: JSON path %q", ErrUnsupportedByDialect, path)
		}
		parts = append(parts, part)
		if dot < 0 {
			break
		}
		rest = rest[dot+1:]
	}
	return parts, nil
}

// JSONPathParts accepts the portable dotted-key subset, keeping SQL literals safe.
// shortcut: arrays and quoted keys are unsupported; extend when the path API needs them.
func JSONPathParts(path string, kind JSONValueKind) ([]string, error) {
	return JSONPathPartsInto(path, kind, nil)
}
