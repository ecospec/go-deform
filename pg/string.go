package pg

import (
	"fmt"
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

func ASCII(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("ASCII", unwrapExpr(s))
}

func BitLength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("BIT_LENGTH", unwrapExpr(s))
}

func BTrim(s deform.Expr[string], chars ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(chars) > 1 {
		return errorExpr[string](fmt.Errorf("pg: BTrim accepts at most 1 chars argument"))
	}
	args := []ast.Node{unwrapExpr(s)}
	if len(chars) == 1 {
		args = append(args, unwrapExpr(chars[0]))
	}
	return funcExpr[string]("BTRIM", args...)
}

// Casefold emits CASEFOLD(s) (PostgreSQL 18+).
func Casefold(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("CASEFOLD", unwrapExpr(s))
}

func CharLength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("CHAR_LENGTH", unwrapExpr(s))
}

func CharacterLength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("CHARACTER_LENGTH", unwrapExpr(s))
}

func Chr[N any](code deform.Expr[N]) deform.ScalarExpr[string] {
	return funcExpr[string]("CHR", unwrapExpr(code))
}

func Concat(args ...ast.Node) deform.ScalarExpr[string] {
	if len(args) == 0 {
		return errorExpr[string](fmt.Errorf("pg: Concat requires at least one argument"))
	}
	return funcExpr[string]("CONCAT", args...)
}

func ConcatWS(sep deform.Expr[string], args ...ast.Node) deform.ScalarExpr[string] {
	all := make([]ast.Node, 1+len(args))
	all[0] = unwrapExpr(sep)
	copy(all[1:], args)
	return funcExpr[string]("CONCAT_WS", all...)
}

func Format(fmtStr deform.Expr[string], args ...ast.Node) deform.ScalarExpr[string] {
	all := make([]ast.Node, 1+len(args))
	all[0] = unwrapExpr(fmtStr)
	copy(all[1:], args)
	return funcExpr[string]("FORMAT", all...)
}

func Initcap(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("INITCAP", unwrapExpr(s))
}

func Left[N any](s deform.Expr[string], n deform.Expr[N]) deform.ScalarExpr[string] {
	return funcExpr[string]("LEFT", unwrapExpr(s), unwrapExpr(n))
}

func Length(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("LENGTH", unwrapExpr(s))
}

func Lower(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("LOWER", unwrapExpr(s))
}

func LPad[N any](s deform.Expr[string], length deform.Expr[N], fill ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(fill) > 1 {
		return errorExpr[string](fmt.Errorf("pg: LPad accepts at most 1 fill argument"))
	}
	args := []ast.Node{unwrapExpr(s), unwrapExpr(length)}
	if len(fill) == 1 {
		args = append(args, unwrapExpr(fill[0]))
	}
	return funcExpr[string]("LPAD", args...)
}

func LTrim(s deform.Expr[string], chars ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(chars) > 1 {
		return errorExpr[string](fmt.Errorf("pg: LTrim accepts at most 1 chars argument"))
	}
	args := []ast.Node{unwrapExpr(s)}
	if len(chars) == 1 {
		args = append(args, unwrapExpr(chars[0]))
	}
	return funcExpr[string]("LTRIM", args...)
}

func MD5(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("MD5", unwrapExpr(s))
}

func validateUnicodeNormForm(form string) (string, error) {
	upper := strings.ToUpper(strings.TrimSpace(form))
	switch upper {
	case "NFC", "NFD", "NFKC", "NFKD":
		return upper, nil
	default:
		return "", fmt.Errorf("pg: invalid Unicode normalization form %q", form)
	}
}

// Normalize emits NORMALIZE(s [, NFC|NFD|NFKC|NFKD]).
func Normalize(s deform.Expr[string], form ...string) deform.ScalarExpr[string] {
	if len(form) > 1 {
		return errorExpr[string](fmt.Errorf("pg: Normalize accepts at most 1 form argument"))
	}
	args := []ast.Node{unwrapExpr(s)}
	if len(form) == 1 {
		norm, err := validateUnicodeNormForm(form[0])
		if err != nil {
			return errorExpr[string](err)
		}
		args = append(args, litSQLNode(norm))
	}
	return funcExpr[string]("NORMALIZE", args...)
}

