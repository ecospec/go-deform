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

type NodeFunc func(w *Writer) error

func (f NodeFunc) AppendSQL(w *Writer) error { return f(w) }

// TableIdent is comparable so table metadata can use unique.Handle[TableIdent].
// SchemaExplicit is true when set via per-table override (e.g. deform.InSchema),
// which takes precedence over Writer.SchemaOverride; otherwise SchemaOverride
// overrides the table's static Meta schema.
type TableIdent struct {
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

// JSONPathParts accepts the portable dotted-key subset, keeping SQL literals safe.
// shortcut: arrays and quoted keys are unsupported; extend when the path API needs them.
func JSONPathParts(path string, kind JSONValueKind) ([]string, error) {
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
	parts := strings.Split(rest, ".")
	for _, part := range parts {
		if part == "" {
			return nil, fmt.Errorf("%w: JSON path %q", ErrUnsupportedByDialect, path)
		}
		for i, r := range part {
			if r != '_' && !unicode.IsLetter(r) && !(i > 0 && unicode.IsDigit(r)) {
				return nil, fmt.Errorf("%w: JSON path %q", ErrUnsupportedByDialect, path)
			}
		}
	}
	return parts, nil
}
