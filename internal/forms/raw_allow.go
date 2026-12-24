package forms

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/ecospec/go-deform/internal/ir"
)

// RawKind classifies a raw SQL statement for placement, read-only, literal-binding, and error rules.
type RawKind uint8

const (
	RawUnknown   RawKind = iota
	RawRead              // SELECT, VALUES, TABLE, SHOW, EXPLAIN (without ANALYZE write), WITH...SELECT
	RawWrite             // INSERT, UPDATE, DELETE, MERGE, REPLACE, WITH...INSERT/UPDATE/DELETE
	RawDDL               // CREATE, ALTER, DROP, TRUNCATE, RENAME, COMMENT, GRANT, REVOKE, ...
	RawTxControl         // BEGIN, START TRANSACTION, COMMIT, ROLLBACK, SAVEPOINT, RELEASE
	RawCall              // CALL / DO
	RawSession           // SET, RESET, DISCARD, PRAGMA, USE, LOAD, ...
	RawXA                // XA ... (refused everywhere)
)

// RawClass is the result of inspecting a raw SQL statement against the dialect allowlist.
type RawClass struct {
	Kind          RawKind
	FirstVerb     string
	Places        ir.Place
	Writes        bool
	Commits       bool
	BindParams    bool // true when ? placeholders bind as parameters instead of literals
	RequireSP     bool // true for MySQL CALL inside tx
	AllowInTxFlag bool // true when .AllowInTx() lets it run in tx (not for MySQL implicit-commit or XA)
	RejectReason  string
	IsCreateTemp  bool
	IsDropTemp    bool
	IsCreateTblAs bool
	IsPragma      bool
	IsExplain     bool
	IsWith        bool
}