// IsNormalized emits IS_NORMALIZED(s [, 'NFC'|'NFD'|'NFKC'|'NFKD']).
func IsNormalized(s deform.Expr[string], form ...string) deform.BoolExpr {
	if len(form) > 1 {
		return errorBool(fmt.Errorf("pg: IsNormalized accepts at most 1 form argument"))
	}
	args := []ast.Node{unwrapExpr(s)}
	if len(form) == 1 {
		norm, err := validateUnicodeNormForm(form[0])
		if err != nil {
			return errorBool(err)
		}
		args = append(args, quotedLitNode(norm))
	}
	return funcBool("IS_NORMALIZED", args...)
}

func OctetLength(s deform.Expr[string]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("OCTET_LENGTH", unwrapExpr(s))
}

// Overlay emits OVERLAY(s PLACING placing FROM from [FOR count]).
func Overlay(s, placing deform.Expr[string], from ast.Node, count ...ast.Node) deform.ScalarExpr[string] {
	if len(count) > 1 {
		return errorExpr[string](fmt.Errorf("pg: Overlay accepts at most 1 count argument"))
	}
	cs, cp, cf := unwrapExpr(s), unwrapExpr(placing), sanitizeASTNode(from)
	children := []ast.Node{cs, cp, cf}
	var ccnt ast.Node
	if len(count) == 1 {
		ccnt = sanitizeASTNode(count[0])
		children = append(children, ccnt)
	}
	return deform.ExprFromNode[string](&customASTNode{
		kind:     "overlay",
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("OVERLAY(")
			if err := deform.AppendNode(w, cs); err != nil {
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

func ParseIdent(s deform.Expr[string], strict ...deform.Expr[bool]) deform.ScalarExpr[Array[string]] {
	if len(strict) > 1 {
		return errorExpr[Array[string]](fmt.Errorf("pg: ParseIdent accepts at most 1 strict argument"))
	}
	args := []ast.Node{unwrapExpr(s)}
	if len(strict) == 1 {
		args = append(args, unwrapExpr(strict[0]))
	}
	return funcExpr[Array[string]]("PARSE_IDENT", args...)
}

// Position emits POSITION(substr IN s).
func Position(substr, s deform.Expr[string]) deform.ScalarExpr[int64] {
	csub, cs := unwrapExpr(substr), unwrapExpr(s)
	return deform.ExprFromNode[int64](&customASTNode{
		kind:     "position",
		children: []ast.Node{csub, cs},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("POSITION(")
			if err := deform.AppendNode(w, csub); err != nil {
				return err
			}
			w.WriteString(" IN ")
			if err := deform.AppendNode(w, cs); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func QuoteIdent(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("QUOTE_IDENT", unwrapExpr(s))
}

func QuoteLiteral(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("QUOTE_LITERAL", unwrapExpr(s))
}

func QuoteNullable(s ast.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("QUOTE_NULLABLE", sanitizeASTNode(s))
}

func RegexpCount(s, pattern deform.Expr[string], opts ...ast.Node) deform.ScalarExpr[int64] {
	args := make([]ast.Node, 2+len(opts))
	args[0] = unwrapExpr(s)
	args[1] = unwrapExpr(pattern)
	copy(args[2:], opts)
	return funcExpr[int64]("REGEXP_COUNT", args...)
}

func RegexpInstr(s, pattern deform.Expr[string], opts ...ast.Node) deform.ScalarExpr[int64] {
	args := make([]ast.Node, 2+len(opts))
	args[0] = unwrapExpr(s)
	args[1] = unwrapExpr(pattern)
	copy(args[2:], opts)
	return funcExpr[int64]("REGEXP_INSTR", args...)
}

func RegexpLike(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.BoolExpr {
	if len(flags) > 1 {
		return errorBool(fmt.Errorf("pg: RegexpLike accepts at most 1 flags argument"))
	}
	args := []ast.Node{unwrapExpr(s), unwrapExpr(pattern)}
	if len(flags) == 1 {
		args = append(args, unwrapExpr(flags[0]))
	}
	return funcBool("REGEXP_LIKE", args...)
}

func RegexpMatch(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	if len(flags) > 1 {
		return errorExpr[Array[string]](fmt.Errorf("pg: RegexpMatch accepts at most 1 flags argument"))
	}
	args := []ast.Node{unwrapExpr(s), unwrapExpr(pattern)}
	if len(flags) == 1 {
		args = append(args, unwrapExpr(flags[0]))
	}
	return funcExpr[Array[string]]("REGEXP_MATCH", args...)
}

func RegexpMatches(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	if len(flags) > 1 {
		return errorExpr[Array[string]](fmt.Errorf("pg: RegexpMatches accepts at most 1 flags argument"))
	}
	args := []ast.Node{unwrapExpr(s), unwrapExpr(pattern)}
	if len(flags) == 1 {
		args = append(args, unwrapExpr(flags[0]))
	}
	return funcExpr[Array[string]]("REGEXP_MATCHES", args...)
}

func RegexpReplace(s, pattern, replacement deform.Expr[string], opts ...ast.Node) deform.ScalarExpr[string] {
	args := make([]ast.Node, 3+len(opts))
	args[0] = unwrapExpr(s)
	args[1] = unwrapExpr(pattern)
	args[2] = unwrapExpr(replacement)
	copy(args[3:], opts)
	return funcExpr[string]("REGEXP_REPLACE", args...)
}

func RegexpSplitToArray(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[Array[string]] {
	if len(flags) > 1 {
		return errorExpr[Array[string]](fmt.Errorf("pg: RegexpSplitToArray accepts at most 1 flags argument"))
	}
	args := []ast.Node{unwrapExpr(s), unwrapExpr(pattern)}
	if len(flags) == 1 {
		args = append(args, unwrapExpr(flags[0]))
	}
	return funcExpr[Array[string]]("REGEXP_SPLIT_TO_ARRAY", args...)
}

func RegexpSplitToTable(s, pattern deform.Expr[string], flags ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(flags) > 1 {
		return errorExpr[string](fmt.Errorf("pg: RegexpSplitToTable accepts at most 1 flags argument"))
	}
	args := []ast.Node{unwrapExpr(s), unwrapExpr(pattern)}
	if len(flags) == 1 {
		args = append(args, unwrapExpr(flags[0]))
	}
	return funcExpr[string]("REGEXP_SPLIT_TO_TABLE", args...)
}

func RegexpSubstr(s, pattern deform.Expr[string], opts ...ast.Node) deform.ScalarExpr[string] {
	args := make([]ast.Node, 2+len(opts))
	args[0] = unwrapExpr(s)
	args[1] = unwrapExpr(pattern)
	copy(args[2:], opts)
	return funcExpr[string]("REGEXP_SUBSTR", args...)
}

func Repeat[N any](s deform.Expr[string], n deform.Expr[N]) deform.ScalarExpr[string] {
	return funcExpr[string]("REPEAT", unwrapExpr(s), unwrapExpr(n))
}

func Replace(s, from, to deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("REPLACE", unwrapExpr(s), unwrapExpr(from), unwrapExpr(to))
}

func Reverse(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("REVERSE", unwrapExpr(s))
}

func Right[N any](s deform.Expr[string], n deform.Expr[N]) deform.ScalarExpr[string] {
	return funcExpr[string]("RIGHT", unwrapExpr(s), unwrapExpr(n))
}

func RPad[N any](s deform.Expr[string], length deform.Expr[N], fill ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(fill) > 1 {
		return errorExpr[string](fmt.Errorf("pg: RPad accepts at most 1 fill argument"))
	}
	args := []ast.Node{unwrapExpr(s), unwrapExpr(length)}
	if len(fill) == 1 {
		args = append(args, unwrapExpr(fill[0]))
	}
	return funcExpr[string]("RPAD", args...)
}

func RTrim(s deform.Expr[string], chars ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(chars) > 1 {
		return errorExpr[string](fmt.Errorf("pg: RTrim accepts at most 1 chars argument"))
	}
	args := []ast.Node{unwrapExpr(s)}
	if len(chars) == 1 {
		args = append(args, unwrapExpr(chars[0]))
	}
	return funcExpr[string]("RTRIM", args...)
}

func SplitPart[N any](s, delimiter deform.Expr[string], field deform.Expr[N]) deform.ScalarExpr[string] {
	return funcExpr[string]("SPLIT_PART", unwrapExpr(s), unwrapExpr(delimiter), unwrapExpr(field))
}

func StartsWith(s, prefix deform.Expr[string]) deform.BoolExpr {
	return funcBool("STARTS_WITH", unwrapExpr(s), unwrapExpr(prefix))
}

func Strpos(s, substr deform.Expr[string]) deform.ScalarExpr[int64] {
	return funcExpr[int64]("STRPOS", unwrapExpr(s), unwrapExpr(substr))
}

func Substr(s deform.Expr[string], start ast.Node, count ...ast.Node) deform.ScalarExpr[string] {
	if len(count) > 1 {
		return errorExpr[string](fmt.Errorf("pg: Substr accepts at most 1 count argument"))
	}
	args := []ast.Node{unwrapExpr(s), sanitizeASTNode(start)}
	if len(count) == 1 {
		args = append(args, sanitizeASTNode(count[0]))
	}
	return funcExpr[string]("SUBSTR", args...)
}

// Substring emits SUBSTRING(s FROM start [FOR count]).
func Substring(s deform.Expr[string], start ast.Node, count ...ast.Node) deform.ScalarExpr[string] {
	if len(count) > 1 {
		return errorExpr[string](fmt.Errorf("pg: Substring accepts at most 1 count argument"))
	}
	cs, cstart := unwrapExpr(s), sanitizeASTNode(start)
	children := []ast.Node{cs, cstart}
	var ccnt ast.Node
	if len(count) == 1 {
		ccnt = sanitizeASTNode(count[0])
		children = append(children, ccnt)
	}
	return deform.ExprFromNode[string](&customASTNode{
		kind:     "substring_from",
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("SUBSTRING(")
			if err := deform.AppendNode(w, cs); err != nil {
				return err
			}
			w.WriteString(" FROM ")
			if err := deform.AppendNode(w, cstart); err != nil {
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

// SubstringPattern emits SUBSTRING(s FROM pattern).
func SubstringPattern(s, pattern deform.Expr[string]) deform.ScalarExpr[string] {
	return Substring(s, unwrapExpr(pattern))
}

// SubstringSimilar emits SUBSTRING(s SIMILAR pattern ESCAPE escape).
func SubstringSimilar(s, pattern deform.Expr[string], escape string) deform.ScalarExpr[string] {
	if err := validateEscapeChar(escape); err != nil {
		return errorExpr[string](err)
	}
	cs, cp := unwrapExpr(s), unwrapExpr(pattern)
	return deform.ExprFromNode[string](&customASTNode{
		kind:     "substring_similar",
		key:      escape,
		children: []ast.Node{cs, cp},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("SUBSTRING(")
			if err := deform.AppendNode(w, cs); err != nil {
				return err
			}
			w.WriteString(" SIMILAR ")
			if err := deform.AppendNode(w, cp); err != nil {
				return err
			}
			w.WriteString(" ESCAPE ")
			if err := ast.WriteSingleQuotedLiteral(w, escape); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func ToASCII(s deform.Expr[string], encoding ...deform.Expr[string]) deform.ScalarExpr[string] {
	if len(encoding) > 1 {
		return errorExpr[string](fmt.Errorf("pg: ToASCII accepts at most 1 encoding argument"))
	}
	args := []ast.Node{unwrapExpr(s)}
	if len(encoding) == 1 {
		args = append(args, unwrapExpr(encoding[0]))
	}
	return funcExpr[string]("TO_ASCII", args...)
}

func ToHex[V any](n deform.Expr[V]) deform.ScalarExpr[string] {
	return funcExpr[string]("TO_HEX", unwrapExpr(n))
}

func Translate(s, from, to deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("TRANSLATE", unwrapExpr(s), unwrapExpr(from), unwrapExpr(to))
}

// Trim emits TRIM([LEADING|TRAILING|BOTH] [chars] FROM expr).
// mode may be "", "LEADING", "TRAILING", or "BOTH" (case-insensitive).
// chars may be nil to trim default whitespace.
func Trim(mode string, chars deform.Expr[string], expr deform.Expr[string]) deform.ScalarExpr[string] {
	normMode := strings.ToUpper(strings.TrimSpace(mode))
	switch normMode {
	case "", "LEADING", "TRAILING", "BOTH":
	default:
		return errorExpr[string](fmt.Errorf("pg: invalid TRIM mode %q", mode))
	}
	ce := unwrapExpr(expr)
	children := []ast.Node{ce}
	var cchars ast.Node
	if chars != nil {
		cchars = unwrapExpr(chars)
		children = append(children, cchars)
	}
	return deform.ExprFromNode[string](&customASTNode{
		kind:     "trim",
		key:      normMode,
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("TRIM(")
			hasPrefix := false
			if normMode != "" {
				w.WriteString(normMode)
				hasPrefix = true
			}
			if cchars != nil {
				if hasPrefix {
					w.WriteByte(' ')
				}
				if err := deform.AppendNode(w, cchars); err != nil {
					return err
				}
				hasPrefix = true
			}
			if hasPrefix {
				w.WriteString(" FROM ")
			}
			if err := deform.AppendNode(w, ce); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func UnicodeAssigned(s deform.Expr[string]) deform.BoolExpr {
	return funcBool("UNICODE_ASSIGNED", unwrapExpr(s))
}

func Upper(s deform.Expr[string]) deform.ScalarExpr[string] {
	return funcExpr[string]("UPPER", unwrapExpr(s))
}
