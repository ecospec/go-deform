package pg

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/ast"
)

// ---------------------------------------------------------------------------
// Network / Inet / CIDR / MacAddr Functions & Operators
// ---------------------------------------------------------------------------

func InetAbbrev(addr ast.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("ABBREV", sanitizeASTNode(addr))
}

func InetBroadcast(addr ast.Node) deform.ScalarExpr[Inet] {
	return funcExpr[Inet]("BROADCAST", sanitizeASTNode(addr))
}

func InetFamily(addr ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("FAMILY", sanitizeASTNode(addr))
}

func InetHost(addr ast.Node) deform.ScalarExpr[string] {
	return funcExpr[string]("HOST", sanitizeASTNode(addr))
}

func InetHostmask(addr ast.Node) deform.ScalarExpr[Inet] {
	return funcExpr[Inet]("HOSTMASK", sanitizeASTNode(addr))
}

func InetMasklen(addr ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("MASKLEN", sanitizeASTNode(addr))
}

func InetNetmask(addr ast.Node) deform.ScalarExpr[Inet] {
	return funcExpr[Inet]("NETMASK", sanitizeASTNode(addr))
}

func InetNetwork(addr ast.Node) deform.ScalarExpr[CIDR] {
	return funcExpr[CIDR]("NETWORK", sanitizeASTNode(addr))
}

func InetSetMasklen(addr, masklen ast.Node) deform.ScalarExpr[Inet] {
	return funcExpr[Inet]("SET_MASKLEN", sanitizeASTNode(addr), sanitizeASTNode(masklen))
}

func InetSameFamily(a, b ast.Node) deform.BoolExpr {
	return funcBool("INET_SAME_FAMILY", sanitizeASTNode(a), sanitizeASTNode(b))
}

func InetMerge(a, b ast.Node) deform.ScalarExpr[CIDR] {
	return funcExpr[CIDR]("INET_MERGE", sanitizeASTNode(a), sanitizeASTNode(b))
}

func MacAddr8Set7Bit(mac deform.Expr[MacAddr]) deform.ScalarExpr[MacAddr] {
	return funcExpr[MacAddr]("MACADDR8_SET7BIT", unwrapExpr(mac))
}

func MacTrunc(mac deform.Expr[MacAddr]) deform.ScalarExpr[MacAddr] {
	return funcExpr[MacAddr]("TRUNC", unwrapExpr(mac))
}

func InetContainedBy(lhs, rhs ast.Node) deform.BoolExpr {
	return boolOpExpr("<<", lhs, rhs)
}

func InetContainedByOrEq(lhs, rhs ast.Node) deform.BoolExpr {
	return boolOpExpr("<<=", lhs, rhs)
}

func InetContains(lhs, rhs ast.Node) deform.BoolExpr {
	return boolOpExpr(">>", lhs, rhs)
}

func InetContainsOrEq(lhs, rhs ast.Node) deform.BoolExpr {
	return boolOpExpr(">>=", lhs, rhs)
}

func InetOverlaps(lhs, rhs ast.Node) deform.BoolExpr {
	return boolOpExpr("&&", lhs, rhs)
}

func InetBitNot[V any](addr deform.Expr[V]) deform.ScalarExpr[V] {
	return prefixOpExpr[V]("~", unwrapExpr(addr))
}

func InetBitAnd[V any](lhs, rhs ast.Node) deform.ScalarExpr[V] {
	return opExpr[V]("&", lhs, rhs)
}

func InetBitOr[V any](lhs, rhs ast.Node) deform.ScalarExpr[V] {
	return opExpr[V]("|", lhs, rhs)
}

// ---------------------------------------------------------------------------
// Geometric Functions, Constructors & Operators
// ---------------------------------------------------------------------------

func GeoArea(g ast.Node) deform.ScalarExpr[float64] {
	return funcExpr[float64]("AREA", sanitizeASTNode(g))
}

func GeoCenter(g ast.Node) deform.ScalarExpr[Point] {
	return funcExpr[Point]("CENTER", sanitizeASTNode(g))
}

func GeoDiameter(c deform.Expr[Circle]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("DIAMETER", unwrapExpr(c))
}

