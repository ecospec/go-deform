package pg

import (
	"fmt"
	"slices"
	"time"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// ---------------------------------------------------------------------------
// Conditional & Null Helpers
// ---------------------------------------------------------------------------

func Greatest[V any](exprs ...deform.Expr[V]) deform.ScalarExpr[V] {
	if len(exprs) == 0 {
		return errorExpr[V](fmt.Errorf("pg: Greatest requires at least one expression"))
	}
	return funcExpr[V]("GREATEST", unwrapExprs(exprs)...)
}

func Least[V any](exprs ...deform.Expr[V]) deform.ScalarExpr[V] {
	if len(exprs) == 0 {
		return errorExpr[V](fmt.Errorf("pg: Least requires at least one expression"))
	}
	return funcExpr[V]("LEAST", unwrapExprs(exprs)...)
}

func Coalesce[V any](exprs ...deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.Coalesce(exprs...)
}

func NullIf[V any](lhs, rhs deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.NullIf(lhs, rhs)
}

type simpleCaseBranch struct {
	when ast.Node
	then ast.Node
}

// SimpleCaseBuilder builds an immutable PostgreSQL simple CASE expr WHEN ... THEN ... END expression.
type SimpleCaseBuilder[V any] struct {
	subject  ast.Node
	branches []simpleCaseBranch
	err      error
}

// SimpleCase starts a simple CASE <expr> WHEN <val> THEN <then> ... END expression.
func SimpleCase[V any](expr ast.Node) *SimpleCaseBuilder[V] {
	return &SimpleCaseBuilder[V]{subject: sanitizeASTNode(expr)}
}

func (b *SimpleCaseBuilder[V]) When(val any, then deform.Expr[V]) *SimpleCaseBuilder[V] {
	if b == nil {
		return &SimpleCaseBuilder[V]{err: errNilNode}
	}
	if b.err != nil {
		return &SimpleCaseBuilder[V]{err: b.err}
	}
	var whenNode ast.Node
	if n, ok := val.(ast.Node); ok {
		whenNode = sanitizeASTNode(n)
	} else {
		whenNode = valNode(val)
	}
	cloned := slices.Clone(b.branches)
	cloned = append(cloned, simpleCaseBranch{when: whenNode, then: unwrapExpr(then)})
	return &SimpleCaseBuilder[V]{subject: b.subject, branches: cloned}
}

func (b *SimpleCaseBuilder[V]) WhenExpr(val ast.Node, then deform.Expr[V]) *SimpleCaseBuilder[V] {
	if b == nil {
		return &SimpleCaseBuilder[V]{err: errNilNode}
	}
	if b.err != nil {
		return &SimpleCaseBuilder[V]{err: b.err}
	}
	cloned := slices.Clone(b.branches)
	cloned = append(cloned, simpleCaseBranch{when: sanitizeASTNode(val), then: unwrapExpr(then)})
	return &SimpleCaseBuilder[V]{subject: b.subject, branches: cloned}
}

func (b *SimpleCaseBuilder[V]) Else(expr deform.Expr[V]) deform.ScalarExpr[V] {
	if b == nil {
		return errorExpr[V](errNilNode)
	}
	if b.err != nil {
		return errorExpr[V](b.err)
	}
	return b.finish(unwrapExpr(expr))
}

func (b *SimpleCaseBuilder[V]) End() deform.ScalarExpr[V] {
	if b == nil {
		return errorExpr[V](errNilNode)
	}
	if b.err != nil {
		return errorExpr[V](b.err)
	}
	return b.finish(nil)
}

func (b *SimpleCaseBuilder[V]) finish(otherwise ast.Node) deform.ScalarExpr[V] {
	if len(b.branches) == 0 {
		return errorExpr[V](fmt.Errorf("pg: SimpleCase requires at least one WHEN branch"))
	}
	children := make([]ast.Node, 0, 1+2*len(b.branches)+1)
	children = append(children, b.subject)
	for _, br := range b.branches {
		children = append(children, br.when, br.then)
	}
	if otherwise != nil {
		children = append(children, otherwise)
	}
	branches := slices.Clone(b.branches)
	subj := b.subject
	return deform.ExprFromNode[V](&customASTNode{
		kind:         "simple_case",
		key:          len(branches),
		children:     children,
		operandParen: false,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("CASE ")
			if err := deform.AppendNode(w, subj); err != nil {
				return err
			}
			for _, br := range branches {
				w.WriteString(" WHEN ")
				if err := deform.AppendNode(w, br.when); err != nil {
					return err
				}
				w.WriteString(" THEN ")
				if err := deform.AppendNode(w, br.then); err != nil {
					return err
				}
			}
			if otherwise != nil {
				w.WriteString(" ELSE ")
				if err := deform.AppendNode(w, otherwise); err != nil {
					return err
				}
			}
			w.WriteString(" END")
			return nil
		},
	})
}