// ValidateRawSyntax checks raw SQL text for balanced quotes (including PG dollar quotes), comments,
// semicolons, positional $n parameters, and malformed ?ident tokens.
func ValidateRawSyntax(db ir.Databases, text string, trailingComment bool) error {
	n := len(text)
	i := 0
	for i < n {
		c := text[i]
		// Line comments: --, and # on MySQL
		if c == '-' && i+1 < n && text[i+1] == '-' {
			end := strings.IndexByte(text[i+2:], '\n')
			if end < 0 {
				if trailingComment {
					return fmt.Errorf("line comment -- cannot end raw SQL when Commented() is set")
				}
				break
			}
			i += 2 + end + 1
			continue
		}
		if c == '#' && db == ir.MySQL {
			end := strings.IndexByte(text[i+1:], '\n')
			if end < 0 {
				if trailingComment {
					return fmt.Errorf("line comment # cannot end raw SQL when Commented() is set")
				}
				break
			}
			i += 1 + end + 1
			continue
		}
		// Block comments /* ... */ (nested on PostgreSQL)
		if c == '/' && i+1 < n && text[i+1] == '*' {
			depth := 1
			i += 2
			for i < n && depth > 0 {
				if db == ir.PostgreSQL && text[i] == '/' && i+1 < n && text[i+1] == '*' {
					depth++
					i += 2
				} else if text[i] == '*' && i+1 < n && text[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
			if depth != 0 {
				return fmt.Errorf("unclosed block comment /*")
			}
			continue
		}
		// Single-quoted string
		if c == '\'' {
			i++
			closed := false
			for i < n {
				if text[i] == '\'' {
					if i+1 < n && text[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				if db == ir.MySQL && text[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			if !closed {
				return fmt.Errorf("unclosed single-quoted string")
			}
			continue
		}
		// Double-quoted identifier (or string on MySQL without ANSI_QUOTES)
		if c == '"' {
			i++
			closed := false
			for i < n {
				if text[i] == '"' {
					if i+1 < n && text[i+1] == '"' {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return fmt.Errorf("unclosed double-quoted token")
			}
			continue
		}
		// Backtick identifier (MySQL / SQLite)
		if c == '`' && db != ir.PostgreSQL {
			i++
			closed := false
			for i < n {
				if text[i] == '`' {
					if i+1 < n && text[i+1] == '`' {
						i += 2
						continue
					}
					i++
					closed = true
					break
				}
				i++
			}
			if !closed {
				return fmt.Errorf("unclosed backtick identifier")
			}
			continue
		}
		// Dollar-quote or positional $n on PostgreSQL
		if c == '$' {
			if tag, tagLen, ok := matchDollarQuote(text[i:]); ok && db == ir.PostgreSQL {
				i += tagLen
				end := strings.Index(text[i:], tag)
				if end < 0 {
					return fmt.Errorf("unclosed dollar-quoted string %s", tag)
				}
				i += end + tagLen
				continue
			}
			if i+1 < n && text[i+1] >= '0' && text[i+1] <= '9' {
				return fmt.Errorf("positional placeholder $n is not allowed; use ?")
			}
		}
		if c == ';' {
			return fmt.Errorf("semicolon is not allowed in a single statement")
		}
		if c == '?' {
			if i+1 < n && (unicode.IsLetter(rune(text[i+1])) || text[i+1] == '_') {
				return fmt.Errorf("named placeholder ?name is not allowed; use ?")
			}
		}
		i++
	}
	return nil
}

// matchDollarQuote checks whether s begins with a valid PostgreSQL dollar-quote tag: $$ or $[A-Za-z_][A-Za-z0-9_]*$.
func matchDollarQuote(s string) (tag string, length int, ok bool) {
	if len(s) < 2 || s[0] != '$' {
		return "", 0, false
	}
	if s[1] == '$' {
		return "$$", 2, true
	}
	if !isDollarTagStart(s[1]) {
		return "", 0, false
	}
	for i := 2; i < len(s); i++ {
		if s[i] == '$' {
			return s[:i+1], i + 1, true
		}
		if !isDollarTagCont(s[i]) {
			return "", 0, false
		}
	}
	return "", 0, false
}

func isDollarTagStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isDollarTagCont(b byte) bool {
	return isDollarTagStart(b) || (b >= '0' && b <= '9')
}

// ClassifyRaw inspects a raw SQL statement and returns its placement, write/commit flags, and binding mode.
func ClassifyRaw(db ir.Databases, text string) RawClass {
	toks := scanTokens(db, text, 64)
	if len(toks) == 0 {
		return RawClass{Kind: RawUnknown, Places: onlyC}
	}
	first := toks[0]
	rc := RawClass{FirstVerb: first}

	// Refuse XA everywhere.
	if first == "XA" {
		return RawClass{Kind: RawXA, FirstVerb: first, Places: 0, RejectReason: "XA statements are not supported by deform; run them on the driver connection"}
	}

	// Check MySQL implicit-commit statements (CREATE/DROP TEMPORARY are exceptions).
	if db == ir.MySQL {
		if first == "CREATE" && len(toks) > 1 && (toks[1] == "TEMPORARY" || toks[1] == "TEMP") {
			rc.Kind, rc.IsCreateTemp, rc.Writes, rc.Places = RawDDL, true, true, onlyC
			return rc
		}
		if first == "DROP" && len(toks) > 1 && (toks[1] == "TEMPORARY" || toks[1] == "TEMP") {
			rc.Kind, rc.IsDropTemp, rc.Writes, rc.Places = RawDDL, true, true, onlyC
			return rc
		}
		if first == "CREATE" && hasCreateTableAs(toks) {
			rc.Kind, rc.IsCreateTblAs, rc.Writes, rc.Commits, rc.Places, rc.BindParams = RawDDL, true, true, true, noTx, true
			return rc
		}
		if isMySQLImplicitCommit(toks) {
			rc.Kind, rc.Writes, rc.Commits, rc.Places = RawDDL, true, true, noTx
			if first == "ANALYZE" || first == "CHECK" || first == "OPTIMIZE" || first == "CHECKSUM" {
				rc.Writes = false
			}
			return rc
		}
	}

	// Transaction-only/temp/maintenance commands on PG and SQLite.
	if (db == ir.PostgreSQL || db == ir.SQLite) && (first == "VACUUM" || first == "CHECKPOINT" || first == "REINDEX") {
		rc.Kind, rc.Writes, rc.Places = RawDDL, false, noTx
		return rc
	}
	if db == ir.PostgreSQL && first == "ALTER" && len(toks) > 1 && toks[1] == "SYSTEM" {
		rc.Kind, rc.Writes, rc.Places = RawSession, true, noTx
		return rc
	}
	if (first == "CREATE" || first == "DROP") && len(toks) > 1 && toks[1] == "DATABASE" {
		rc.Kind, rc.Writes, rc.Places = RawDDL, true, noTx
		return rc
	}
	if first == "CREATE" && hasCreateTableAs(toks) {
		rc.Kind, rc.IsCreateTblAs, rc.Writes, rc.Places, rc.BindParams = RawDDL, true, true, pool|conn, true
		rc.AllowInTxFlag = true
		return rc
	}

	// WITH ... SELECT vs WITH ... INSERT/UPDATE/DELETE
	if first == "WITH" {
		rc.IsWith = true
		rc.BindParams = true
		if withMainIsWrite(toks) {
			rc.Kind, rc.Writes, rc.Places, rc.AllowInTxFlag = RawWrite, true, pool|conn, true
		} else {
			rc.Kind, rc.Writes, rc.Places = RawRead, false, anyP
		}
		return rc
	}

	switch first {
	case "SELECT", "VALUES", "TABLE", "SHOW", "FETCH":
		rc.Kind, rc.Writes, rc.Places, rc.BindParams = RawRead, false, anyP, true
		return rc
	case "EXPLAIN":
		rc.Kind, rc.IsExplain, rc.Places, rc.BindParams = RawRead, true, anyP, true
		for _, tok := range toks[1:] {
			if tok == "ANALYZE" {
				if hasWriteVerb(toks[1:]) && db == ir.PostgreSQL {
					rc.Writes = true
				}
			}
		}
		return rc
	case "INSERT", "UPDATE", "DELETE", "MERGE", "REPLACE":
		rc.Kind, rc.Writes, rc.Places, rc.BindParams, rc.AllowInTxFlag = RawWrite, true, anyP, true, true
		return rc
	case "CALL":
		rc.Kind, rc.Writes, rc.BindParams, rc.AllowInTxFlag = RawCall, true, true, true
		if db == ir.MySQL {
			rc.Places = pool | conn | tx | connTx
			rc.RequireSP = true
		} else {
			rc.Places = anyP
		}
		return rc
	case "DO":
		if db == ir.MySQL {
			rc.Kind, rc.Writes, rc.Places, rc.BindParams = RawRead, false, anyP, true
		} else {
			rc.Kind, rc.Writes, rc.Places, rc.AllowInTxFlag = RawWrite, true, pool|conn, true
		}
		return rc
	case "DECLARE":
		rc.Kind, rc.Writes, rc.Places, rc.BindParams = RawRead, false, inAnyT, true
		return rc
	case "ANALYZE":
		rc.Kind, rc.Writes, rc.Places, rc.AllowInTxFlag = RawDDL, false, pool|conn, true
		return rc
	case "PRAGMA":
		rc.Kind, rc.IsPragma, rc.Places = RawSession, true, onlyC
		return rc
	case "SET":
		if db == ir.PostgreSQL && len(toks) > 1 && toks[1] == "LOCAL" {
			rc.Kind, rc.Places = RawSession, inAnyT
			return rc
		}
		rc.Kind, rc.Places = RawSession, onlyC
		return rc
	case "DISCARD", "RESET", "LOAD", "USE", "LOCK", "UNLOCK", "ATTACH", "DETACH":
		rc.Kind, rc.Places = RawSession, onlyC
		return rc
	case "CREATE", "ALTER", "DROP", "RENAME", "TRUNCATE", "GRANT", "REVOKE", "COMMENT":
		rc.Kind, rc.Writes, rc.Places, rc.AllowInTxFlag = RawDDL, true, pool|conn, true
		return rc
	case "BEGIN", "START", "COMMIT", "ROLLBACK", "SAVEPOINT", "RELEASE":
		rc.Kind, rc.Places = RawTxControl, 0
		rc.RejectReason = "use WithinTx, BeginTx, or Savepoint instead of raw transaction control"
		return rc
	}
	// Unknown verb: allowed only on a pinned connection outside a transaction.
	rc.Kind, rc.Places = RawUnknown, conn
	return rc
}

func isMySQLImplicitCommit(toks []string) bool {
	if len(toks) == 0 {
		return false
	}
	switch toks[0] {
	case "CREATE", "ALTER", "DROP", "RENAME", "TRUNCATE", "GRANT", "REVOKE",
		"ANALYZE", "OPTIMIZE", "CHECK", "REPAIR", "CHECKSUM",
		"CHANGE", "RESET", "CLONE", "PURGE":
		return true
	case "START", "STOP":
		return len(toks) > 1 && (toks[1] == "REPLICA" || toks[1] == "SLAVE")
	case "SET":
		if len(toks) > 2 && toks[1] == "DEFAULT" && toks[2] == "ROLE" {
			return true
		}
		if len(toks) > 1 && strings.HasPrefix(toks[1], "AUTOCOMMIT") {
			return true
		}
	}
	return false
}

func hasCreateTableAs(toks []string) bool {
	if len(toks) < 4 || toks[0] != "CREATE" {
		return false
	}
	i := 1
	if toks[i] == "OR" && i+1 < len(toks) && toks[i+1] == "REPLACE" {
		i += 2
	}
	if i < len(toks) && (toks[i] == "TEMPORARY" || toks[i] == "TEMP" || toks[i] == "UNLOGGED") {
		i++
	}
	if i >= len(toks) || toks[i] != "TABLE" {
		return false
	}
	for _, tok := range toks[i+1:] {
		if tok == "AS" {
			return true
		}
	}
	return false
}

func withMainIsWrite(toks []string) bool {
	depth := 0
	for i := 1; i < len(toks); i++ {
		t := toks[i]
		if t == "(" {
			depth++
			continue
		}
		if t == ")" {
			if depth > 0 {
				depth--
			}
			continue
		}
		if depth != 0 {
			continue
		}
		switch t {
		case "INSERT", "UPDATE", "DELETE", "MERGE":
			return true
		case "SELECT", "VALUES", "TABLE":
			return false
		}
	}
	return false
}

func hasWriteVerb(toks []string) bool {
	for _, t := range toks {
		switch t {
		case "INSERT", "UPDATE", "DELETE", "MERGE":
			return true
		}
	}
	return false
}

// scanTokens returns uppercased top-level SQL keywords and parentheses, skipping strings and comments.
func scanTokens(db ir.Databases, text string, limit int) []string {
	var toks []string
	n := len(text)
	i := 0
	for i < n && len(toks) < limit {
		c := text[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			i++
			continue
		}
		if c == '-' && i+1 < n && text[i+1] == '-' {
			end := strings.IndexByte(text[i+2:], '\n')
			if end < 0 {
				break
			}
			i += 2 + end + 1
			continue
		}
		if c == '#' && db == ir.MySQL {
			end := strings.IndexByte(text[i+1:], '\n')
			if end < 0 {
				break
			}
			i += 1 + end + 1
			continue
		}
		if c == '/' && i+1 < n && text[i+1] == '*' {
			i += 2
			depth := 1
			for i < n && depth > 0 {
				if db == ir.PostgreSQL && text[i] == '/' && i+1 < n && text[i+1] == '*' {
					depth++
					i += 2
				} else if text[i] == '*' && i+1 < n && text[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
			continue
		}
		if c == '\'' {
			i++
			for i < n {
				if text[i] == '\'' {
					if i+1 < n && text[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				if db == ir.MySQL && text[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			toks = append(toks, "''")
			continue
		}
		if c == '"' {
			i++
			for i < n {
				if text[i] == '"' {
					if i+1 < n && text[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			toks = append(toks, `""`)
			continue
		}
		if c == '(' || c == ')' {
			toks = append(toks, string(c))
			i++
			continue
		}
		if c == '$' && db == ir.PostgreSQL {
			if tag, l, ok := matchDollarQuote(text[i:]); ok {
				i += l
				if end := strings.Index(text[i:], tag); end >= 0 {
					i += end + l
				} else {
					break
				}
				toks = append(toks, "$$")
				continue
			}
		}
		if isWordChar(c) {
			j := i + 1
			for j < n && isWordChar(text[j]) {
				j++
			}
			toks = append(toks, strings.ToUpper(text[i:j]))
			i = j
			continue
		}
		i++
	}
	return toks
}

func isWordChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}

// SplitRawPlaceholders splits raw SQL text at unquoted, uncommented '?' placeholders.
func SplitRawPlaceholders(db ir.Databases, text string) []string {
	var parts []string
	start := 0
	n := len(text)
	i := 0
	for i < n {
		c := text[i]
		if c == '-' && i+1 < n && text[i+1] == '-' {
			end := strings.IndexByte(text[i+2:], '\n')
			if end < 0 {
				break
			}
			i += 2 + end + 1
			continue
		}
		if c == '#' && db == ir.MySQL {
			end := strings.IndexByte(text[i+1:], '\n')
			if end < 0 {
				break
			}
			i += 1 + end + 1
			continue
		}
		if c == '/' && i+1 < n && text[i+1] == '*' {
			depth := 1
			i += 2
			for i < n && depth > 0 {
				if db == ir.PostgreSQL && text[i] == '/' && i+1 < n && text[i+1] == '*' {
					depth++
					i += 2
				} else if text[i] == '*' && i+1 < n && text[i+1] == '/' {
					depth--
					i += 2
				} else {
					i++
				}
			}
			continue
		}
		if c == '\'' {
			i++
			for i < n {
				if text[i] == '\'' {
					if i+1 < n && text[i+1] == '\'' {
						i += 2
						continue
					}
					i++
					break
				}
				if db == ir.MySQL && text[i] == '\\' && i+1 < n {
					i += 2
					continue
				}
				i++
			}
			continue
		}
		if c == '"' {
			i++
			for i < n {
				if text[i] == '"' {
					if i+1 < n && text[i+1] == '"' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if c == '`' && db != ir.PostgreSQL {
			i++
			for i < n {
				if text[i] == '`' {
					if i+1 < n && text[i+1] == '`' {
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
			continue
		}
		if c == '$' && db == ir.PostgreSQL {
			if tag, l, ok := matchDollarQuote(text[i:]); ok {
				i += l
				if end := strings.Index(text[i:], tag); end >= 0 {
					i += end + l
				} else {
					break
				}
				continue
			}
		}
		if c == '?' {
			parts = append(parts, text[start:i])
			start = i + 1
		}
		i++
	}
	parts = append(parts, text[start:])
	return parts
}

// PGMultiValueGUCs is the exact 5 PostgreSQL string GUCs where a comma splits values (H-9 / D5-7).
var PGMultiValueGUCs = map[string]bool{
	"search_path":               true,
	"temp_tablespaces":          true,
	"local_preload_libraries":   true,
	"session_preload_libraries": true,
	"output_plugin_libraries":   true,
}
