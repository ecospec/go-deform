package pg

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

// InetAbbrev writes ABBREV(addr).
func InetAbbrev(addr deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("ABBREV", addr))
}

// InetBroadcast writes BROADCAST(addr).
func InetBroadcast(addr deform.Node) deform.ScalarExpr[Inet] {
	return deform.ExprFromNode[Inet](db.Call("BROADCAST", addr))
}

// InetFamily writes FAMILY(addr).
func InetFamily(addr deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("FAMILY", addr))
}

// InetHost writes HOST(addr).
func InetHost(addr deform.Node) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Call("HOST", addr))
}

// InetHostmask writes HOSTMASK(addr).
func InetHostmask(addr deform.Node) deform.ScalarExpr[Inet] {
	return deform.ExprFromNode[Inet](db.Call("HOSTMASK", addr))
}

// InetMasklen writes MASKLEN(addr).
func InetMasklen(addr deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("MASKLEN", addr))
}

// InetNetmask writes NETMASK(addr).
func InetNetmask(addr deform.Node) deform.ScalarExpr[Inet] {
	return deform.ExprFromNode[Inet](db.Call("NETMASK", addr))
}

// InetNetwork writes NETWORK(addr).
func InetNetwork(addr deform.Node) deform.ScalarExpr[CIDR] {
	return deform.ExprFromNode[CIDR](db.Call("NETWORK", addr))
}

// InetSetMasklen writes SET_MASKLEN(addr, masklen).
func InetSetMasklen(addr, masklen deform.Node) deform.ScalarExpr[Inet] {
	return deform.ExprFromNode[Inet](db.Call("SET_MASKLEN", addr, masklen))
}

// InetSameFamily writes INET_SAME_FAMILY(a, b).
func InetSameFamily(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("INET_SAME_FAMILY", a, b))
}

// InetMerge writes INET_MERGE(a, b).
func InetMerge(a, b deform.Node) deform.ScalarExpr[CIDR] {
	return deform.ExprFromNode[CIDR](db.Call("INET_MERGE", a, b))
}

// MacAddr8Set7Bit writes MACADDR8_SET7BIT(mac).
func MacAddr8Set7Bit(mac deform.Expr[MacAddr]) deform.ScalarExpr[MacAddr] {
	return deform.ExprFromNode[MacAddr](db.Call("MACADDR8_SET7BIT", mac))
}

// MacTrunc writes TRUNC(mac).
func MacTrunc(mac deform.Expr[MacAddr]) deform.ScalarExpr[MacAddr] {
	return deform.ExprFromNode[MacAddr](db.Call("TRUNC", mac))
}

// InetContainedBy writes lhs << rhs.
func InetContainedBy(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("<<", lhs, rhs))
}

// InetContainedByOrEq writes lhs <<= rhs.
func InetContainedByOrEq(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("<<=", lhs, rhs))
}

// InetContains writes lhs >> rhs.
func InetContains(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix(">>", lhs, rhs))
}

// InetContainsOrEq writes lhs >>= rhs.
func InetContainsOrEq(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix(">>=", lhs, rhs))
}

// InetOverlaps writes lhs && rhs.
func InetOverlaps(lhs, rhs deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("&&", lhs, rhs))
}

// InetBitNot writes ~ addr.
func InetBitNot[V any](addr deform.Expr[V]) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Prefix("~", addr))
}

// InetBitAnd writes lhs & rhs.
func InetBitAnd[V any](lhs, rhs deform.Node) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("&", lhs, rhs))
}

// InetBitOr writes lhs | rhs.
func InetBitOr[V any](lhs, rhs deform.Node) deform.ScalarExpr[V] {
	return deform.ExprFromNode[V](db.Infix("|", lhs, rhs))
}

// GeoArea writes AREA(g).
func GeoArea(g deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("AREA", g))
}

// GeoCenter writes CENTER(g).
func GeoCenter(g deform.Node) deform.ScalarExpr[Point] {
	return deform.ExprFromNode[Point](db.Call("CENTER", g))
}