// ---------------------------------------------------------------------------
// UUID Functions (PG17 & PG18)
// ---------------------------------------------------------------------------

func GenRandomUUID() deform.ScalarExpr[UUID] {
	return funcExpr[UUID]("GEN_RANDOM_UUID")
}

// UUIDv4 emits UUIDV4() (PostgreSQL 18+).
func UUIDv4() deform.ScalarExpr[UUID] {
	return funcExpr[UUID]("UUIDV4")
}

// UUIDv7 emits UUIDV7() (PostgreSQL 18+).
func UUIDv7() deform.ScalarExpr[UUID] {
	return funcExpr[UUID]("UUIDV7")
}

// UUIDv7Shift emits UUIDV7(shift) (PostgreSQL 18+).
func UUIDv7Shift(shift deform.Expr[Interval]) deform.ScalarExpr[UUID] {
	return funcExpr[UUID]("UUIDV7", unwrapExpr(shift))
}

// UUIDExtractTimestamp emits UUID_EXTRACT_TIMESTAMP(u) (PostgreSQL 17+).
func UUIDExtractTimestamp(u deform.Expr[UUID]) deform.ScalarExpr[time.Time] {
	return funcExpr[time.Time]("UUID_EXTRACT_TIMESTAMP", unwrapExpr(u))
}

// UUIDExtractVersion emits UUID_EXTRACT_VERSION(u) (PostgreSQL 17+).
func UUIDExtractVersion(u deform.Expr[UUID]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("UUID_EXTRACT_VERSION", unwrapExpr(u))
}

// ---------------------------------------------------------------------------
// Type / Formatting / System Functions
// ---------------------------------------------------------------------------

func ToChar(expr ast.Node, format deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("TO_CHAR", sanitizeASTNode(expr), unwrapExpr(format))
}

func ToDate(text, format deform.Expr[string]) deform.ScalarExpr[Date] {
	return funcExpr[Date]("TO_DATE", unwrapExpr(text), unwrapExpr(format))
}

func ToNumber(text, format deform.Expr[string]) deform.ScalarExpr[Numeric] {
	return funcExpr[Numeric]("TO_NUMBER", unwrapExpr(text), unwrapExpr(format))
}

// ToBin emits TO_BIN(n) (PostgreSQL 17+).
func ToBin[V any](n deform.Expr[V]) deform.ScalarExpr[string] {
	return funcExpr[string]("TO_BIN", unwrapExpr(n))
}

// ToOct emits TO_OCT(n) (PostgreSQL 17+).
func ToOct[V any](n deform.Expr[V]) deform.ScalarExpr[string] {
	return funcExpr[string]("TO_OCT", unwrapExpr(n))
}

func PGTypeOf(expr ast.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("PG_TYPEOF", sanitizeASTNode(expr))
}

func CurrentDatabase() deform.ScalarExpr[string] {
	return funcExpr[string]("CURRENT_DATABASE")
}

func CurrentSchema() deform.ScalarExpr[string] {
	return funcExpr[string]("CURRENT_SCHEMA")
}

func CurrentUser() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](litSQLNode("CURRENT_USER"))
}

func SessionUser() deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](litSQLNode("SESSION_USER"))
}

func Version() deform.ScalarExpr[string] {
	return funcExpr[string]("VERSION")
}

func NumNonnulls(exprs ...ast.Node) deform.ScalarExpr[int64] {
	if len(exprs) == 0 {
		return errorExpr[int64](fmt.Errorf("pg: NumNonnulls requires at least one expression"))
	}
	return funcExpr[int64]("NUM_NONNULLS", exprs...)
}

func NumNulls(exprs ...ast.Node) deform.ScalarExpr[int64] {
	if len(exprs) == 0 {
		return errorExpr[int64](fmt.Errorf("pg: NumNulls requires at least one expression"))
	}
	return funcExpr[int64]("NUM_NULLS", exprs...)
}

// MergeAction emits MERGE_ACTION() for use in MERGE ... RETURNING (PostgreSQL 17+).
func MergeAction() deform.ScalarExpr[string] {
	return funcExpr[string]("MERGE_ACTION")
}

