package sqltext

import (
	"fmt"
	"strings"
)

// ValidateSQLType validates a SQL/PostgreSQL type name (e.g. "uuid", "bigint",
// "numeric(38,18)", "timestamp(6) with time zone", "uuid[]", "public.my_enum",
// "geometry(Point, 4326)") using a strict allowlist grammar that rejects arbitrary
// multi-word SQL expressions and operator/function injections.
func ValidateSQLType(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", fmt.Errorf("empty type name")
	}
	if strings.IndexByte(s, 0) >= 0 {
		return "", fmt.Errorf("NUL byte in type name")
	}
	if strings.ContainsAny(s, "';\\`\n\r\t#$") || strings.Contains(s, "--") || strings.Contains(s, "/*") || strings.Contains(s, "*/") {
		return "", fmt.Errorf("disallowed token in %q", raw)
	}
	base := s
	for strings.HasSuffix(base, "]") {
		open := strings.LastIndexByte(base, '[')
		if open < 0 {
			return "", fmt.Errorf("unmatched ']' in %q", raw)
		}
		inner := base[open+1 : len(base)-1]
		if inner != "" && !isAllDigits(inner) {
			return "", fmt.Errorf("invalid array bound %q in %q", inner, raw)
		}
		base = strings.TrimSpace(base[:open])
	}
	if base == "" || strings.ContainsAny(base, "[]") {
		return "", fmt.Errorf("invalid base type in %q", raw)
	}
	if !isValidSQLBaseType(base) {
		return "", fmt.Errorf("unsupported or malformed type %q", raw)
	}
	return s, nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isValidTypeParams(paramStr string, maxArgs int) bool {
	return isValidTypeParamsWithIdent(paramStr, maxArgs, false)
}

func isValidTypeParamsWithIdent(paramStr string, maxArgs int, allowIdent bool) bool {
	if paramStr == "" {
		return false
	}
	parts := strings.Split(paramStr, ",")
	if len(parts) > maxArgs {
		return false
	}
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			return false
		}
		if allowIdent && IsValidUnquotedTypeIdent(p) {
			continue
		}
		if i == 1 && strings.HasPrefix(p, "-") {
			p = p[1:]
		}
		if !isAllDigits(p) {
			return false
		}
	}
	return true
}

// IsValidUnquotedTypeIdent reports whether s is a valid ASCII unquoted SQL type identifier.
func IsValidUnquotedTypeIdent(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isLetter := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || c == '_'
		isDigit := c >= '0' && c <= '9'
		if !isLetter && (i == 0 || !isDigit) {
			return false
		}
	}
	return true
}

// ParseTypeIdentSegment parses a leading quoted or unquoted SQL identifier segment.
func ParseTypeIdentSegment(s string) (rest string, ok bool) {
	if s == "" {
		return "", false
	}
	if s[0] == '"' {
		i := 1
		for i < len(s) {
			if s[i] == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					i += 2
					continue
				}
				if i == 1 {
					return "", false
				}
				return s[i+1:], true
			}
			i++
		}
		return "", false
	}
	i := 0
	for i < len(s) && s[i] != '.' && s[i] != '(' && s[i] != ' ' {
		i++
	}
	if !IsValidUnquotedTypeIdent(s[:i]) {
		return "", false
	}
	return s[i:], true
}

func collapseSpacesLower(s string) string {
	return strings.Join(strings.Fields(strings.ToLower(s)), " ")
}

func isValidSQLBaseType(base string) bool {
	norm := collapseSpacesLower(base)
	if norm == "double precision" {
		return true
	}
	for _, prefix := range []string{"character varying", "character", "bit varying"} {
		if norm == prefix {
			return true
		}
		if strings.HasPrefix(norm, prefix+"(") || strings.HasPrefix(norm, prefix+" (") {
			open := strings.IndexByte(norm, '(')
			closeIdx := strings.LastIndexByte(norm, ')')
			return closeIdx == len(norm)-1 && isValidTypeParams(norm[open+1:closeIdx], 1)
		}
	}
	for _, tzKw := range []string{"timestamptz", "timetz"} {
		if norm == tzKw {
			return true
		}
		if rest, ok := strings.CutPrefix(norm, tzKw); ok {
			rest = strings.TrimSpace(rest)
			if strings.HasPrefix(rest, "(") && strings.HasSuffix(rest, ")") {
				return isValidTypeParams(rest[1:len(rest)-1], 1)
			}
			if strings.HasPrefix(rest, "(") {
				return false
			}
		}
	}
	for _, baseKw := range []string{"timestamp", "time"} {
		if norm == baseKw {
			return true
		}
		if rest, ok := strings.CutPrefix(norm, baseKw); ok && (rest[0] == '(' || rest[0] == ' ') {
			rest = strings.TrimSpace(rest)
			if strings.HasPrefix(rest, "(") {
				closeIdx := strings.IndexByte(rest, ')')
				if closeIdx < 0 || !isValidTypeParams(rest[1:closeIdx], 1) {
					return false
				}
				rest = strings.TrimSpace(rest[closeIdx+1:])
			}
			return rest == "" || rest == "with time zone" || rest == "without time zone"
		}
	}
	if norm == "interval" {
		return true
	}
	if rest, ok := strings.CutPrefix(norm, "interval "); ok {
		return isValidIntervalQualifier(rest)
	}
	if strings.HasPrefix(norm, "interval(") {
		closeIdx := strings.IndexByte(norm, ')')
		return closeIdx == len(norm)-1 && isValidTypeParams(norm[len("interval("):closeIdx], 1)
	}

	// Single identifier or schema.ident with optional (p[, s]).
	rest, ok := ParseTypeIdentSegment(base)
	if !ok {
		return false
	}
	if strings.HasPrefix(rest, ".") {
		rest, ok = ParseTypeIdentSegment(rest[1:])
		if !ok {
			return false
		}
	}
	rest = strings.TrimSpace(rest)
	if rest == "" {
		return true
	}
	if strings.HasPrefix(rest, "(") && strings.HasSuffix(rest, ")") {
		typeName := strings.ToLower(strings.TrimSpace(base[:len(base)-len(rest)]))
		if dot := strings.LastIndexByte(typeName, '.'); dot >= 0 {
			typeName = typeName[dot+1:]
		}
		allowIdent := typeName == "geometry" || typeName == "geography"
		return isValidTypeParamsWithIdent(rest[1:len(rest)-1], 2, allowIdent)
	}
	return false
}

func isValidIntervalQualifier(q string) bool {
	if open := strings.IndexByte(q, '('); open >= 0 {
		closeIdx := strings.LastIndexByte(q, ')')
		if closeIdx != len(q)-1 || !isValidTypeParams(q[open+1:closeIdx], 1) {
			return false
		}
		field := strings.TrimSpace(q[:open])
		return field == "second" || field == "day to second" || field == "hour to second" || field == "minute to second"
	}
	switch q {
	case "year", "month", "day", "hour", "minute", "second",
		"year to month", "day to hour", "day to minute", "day to second",
		"hour to minute", "hour to second", "minute to second":
		return true
	}
	return false
}