// GeoDiameter writes DIAMETER(c).
func GeoDiameter(c deform.Expr[Circle]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("DIAMETER", c))
}

// GeoHeight writes HEIGHT(b).
func GeoHeight(b deform.Expr[Box]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("HEIGHT", b))
}

// GeoWidth writes WIDTH(b).
func GeoWidth(b deform.Expr[Box]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("WIDTH", b))
}

// GeoIsClosed writes ISCLOSED(p).
func GeoIsClosed(p deform.Expr[Path]) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ISCLOSED", p))
}

// GeoIsOpen writes ISOPEN(p).
func GeoIsOpen(p deform.Expr[Path]) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("ISOPEN", p))
}

// GeoNPoints writes NPOINTS(g).
func GeoNPoints(g deform.Node) deform.ScalarExpr[int64] {
	return deform.ExprFromNode[int64](db.Call("NPOINTS", g))
}

// GeoPClose writes PCLOSE(p).
func GeoPClose(p deform.Expr[Path]) deform.ScalarExpr[Path] {
	return deform.ExprFromNode[Path](db.Call("PCLOSE", p))
}

// GeoPOpen writes POPEN(p).
func GeoPOpen(p deform.Expr[Path]) deform.ScalarExpr[Path] {
	return deform.ExprFromNode[Path](db.Call("POPEN", p))
}

// GeoRadius writes RADIUS(c).
func GeoRadius(c deform.Expr[Circle]) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Call("RADIUS", c))
}

// BoundBox writes BOUND_BOX(b1, b2).
func BoundBox(b1, b2 deform.Expr[Box]) deform.ScalarExpr[Box] {
	return deform.ExprFromNode[Box](db.Call("BOUND_BOX", b1, b2))
}

// MakeBox writes BOX(p1, p2).
func MakeBox(p1, p2 deform.Expr[Point]) deform.ScalarExpr[Box] {
	return deform.ExprFromNode[Box](db.Call("BOX", p1, p2))
}

// MakeCircle writes CIRCLE(center, radius).
func MakeCircle(center deform.Expr[Point], radius deform.Expr[float64]) deform.ScalarExpr[Circle] {
	return deform.ExprFromNode[Circle](db.Call("CIRCLE", center, radius))
}

// MakeLine writes LINE(p1, p2).
func MakeLine(p1, p2 deform.Expr[Point]) deform.ScalarExpr[Line] {
	return deform.ExprFromNode[Line](db.Call("LINE", p1, p2))
}

// MakeLseg writes LSEG(p1, p2).
func MakeLseg(p1, p2 deform.Expr[Point]) deform.ScalarExpr[Lseg] {
	return deform.ExprFromNode[Lseg](db.Call("LSEG", p1, p2))
}

// MakePath writes PATH(p).
func MakePath(p deform.Expr[Polygon]) deform.ScalarExpr[Path] {
	return deform.ExprFromNode[Path](db.Call("PATH", p))
}

// MakePoint writes POINT(x, y).
func MakePoint(x, y deform.Expr[float64]) deform.ScalarExpr[Point] {
	return deform.ExprFromNode[Point](db.Call("POINT", x, y))
}

// MakePolygon writes POLYGON(args).
func MakePolygon(args ...deform.Node) deform.ScalarExpr[Polygon] {
	return deform.ExprFromNode[Polygon](db.Call("POLYGON", build.List(args)))
}

// GeoDistance writes a <-> b.
func GeoDistance(a, b deform.Node) deform.ScalarExpr[float64] {
	return deform.ExprFromNode[float64](db.Infix("<->", a, b))
}

// GeoContains writes a @> b.
func GeoContains(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("@>", a, b))
}

// GeoContainedBy writes a <@ b.
func GeoContainedBy(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("<@", a, b))
}

// GeoSame writes a ~= b.
func GeoSame(a, b deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Infix("~=", a, b))
}