// ---------------------------------------------------------------------------
// Binary / Bit / Crypto Functions (PG17 & PG18)
// ---------------------------------------------------------------------------

func Encode(data deform.Expr[[]byte], format deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("ENCODE", unwrapExpr(data), unwrapExpr(format))
}

func Decode(data, format deform.Expr[string]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("DECODE", unwrapExpr(data), unwrapExpr(format))
}

func Convert(data deform.Expr[[]byte], srcEncoding, destEncoding deform.Expr[string]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("CONVERT", unwrapExpr(data), unwrapExpr(srcEncoding), unwrapExpr(destEncoding))
}

func ConvertFrom(data deform.Expr[[]byte], srcEncoding deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("CONVERT_FROM", unwrapExpr(data), unwrapExpr(srcEncoding))
}

func ConvertTo(str, destEncoding deform.Expr[string]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("CONVERT_TO", unwrapExpr(str), unwrapExpr(destEncoding))
}

func MD5Bytes(data deform.Expr[[]byte]) deform.ScalarExpr[string] {
	return funcExpr[string]("MD5", unwrapExpr(data))
}

func SHA224(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("SHA224", unwrapExpr(data))
}

func SHA256(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("SHA256", unwrapExpr(data))
}

func SHA384(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("SHA384", unwrapExpr(data))
}

func SHA512(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("SHA512", unwrapExpr(data))
}

func CRC32(data deform.Expr[[]byte]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("CRC32", unwrapExpr(data))
}

// CRC32C emits CRC32C(data) (PostgreSQL 18+).
func CRC32C(data deform.Expr[[]byte]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("CRC32C", unwrapExpr(data))
}

func GetBit(data ast.Node, offset ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("GET_BIT", sanitizeASTNode(data), sanitizeASTNode(offset))
}

func SetBit[V any](data deform.Expr[V], offset, newValue ast.Node) deform.ScalarExpr[V] {
	return funcExpr[V]("SET_BIT", unwrapExpr(data), sanitizeASTNode(offset), sanitizeASTNode(newValue))
}

func GetByte(data deform.Expr[[]byte], offset ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("GET_BYTE", unwrapExpr(data), sanitizeASTNode(offset))
}

func SetByte(data deform.Expr[[]byte], offset, newValue ast.Node) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("SET_BYTE", unwrapExpr(data), sanitizeASTNode(offset), sanitizeASTNode(newValue))
}

func BitCount(data ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("BIT_COUNT", sanitizeASTNode(data))
}

// ReverseBytes emits REVERSE(data) on bytea (PostgreSQL 18+).
func ReverseBytes(data deform.Expr[[]byte]) deform.ScalarExpr[[]byte] {
	return funcExpr[[]byte]("REVERSE", unwrapExpr(data))
}

func SubstrBytes(data deform.Expr[[]byte], start ast.Node, count ...ast.Node) deform.ScalarExpr[[]byte] {
	if len(count) > 1 {
		return errorExpr[[]byte](fmt.Errorf("pg: SubstrBytes accepts at most 1 count argument"))
	}
	args := []ast.Node{unwrapExpr(data), sanitizeASTNode(start)}
	if len(count) == 1 {
		args = append(args, sanitizeASTNode(count[0]))
	}
	return funcExpr[[]byte]("SUBSTR", args...)
}

func OverlayBytes(data, placing deform.Expr[[]byte], from ast.Node, count ...ast.Node) deform.ScalarExpr[[]byte] {
	if len(count) > 1 {
		return errorExpr[[]byte](fmt.Errorf("pg: OverlayBytes accepts at most 1 count argument"))
	}
	cd, cp, cf := unwrapExpr(data), unwrapExpr(placing), sanitizeASTNode(from)
	children := []ast.Node{cd, cp, cf}
	var ccnt ast.Node
	if len(count) == 1 {
		ccnt = sanitizeASTNode(count[0])
		children = append(children, ccnt)
	}
	return deform.ExprFromNode[[]byte](&customASTNode{
		kind:     "overlay_bytes",
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("OVERLAY(")
			if err := deform.AppendNode(w, cd); err != nil {
				return err
			}
			w.WriteString(" PLACING ")
			if err := deform.AppendNode(w, cp); err != nil {
				return err
			}
			w.WriteString(" FROM ")
			if err := deform.AppendNode(w, cf); err != nil {
				return err
			}
			if ccnt != nil {
				w.WriteString(" FOR ")
				if err := deform.AppendNode(w, ccnt); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			return nil
		},
	})
}
