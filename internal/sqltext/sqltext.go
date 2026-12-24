// Package sqltext holds the type of SQL text parameters.
package sqltext

// Constant_orUseUnsafeSQL accepts untyped string constants and rejects variables.
// The compiler prints its name, so the name is the hint.
type Constant_orUseUnsafeSQL string
