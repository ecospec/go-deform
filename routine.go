package deform

import "github.com/ecospec/go-deform/internal/ir"

// The library declares trigger functions only, because the body of a trigger function can hold statements of
// this library. Any other function or procedure is created with RawStmt, a function is called with fn.Call,
// and a procedure with db.Raw or db.AllSets.

// FunctionDef is a trigger function made by pg.NewTriggerFunc.
type FunctionDef interface{ IRFunctionDef() ir.OpaqueObject }

// CreateFunction writes CREATE FUNCTION for a trigger function (PostgreSQL).
func (c *Client) CreateFunction(f FunctionDef) *CreateStmt {
	return &CreateStmt{c.ddl("CREATE FUNCTION", objClause("FUNCTION", ir.OpenObject(f.IRFunctionDef())))}
}

// DropFunction writes DROP FUNCTION for a trigger function (PostgreSQL).
func (c *Client) DropFunction(f FunctionDef) *DropStmt {
	return &DropStmt{c.ddl("DROP FUNCTION", objClause("FUNCTION", ir.OpenObject(f.IRFunctionDef())))}
}