func GeoHeight(b deform.Expr[Box]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("HEIGHT", unwrapExpr(b))
}

func GeoWidth(b deform.Expr[Box]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("WIDTH", unwrapExpr(b))
}

func GeoIsClosed(p deform.Expr[Path]) deform.BoolExpr {
	return funcBool("ISCLOSED", unwrapExpr(p))
}

func GeoIsOpen(p deform.Expr[Path]) deform.BoolExpr {
	return funcBool("ISOPEN", unwrapExpr(p))
}

func GeoNPoints(g ast.Node) deform.ScalarExpr[int64] {
	return funcExpr[int64]("NPOINTS", sanitizeASTNode(g))
}

func GeoPClose(p deform.Expr[Path]) deform.ScalarExpr[Path] {
	return funcExpr[Path]("PCLOSE", unwrapExpr(p))
}

func GeoPOpen(p deform.Expr[Path]) deform.ScalarExpr[Path] {
	return funcExpr[Path]("POPEN", unwrapExpr(p))
}

func GeoRadius(c deform.Expr[Circle]) deform.ScalarExpr[float64] {
	return funcExpr[float64]("RADIUS", unwrapExpr(c))
}

func BoundBox(b1, b2 deform.Expr[Box]) deform.ScalarExpr[Box] {
	return funcExpr[Box]("BOUND_BOX", unwrapExpr(b1), unwrapExpr(b2))
}

func MakeBox(p1, p2 deform.Expr[Point]) deform.ScalarExpr[Box] {
	return funcExpr[Box]("BOX", unwrapExpr(p1), unwrapExpr(p2))
}

func MakeCircle(center deform.Expr[Point], radius deform.Expr[float64]) deform.ScalarExpr[Circle] {
	return funcExpr[Circle]("CIRCLE", unwrapExpr(center), unwrapExpr(radius))
}

func MakeLine(p1, p2 deform.Expr[Point]) deform.ScalarExpr[Line] {
	return funcExpr[Line]("LINE", unwrapExpr(p1), unwrapExpr(p2))
}

func MakeLseg(p1, p2 deform.Expr[Point]) deform.ScalarExpr[Lseg] {
	return funcExpr[Lseg]("LSEG", unwrapExpr(p1), unwrapExpr(p2))
}

func MakePath(p deform.Expr[Polygon]) deform.ScalarExpr[Path] {
	return funcExpr[Path]("PATH", unwrapExpr(p))
}

func MakePoint(x, y deform.Expr[float64]) deform.ScalarExpr[Point] {
	return funcExpr[Point]("POINT", unwrapExpr(x), unwrapExpr(y))
}

func MakePolygon(args ...ast.Node) deform.ScalarExpr[Polygon] {
	if len(args) < 1 || len(args) > 2 {
		return errorExpr[Polygon](fmt.Errorf("pg: MakePolygon requires 1 or 2 arguments, got %d", len(args)))
	}
	return funcExpr[Polygon]("POLYGON", args...)
}

func GeoDistance(a, b ast.Node) deform.ScalarExpr[float64] {
	return opExpr[float64]("<->", a, b)
}

func GeoContains(a, b ast.Node) deform.BoolExpr {
	return boolOpExpr("@>", a, b)
}

func GeoContainedBy(a, b ast.Node) deform.BoolExpr {
	return boolOpExpr("<@", a, b)
}

func GeoSame(a, b ast.Node) deform.BoolExpr {
	return boolOpExpr("~=", a, b)
}

// ---------------------------------------------------------------------------
// XML Functions
// ---------------------------------------------------------------------------

// XMLAttr represents a named XML attribute or forest field (expr AS "name").
type XMLAttr struct {
	Name string
	Val  ast.Node
}

