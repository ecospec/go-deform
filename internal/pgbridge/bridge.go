// Package pgbridge holds internal wiring between the root deform package and
// dialect extension subpackages (such as pg) without exposing plumbing on Client.
package pgbridge

import (
	"context"
	"errors"

	"github.com/ecospec/go-deform/internal/ast"
)

var errNotRegistered = errors.New("deform: internal pgbridge not initialized")

type Hooks struct {
	InspectClient       func(client any) (dialectName, schemaOverride string, err error)
	ExecOnClient        func(ctx context.Context, client any, op, table, query string, args []any) (rowsAffected, lastInsertID int64, lastInsertErr, err error)
	ColSQLType          func(col any) string
	AppendNode          func(w *ast.Writer, n ast.Node) error
	AppendOperand       func(w *ast.Writer, n ast.Node) error
	SanitizeNode        func(n ast.Node) ast.Node
	UnwrapNode          func(v any) ast.Node
	UnwrapBoolNode      func(b any) ast.Node
	HasAggregateNode    func(n ast.Node, dialectName string) bool
	SameOrder           func(a, b ast.Node) bool
	TableSourceFromNode func(name string, n ast.Node) any
}

var registered Hooks

func Register(h Hooks) { registered = h }

func InspectClient(client any) (dialectName, schemaOverride string, err error) {
	if registered.InspectClient == nil {
		return "", "", errNotRegistered
	}
	return registered.InspectClient(client)
}

func ExecOnClient(ctx context.Context, client any, op, table, query string, args []any) (rowsAffected, lastInsertID int64, lastInsertErr, err error) {
	if registered.ExecOnClient == nil {
		return 0, 0, nil, errNotRegistered
	}
	return registered.ExecOnClient(ctx, client, op, table, query, args)
}

func ColSQLType(col any) string {
	if registered.ColSQLType == nil {
		return ""
	}
	return registered.ColSQLType(col)
}

func AppendNode(w *ast.Writer, n ast.Node) error {
	if registered.AppendNode == nil {
		return errNotRegistered
	}
	return registered.AppendNode(w, n)
}

func AppendOperand(w *ast.Writer, n ast.Node) error {
	if registered.AppendOperand == nil {
		return errNotRegistered
	}
	return registered.AppendOperand(w, n)
}

func SanitizeNode(n ast.Node) ast.Node {
	if registered.SanitizeNode == nil {
		return n
	}
	return registered.SanitizeNode(n)
}

func UnwrapNode(v any) ast.Node {
	if registered.UnwrapNode == nil {
		return nil
	}
	return registered.UnwrapNode(v)
}

func UnwrapBoolNode(b any) ast.Node {
	if registered.UnwrapBoolNode == nil {
		return nil
	}
	return registered.UnwrapBoolNode(b)
}

func HasAggregateNode(n ast.Node, dialectName string) bool {
	if registered.HasAggregateNode == nil {
		return false
	}
	return registered.HasAggregateNode(n, dialectName)
}

func SameOrder(a, b ast.Node) bool {
	if registered.SameOrder == nil {
		return false
	}
	return registered.SameOrder(a, b)
}

func TableSourceFromNode(name string, n ast.Node) any {
	if registered.TableSourceFromNode == nil {
		return nil
	}
	return registered.TableSourceFromNode(name, n)
}