// XMLElement writes XMLELEMENT(NAME "name" [, XMLATTRIBUTES(...)] [, content...]).
func XMLElement(name string, attrs []XMLAttr, content ...deform.Node) deform.ScalarExpr[XML] {
	args := []any{db.Keyword("NAME"), db.Name(name)}
	if len(attrs) > 0 {
		args = append(args, db.Call("XMLATTRIBUTES", xmlAttrs(attrs)))
	}
	if len(content) > 0 {
		args = append(args, build.List(content))
	}
	return deform.ExprFromNode[XML](db.Syntax("XMLELEMENT", args...))
}

// XMLForest writes XMLFOREST(val1 AS "name1", ...).
func XMLForest(fields ...XMLAttr) deform.ScalarExpr[XML] {
	return deform.ExprFromNode[XML](db.Syntax("XMLFOREST", xmlAttrs(fields)))
}

// XMLConcat writes XMLCONCAT(xmls).
func XMLConcat(xmls ...deform.Expr[XML]) deform.ScalarExpr[XML] {
	return deform.ExprFromNode[XML](db.Call("XMLCONCAT", build.List(xmls)))
}

// XMLComment writes XMLCOMMENT(text).
func XMLComment(text deform.Expr[string]) deform.ScalarExpr[XML] {
	return deform.ExprFromNode[XML](db.Call("XMLCOMMENT", text))
}

// XMLPI writes XMLPI(name, content).
func XMLPI(name string, content ...deform.Expr[string]) deform.ScalarExpr[XML] {
	return deform.ExprFromNode[XML](db.Syntax("XMLPI", db.Name(name), build.List(content)))
}

// XMLRoot writes XMLROOT(xml, VERSION 'ver'|NO VALUE [, STANDALONE YES|NO|NO VALUE]).
func XMLRoot(xml deform.Expr[XML], version string, standalone ...string) deform.ScalarExpr[XML] {
	return deform.ExprFromNode[XML](db.Syntax("XMLROOT", xml, ir.Literal(version), build.Values(standalone)))
}

// XMLParse writes XMLPARSE(DOCUMENT|CONTENT content).
func XMLParse(kind string, content deform.Expr[string]) deform.ScalarExpr[XML] {
	return deform.ExprFromNode[XML](db.Syntax("XMLPARSE", db.Keyword(kind), content))
}

// XMLSerialize writes XMLSERIALIZE(DOCUMENT|CONTENT xml AS pgType).
func XMLSerialize(kind string, xml deform.Expr[XML], pgType Type) deform.ScalarExpr[string] {
	return deform.ExprFromNode[string](db.Syntax("XMLSERIALIZE", db.Keyword(kind), xml, db.Keyword("AS "+string(pgType))))
}

// XMLExists writes XMLEXISTS(xpath PASSING BY REF xml).
func XMLExists(xpath deform.Expr[string], xml deform.Expr[XML]) deform.BoolExpr {
	return deform.BoolFromNode(db.Syntax("XMLEXISTS", xpath, db.Keyword("PASSING"), xml))
}

// XPath writes XPATH(xpath, xml, ns).
func XPath(xpath deform.Expr[string], xml deform.Expr[XML], ns ...deform.Node) deform.ScalarExpr[Array[XML]] {
	return deform.ExprFromNode[Array[XML]](db.Call("XPATH", xpath, xml, build.List(ns)))
}

// XPathExists writes XPATH_EXISTS(xpath, xml, ns).
func XPathExists(xpath deform.Expr[string], xml deform.Expr[XML], ns ...deform.Node) deform.BoolExpr {
	return deform.BoolFromNode(db.Call("XPATH_EXISTS", xpath, xml, build.List(ns)))
}

// XMLText writes XMLTEXT(text).
func XMLText(text deform.Expr[string]) deform.ScalarExpr[XML] {
	return deform.ExprFromNode[XML](db.Call("XMLTEXT", text))
}