// XMLElement emits XMLELEMENT(NAME "name" [, XMLATTRIBUTES(...)] [, content...]).
func XMLElement(name string, attrs []XMLAttr, content ...ast.Node) deform.ScalarExpr[XML] {
	if err := validatePGIdent(name); err != nil {
		return errorExpr[XML](fmt.Errorf("pg: invalid XMLElement name: %w", err))
	}
	var children []ast.Node
	attrNames := make([]string, len(attrs))
	cleanAttrs := make([]XMLAttr, len(attrs))
	for i, a := range attrs {
		if err := validatePGIdent(a.Name); err != nil {
			return errorExpr[XML](fmt.Errorf("pg: invalid XML attribute name: %w", err))
		}
		cv := sanitizeASTNode(a.Val)
		cleanAttrs[i] = XMLAttr{Name: a.Name, Val: cv}
		attrNames[i] = a.Name
		children = append(children, cv)
	}
	cleanContent := make([]ast.Node, len(content))
	for i, c := range content {
		cc := sanitizeASTNode(c)
		cleanContent[i] = cc
		children = append(children, cc)
	}
	return deform.ExprFromNode[XML](&customASTNode{
		kind:     "xml_element",
		key:      [2]any{name, attrNames},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("XMLELEMENT(NAME ")
			w.Dialect().WriteIdent(w, name)
			if len(cleanAttrs) > 0 {
				w.WriteString(", XMLATTRIBUTES(")
				for i, a := range cleanAttrs {
					if i > 0 {
						w.WriteString(", ")
					}
					if err := deform.AppendNode(w, a.Val); err != nil {
						return err
					}
					w.WriteString(" AS ")
					w.Dialect().WriteIdent(w, a.Name)
				}
				w.WriteByte(')')
			}
			for _, c := range cleanContent {
				w.WriteString(", ")
				if err := deform.AppendNode(w, c); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// XMLForest emits XMLFOREST(val1 AS "name1", ...).
func XMLForest(fields ...XMLAttr) deform.ScalarExpr[XML] {
	if len(fields) == 0 {
		return errorExpr[XML](fmt.Errorf("pg: XMLForest requires at least one field"))
	}
	children := make([]ast.Node, len(fields))
	names := make([]string, len(fields))
	clean := make([]XMLAttr, len(fields))
	for i, f := range fields {
		if err := validatePGIdent(f.Name); err != nil {
			return errorExpr[XML](fmt.Errorf("pg: invalid XMLForest field name: %w", err))
		}
		cv := sanitizeASTNode(f.Val)
		clean[i] = XMLAttr{Name: f.Name, Val: cv}
		children[i] = cv
		names[i] = f.Name
	}
	return deform.ExprFromNode[XML](&customASTNode{
		kind:     "xml_forest",
		key:      names,
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("XMLFOREST(")
			for i, f := range clean {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := deform.AppendNode(w, f.Val); err != nil {
					return err
				}
				w.WriteString(" AS ")
				w.Dialect().WriteIdent(w, f.Name)
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func XMLConcat(xmls ...deform.Expr[XML]) deform.ScalarExpr[XML] {
	if len(xmls) == 0 {
		return errorExpr[XML](fmt.Errorf("pg: XMLConcat requires at least one XML expression"))
	}
	return funcExpr[XML]("XMLCONCAT", unwrapExprs(xmls)...)
}

func XMLComment(text deform.Expr[string]) deform.ScalarExpr[XML] {
	return funcExpr[XML]("XMLCOMMENT", unwrapExpr(text))
}

func XMLPI(name string, content ...deform.Expr[string]) deform.ScalarExpr[XML] {
	if err := validatePGIdent(name); err != nil {
		return errorExpr[XML](fmt.Errorf("pg: invalid XMLPI target: %w", err))
	}
	if len(content) > 1 {
		return errorExpr[XML](fmt.Errorf("pg: XMLPI accepts at most 1 content expression"))
	}
	var children []ast.Node
	var cc ast.Node
	if len(content) == 1 {
		cc = unwrapExpr(content[0])
		children = []ast.Node{cc}
	}
	return deform.ExprFromNode[XML](&customASTNode{
		kind:     "xml_pi",
		key:      name,
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.WriteString("XMLPI(NAME ")
			w.Dialect().WriteIdent(w, name)
			if cc != nil {
				w.WriteString(", ")
				if err := deform.AppendNode(w, cc); err != nil {
					return err
				}
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// XMLRoot emits XMLROOT(xml, VERSION 'ver'|NO VALUE [, STANDALONE YES|NO|NO VALUE]).
func XMLRoot(xml deform.Expr[XML], version string, standalone ...string) deform.ScalarExpr[XML] {
	if len(standalone) > 1 {
		return errorExpr[XML](fmt.Errorf("pg: XMLRoot accepts at most 1 standalone argument"))
	}
	if strings.IndexByte(version, 0) >= 0 {
		return errorExpr[XML](fmt.Errorf("pg: XMLRoot version contains NUL byte"))
	}
	var stand string
	if len(standalone) == 1 {
		norm := strings.Join(strings.Fields(strings.ToUpper(standalone[0])), " ")
		switch norm {
		case "YES", "NO", "NO VALUE":
			stand = norm
		default:
			return errorExpr[XML](fmt.Errorf("pg: invalid XMLRoot STANDALONE value %q (must be YES, NO, or NO VALUE)", standalone[0]))
		}
	}
	cx := unwrapExpr(xml)
	return deform.ExprFromNode[XML](&customASTNode{
		kind:     "xml_root",
		key:      [2]string{version, stand},
		children: []ast.Node{cx},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("XMLROOT(")
			if err := deform.AppendNode(w, cx); err != nil {
				return err
			}
			w.WriteString(", VERSION ")
			if version == "" {
				w.WriteString("NO VALUE")
			} else {
				if err := ast.WriteSingleQuotedLiteral(w, version); err != nil {
					return err
				}
			}
			if stand != "" {
				w.WriteString(", STANDALONE ")
				w.WriteString(stand)
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func validateXMLKind(kind string) (string, error) {
	upper := strings.ToUpper(strings.TrimSpace(kind))
	switch upper {
	case "DOCUMENT", "CONTENT":
		return upper, nil
	default:
		return "", fmt.Errorf("pg: XML kind must be DOCUMENT or CONTENT, got %q", kind)
	}
}

// XMLParse emits XMLPARSE(DOCUMENT|CONTENT content).
func XMLParse(kind string, content deform.Expr[string]) deform.ScalarExpr[XML] {
	validKind, err := validateXMLKind(kind)
	if err != nil {
		return errorExpr[XML](err)
	}
	cc := unwrapExpr(content)
	return deform.ExprFromNode[XML](&customASTNode{
		kind:     "xml_parse",
		key:      validKind,
		children: []ast.Node{cc},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("XMLPARSE(")
			w.WriteString(validKind)
			w.WriteByte(' ')
			if err := deform.AppendNode(w, cc); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

// XMLSerialize emits XMLSERIALIZE(DOCUMENT|CONTENT xml AS pgType).
func XMLSerialize(kind string, xml deform.Expr[XML], pgType Type) deform.ScalarExpr[string] {
	validKind, err := validateXMLKind(kind)
	if err != nil {
		return errorExpr[string](err)
	}
	validType, err := validatePGType(string(pgType))
	if err != nil {
		return errorExpr[string](err)
	}
	cx := unwrapExpr(xml)
	return deform.ExprFromNode[string](&customASTNode{
		kind:     "xml_serialize",
		key:      [2]string{validKind, validType},
		children: []ast.Node{cx},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("XMLSERIALIZE(")
			w.WriteString(validKind)
			w.WriteByte(' ')
			if err := deform.AppendNode(w, cx); err != nil {
				return err
			}
			w.WriteString(" AS ")
			w.WriteString(validType)
			w.WriteByte(')')
			return nil
		},
	})
}

// XMLExists emits XMLEXISTS(xpath PASSING BY REF xml).
func XMLExists(xpath deform.Expr[string], xml deform.Expr[XML]) deform.BoolExpr {
	cp, cx := unwrapExpr(xpath), unwrapExpr(xml)
	return deform.BoolFromNode(&customASTNode{
		kind:     "xml_exists",
		children: []ast.Node{cp, cx},
		appendFn: func(w *ast.Writer) error {
			w.WriteString("XMLEXISTS(")
			if err := deform.AppendNode(w, cp); err != nil {
				return err
			}
			w.WriteString(" PASSING BY REF ")
			if err := deform.AppendNode(w, cx); err != nil {
				return err
			}
			w.WriteByte(')')
			return nil
		},
	})
}

func XPath(xpath deform.Expr[string], xml deform.Expr[XML], ns ...ast.Node) deform.ScalarExpr[Array[XML]] {
	if len(ns) > 1 {
		return errorExpr[Array[XML]](fmt.Errorf("pg: XPath accepts at most 1 namespace array argument"))
	}
	args := []ast.Node{unwrapExpr(xpath), unwrapExpr(xml)}
	if len(ns) == 1 {
		args = append(args, sanitizeASTNode(ns[0]))
	}
	return funcExpr[Array[XML]]("XPATH", args...)
}

func XPathExists(xpath deform.Expr[string], xml deform.Expr[XML], ns ...ast.Node) deform.BoolExpr {
	if len(ns) > 1 {
		return errorBool(fmt.Errorf("pg: XPathExists accepts at most 1 namespace array argument"))
	}
	args := []ast.Node{unwrapExpr(xpath), unwrapExpr(xml)}
	if len(ns) == 1 {
		args = append(args, sanitizeASTNode(ns[0]))
	}
	return funcBool("XPATH_EXISTS", args...)
}

func XMLText(text deform.Expr[string]) deform.ScalarExpr[XML] {
	return funcExpr[XML]("XMLTEXT", unwrapExpr(text))
}

// ---------------------------------------------------------------------------
// PostgreSQL XMLTABLE Table Source
// ---------------------------------------------------------------------------

type xmlTableColConfig struct {
	byClause string
	hasDef   bool
	defNode  ast.Node
	nullness string
	err      error
}

// XMLTableColOption configures a column inside XMLTable.
type XMLTableColOption func(*xmlTableColConfig)

// XMLColDefault sets DEFAULT <expr> on an XMLTable column.
func XMLColDefault(val any) XMLTableColOption {
	return func(c *xmlTableColConfig) {
		var node ast.Node
		if n, ok := val.(ast.Node); ok {
			node = sanitizeASTNode(n)
		} else {
			node = valNode(val)
		}
		c.hasDef = true
		c.defNode = node
	}
}

// XMLColNotNull sets NOT NULL on an XMLTable column.
func XMLColNotNull() XMLTableColOption {
	return func(c *xmlTableColConfig) {
		if c.nullness == "NULL" && c.err == nil {
			c.err = fmt.Errorf("pg: conflicting NULL / NOT NULL in XMLTable column")
			return
		}
		c.nullness = "NOT NULL"
	}
}

// XMLColNull sets NULL on an XMLTable column.
func XMLColNull() XMLTableColOption {
	return func(c *xmlTableColConfig) {
		if c.nullness == "NOT NULL" && c.err == nil {
			c.err = fmt.Errorf("pg: conflicting NULL / NOT NULL in XMLTable column")
			return
		}
		c.nullness = "NULL"
	}
}

// XMLColByRef sets BY REF on an XMLTable column.
func XMLColByRef() XMLTableColOption {
	return func(c *xmlTableColConfig) {
		if c.byClause == "BY VALUE" && c.err == nil {
			c.err = fmt.Errorf("pg: conflicting BY REF / BY VALUE in XMLTable column")
			return
		}
		c.byClause = "BY REF"
	}
}

// XMLColByValue sets BY VALUE on an XMLTable column.
func XMLColByValue() XMLTableColOption {
	return func(c *xmlTableColConfig) {
		if c.byClause == "BY REF" && c.err == nil {
			c.err = fmt.Errorf("pg: conflicting BY REF / BY VALUE in XMLTable column")
			return
		}
		c.byClause = "BY VALUE"
	}
}

// XMLTableColumn defines a column inside XMLTable(...).
type XMLTableColumn struct {
	appendFn func(w *ast.Writer) error
	children []ast.Node
	key      any
	err      error
}

// XMLTableOrdinality creates a `<name> FOR ORDINALITY` column for XMLTable.
func XMLTableOrdinality(name string) XMLTableColumn {
	if err := validatePGIdent(name); err != nil {
		return XMLTableColumn{err: fmt.Errorf("pg: invalid XMLTable column name: %w", err)}
	}
	return XMLTableColumn{
		key: [2]string{"ordinality", name},
		appendFn: func(w *ast.Writer) error {
			w.Dialect().WriteIdent(w, name)
			w.WriteString(" FOR ORDINALITY")
			return nil
		},
	}
}

// XMLTableCol creates a `<name> <pgType> [BY REF|BY VALUE] [PATH '<path>'] [DEFAULT <expr>] [NOT NULL|NULL]` column for XMLTable.
func XMLTableCol(name string, pgType Type, path string, opts ...XMLTableColOption) XMLTableColumn {
	if err := validatePGIdent(name); err != nil {
		return XMLTableColumn{err: fmt.Errorf("pg: invalid XMLTable column name: %w", err)}
	}
	validType, err := validatePGType(string(pgType))
	if err != nil {
		return XMLTableColumn{err: err}
	}
	if strings.IndexByte(path, 0) >= 0 {
		return XMLTableColumn{err: fmt.Errorf("pg: XMLTable column %q path cannot contain NUL byte", name)}
	}
	var cfg xmlTableColConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.err != nil {
		return XMLTableColumn{err: cfg.err}
	}
	var children []ast.Node
	if cfg.hasDef {
		children = append(children, cfg.defNode)
	}
	return XMLTableColumn{
		key:      [6]any{name, validType, path, cfg.byClause, cfg.hasDef, cfg.nullness},
		children: children,
		appendFn: func(w *ast.Writer) error {
			w.Dialect().WriteIdent(w, name)
			w.WriteByte(' ')
			w.WriteString(validType)
			if cfg.byClause != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.byClause)
			}
			if path != "" {
				w.WriteString(" PATH ")
				if err := ast.WriteSingleQuotedLiteral(w, path); err != nil {
					return err
				}
			}
			if cfg.hasDef {
				w.WriteString(" DEFAULT ")
				if err := deform.AppendNode(w, cfg.defNode); err != nil {
					return err
				}
			}
			if cfg.nullness != "" {
				w.WriteByte(' ')
				w.WriteString(cfg.nullness)
			}
			return nil
		},
	}
}

type xmlNamespace struct {
	uri       string
	prefix    string
	isDefault bool
}

type xmlTableConfig struct {
	namespaces []xmlNamespace
	passingSet bool
	passingVal ast.Node
	byClause   string
	err        error
}

// XMLTableOption configures XMLNAMESPACES and PASSING behavior for XMLTable.
type XMLTableOption func(*xmlTableConfig)

// XMLNamespace adds `<uri> AS "<prefix>"` inside XMLNAMESPACES(...).
func XMLNamespace(uri, prefix string) XMLTableOption {
	return func(c *xmlTableConfig) {
		if uri == "" || strings.IndexByte(uri, 0) >= 0 {
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid XMLNamespace URI %q", uri)
			}
			return
		}
		if err := validatePGIdent(prefix); err != nil {
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid XMLNamespace prefix: %w", err)
			}
			return
		}
		c.namespaces = append(c.namespaces, xmlNamespace{uri: uri, prefix: prefix})
	}
}

// XMLDefaultNamespace adds `DEFAULT '<uri>'` inside XMLNAMESPACES(...).
func XMLDefaultNamespace(uri string) XMLTableOption {
	return func(c *xmlTableConfig) {
		if uri == "" || strings.IndexByte(uri, 0) >= 0 {
			if c.err == nil {
				c.err = fmt.Errorf("pg: invalid XMLDefaultNamespace URI %q", uri)
			}
			return
		}
		c.namespaces = append(c.namespaces, xmlNamespace{uri: uri, isDefault: true})
	}
}

// XMLPassing supplies the PASSING XML document expression when xmlExpr is nil.
func XMLPassing(val any) XMLTableOption {
	return func(c *xmlTableConfig) {
		var node ast.Node
		if n, ok := val.(ast.Node); ok {
			node = sanitizeASTNode(n)
		} else {
			node = valNode(val)
		}
		c.passingSet = true
		c.passingVal = node
	}
}

// XMLPassingByRef sets PASSING BY REF for XMLTable.
func XMLPassingByRef() XMLTableOption {
	return func(c *xmlTableConfig) {
		if c.byClause == "BY VALUE" && c.err == nil {
			c.err = fmt.Errorf("pg: conflicting BY REF / BY VALUE in XMLTable")
			return
		}
		c.byClause = "BY REF"
	}
}

// XMLPassingByValue sets PASSING BY VALUE for XMLTable.
func XMLPassingByValue() XMLTableOption {
	return func(c *xmlTableConfig) {
		if c.byClause == "BY REF" && c.err == nil {
			c.err = fmt.Errorf("pg: conflicting BY REF / BY VALUE in XMLTable")
			return
		}
		c.byClause = "BY VALUE"
	}
}

// XMLTable builds a PostgreSQL XMLTABLE(...) AS "<alias>" TableSource.
// rowXPath and namespace URIs/column PATHs are escaped as single-quoted SQL literals;
// PASSING values bind via $N when passed as Go values or deform.Val.
func XMLTable(alias string, rowXPath string, xmlExpr ast.Node, cols []XMLTableColumn, opts ...XMLTableOption) deform.TableSource {
	if err := validatePGIdent(alias); err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: invalid XMLTable alias: %w", err)))
	}
	if strings.IndexByte(rowXPath, 0) >= 0 {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: XMLTable rowXPath cannot contain NUL byte")))
	}
	if len(cols) == 0 {
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: XMLTable requires at least one column")))
	}
	var cfg xmlTableConfig
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.err != nil {
		return deform.TableSourceFromNode(alias, errorASTNode(cfg.err))
	}
	var docNode ast.Node
	switch {
	case xmlExpr != nil && cfg.passingSet:
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: XMLTable cannot specify both xmlExpr and XMLPassing")))
	case xmlExpr != nil:
		docNode = sanitizeASTNode(xmlExpr)
	case cfg.passingSet:
		docNode = cfg.passingVal
	default:
		return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: XMLTable requires an XML document expression")))
	}

	clonedCols := slices.Clone(cols)
	children := []ast.Node{docNode}
	colKeys := make([]any, len(clonedCols))
	for i, c := range clonedCols {
		if c.err != nil {
			return deform.TableSourceFromNode(alias, errorASTNode(c.err))
		}
		if c.appendFn == nil {
			return deform.TableSourceFromNode(alias, errorASTNode(fmt.Errorf("pg: uninitialized XMLTable column")))
		}
		children = append(children, c.children...)
		colKeys[i] = c.key
	}
	return deform.TableSourceFromNode(alias, &customASTNode{
		kind:     "xml_table",
		key:      [5]any{alias, rowXPath, cfg.namespaces, cfg.byClause, colKeys},
		children: children,
		appendFn: func(w *ast.Writer) error {
			if w.Dialect().Name() != "postgresql" {
				return deform.ErrUnsupportedByDialect
			}
			w.WriteString("XMLTABLE(")
			if len(cfg.namespaces) > 0 {
				w.WriteString("XMLNAMESPACES(")
				for i, ns := range cfg.namespaces {
					if i > 0 {
						w.WriteString(", ")
					}
					if ns.isDefault {
						w.WriteString("DEFAULT ")
						if err := ast.WriteSingleQuotedLiteral(w, ns.uri); err != nil {
							return err
						}
					} else {
						if err := ast.WriteSingleQuotedLiteral(w, ns.uri); err != nil {
							return err
						}
						w.WriteString(" AS ")
						w.Dialect().WriteIdent(w, ns.prefix)
					}
				}
				w.WriteString("), ")
			}
			if err := ast.WriteSingleQuotedLiteral(w, rowXPath); err != nil {
				return err
			}
			w.WriteString(" PASSING ")
			if cfg.byClause != "" {
				w.WriteString(cfg.byClause)
				w.WriteByte(' ')
			}
			if err := deform.AppendNode(w, docNode); err != nil {
				return err
			}
			w.WriteString(" COLUMNS ")
			for i, c := range clonedCols {
				if i > 0 {
					w.WriteString(", ")
				}
				if err := c.appendFn(w); err != nil {
					return err
				}
			}
			w.WriteString(") AS ")
			w.Dialect().WriteIdent(w, alias)
			return nil
		},
	})
}
