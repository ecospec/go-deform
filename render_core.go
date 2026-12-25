package deform

import (
	"database/sql/driver"
	"encoding/hex"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"math"
	"reflect"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/ecospec/go-deform/internal/driverr"
	"github.com/ecospec/go-deform/internal/forms"
	"github.com/ecospec/go-deform/internal/ir"
)

// dollarPlaceholders avoids fmt/strconv allocation on common PostgreSQL queries.
var dollarPlaceholders = [65]string{
	"", "$1", "$2", "$3", "$4", "$5", "$6", "$7", "$8",
	"$9", "$10", "$11", "$12", "$13", "$14", "$15", "$16",
	"$17", "$18", "$19", "$20", "$21", "$22", "$23", "$24",
	"$25", "$26", "$27", "$28", "$29", "$30", "$31", "$32",
	"$33", "$34", "$35", "$36", "$37", "$38", "$39", "$40",
	"$41", "$42", "$43", "$44", "$45", "$46", "$47", "$48",
	"$49", "$50", "$51", "$52", "$53", "$54", "$55", "$56",
	"$57", "$58", "$59", "$60", "$61", "$62", "$63", "$64",
}

var rendererPool = sync.Pool{
	New: func() any {
		return &renderer{
			buf:  make([]byte, 0, 256),
			args: make([]any, 0, 8),
		}
	},
}

func acquireRenderer(c *Client) *renderer {
	r := rendererPool.Get().(*renderer)
	r.reset(c)
	return r
}

func releaseRenderer(r *renderer) {
	if cap(r.buf) > 64*1024 {
		r.buf = make([]byte, 0, 256)
	} else {
		r.buf = r.buf[:0]
	}
	r.scopeUsed = 0
	clear(r.args)
	r.args = r.args[:0]
	r.bindings = r.bindings[:0]
	r.scopes = r.scopes[:0]
	r.replayFrames = r.replayFrames[:0]
	r.reads = r.reads[:0]
	r.targets = r.targets[:0]
	r.err = nil
	r.plan = nil
	r.client = nil
	r.dialect = nil
	r.db = 0
	r.minVer = 0
	r.paramCount = 0
	r.inWrite = false
	r.inDDL = false
	r.inLitCtx = false
	r.inReturning = false
	r.returningOldAlias = ""
	r.returningNewAlias = ""
	r.inlineMode = false
	r.bareCols = false
	r.hasSecret = false
	r.commits = false
	r.writes = false
	r.places = 0
	r.allowGlobal = false
	r.allowEmptySet = false
	r.compiling = false
	r.compileOwner = nil
	r.compileParam = nil
	r.hasCompileParam = false
	r.outerRels = r.outerRels[:0]
	r.mysqlExcluded = nil
	r.mysqlExcludedFromSelect = false
	r.mysqlWroteExcludedAlias = false
	r.sqliteReturningRel = nil
	r.aggDepth = 0
	r.inWhere = false
	r.inHaving = false
	r.inSetOpOrder = false
	r.projInferred = false
	r.currentProj = nil
	r.setOpLeftCols = nil
	r.optCount = 0
	r.emptyCondCount = 0
	r.requiredConstrained = nil
	r.unscoped = nil
	r.jsonRowsDepth = 0
	r.inDistinct = false
	r.hasCursor = false
	r.hasNullableKey = false
	r.cursorCols = nil
	r.nullableKeyCols = nil
	r.cteVirtualCols = nil
	r.inTriggerBody = false
	r.triggerTarget = nil
	r.triggerTiming = ""
	r.triggerOnlyDelete = false
	r.triggerInsertOnly = false
	r.funcTableRel = nil
	rendererPool.Put(r)
}

type paramBinding struct {
	argIndex int
	node     *ir.Node
	get      any // func(P) V, nil when whole P
	isLate   bool
}

type replayEntry struct {
	term *ir.Node
	nums []int
}

type replayFrame struct {
	entries []replayEntry
	active  *replayEntry
	reused  []int
	pos     int
}

type renderScope struct {
	with         []*ir.Rel
	from         []*ir.Rel
	nullable     map[*ir.Rel]bool
	outerRefs    []*ir.Rel
	isSubquery   bool
	isLateral    bool
	isSetOp      bool
	fromAliases  map[string]*ir.Rel
	targetRel    *ir.Rel
	requiredCols map[*ir.Rel][]string
}

func (sc *renderScope) markNullable(rel *ir.Rel) {
	if sc.nullable == nil {
		sc.nullable = make(map[*ir.Rel]bool)
	}
	sc.nullable[rel] = true
}

func (r *renderer) allocScope(isSubquery, isLateral bool) *renderScope {
	var sc *renderScope
	if r.scopeUsed < len(r.scopePool) {
		sc = &r.scopePool[r.scopeUsed]
		r.scopeUsed++
		*sc = renderScope{}
	} else {
		sc = &renderScope{}
	}
	sc.isSubquery = isSubquery
	sc.isLateral = isLateral
	if len(r.outerRels) > 0 {
		sc.outerRefs = append([]*ir.Rel(nil), r.outerRels...)
	}
	return sc
}

type renderer struct {
	buf       []byte
	scopePool [4]renderScope
	scopeUsed int
	client    *Client
	dialect   *ir.Dialect
	db        ir.Databases
	minVer    uint16

	args            []any
	bindings        []paramBinding
	paramCount      int
	compiling       bool
	compileOwner    any
	compileParam    any
	hasCompileParam bool

	plan *selectPlan

	scopes          []*renderScope
	outerRels       []*ir.Rel
	replayFrames    []*replayFrame
	renderingBodies []*ir.Stmt
	funcTableRel    *ir.Rel

	reads   []string
	targets []string

	inWrite           bool
	inDDL             bool
	inLitCtx          bool
	inReturning       bool
	returningOldAlias string
	returningNewAlias string
	inlineMode        bool
	bareCols          bool
	hasSecret         bool
	writes            bool
	commits           bool
	places            ir.Place
	allowGlobal       bool
	allowEmptySet     bool
	inWhere           bool
	inHaving          bool
	inSetOpOrder      bool
	projInferred      bool
	aggDepth          int
	jsonRowsDepth     int
	inDistinct        bool
	hasCursor         bool
	hasNullableKey    bool
	cursorCols        []*ir.Node
	nullableKeyCols   []*ir.Node

	optCount            int
	emptyCondCount      int
	requiredConstrained map[string]bool
	unscoped            []*ir.Rel

	mysqlExcluded           *ir.Rel
	mysqlExcludedFromSelect bool
	mysqlWroteExcludedAlias bool
	sqliteReturningRel      *ir.Rel
	currentProj             []*ir.Node
	setOpLeftCols           []ir.Out
	cteVirtualCols          []string
	inTriggerBody           bool
	triggerTarget           *ir.Rel
	triggerTiming           string
	triggerOnlyDelete       bool
	triggerInsertOnly       bool

	err error
}

func (r *renderer) reset(c *Client) {
	r.buf = r.buf[:0]
	r.scopeUsed = 0
	r.args = r.args[:0]
	r.bindings = r.bindings[:0]
	r.scopes = r.scopes[:0]
	r.outerRels = r.outerRels[:0]
	r.replayFrames = r.replayFrames[:0]
	r.renderingBodies = r.renderingBodies[:0]
	r.reads = r.reads[:0]
	r.targets = r.targets[:0]
	r.client = c
	r.dialect = c.dialect
	r.db = c.dialect.DB
	r.minVer = 0
	if c.dialect.Min != "" {
		r.minVer, _ = driverr.ParseVersion(c.dialect.Name(), c.dialect.Min)
	}
	r.paramCount = 0
	r.compiling = false
	r.compileOwner = nil
	r.compileParam = nil
	r.hasCompileParam = false
	r.plan = nil
	r.inWrite = false
	r.inDDL = false
	r.inLitCtx = false
	r.inReturning = false
	r.returningOldAlias = ""
	r.returningNewAlias = ""
	r.inlineMode = false
	r.bareCols = false
	r.hasSecret = false
	r.writes = false
	r.commits = false
	r.places = ir.InPool | ir.InTx | ir.InConn | ir.InConnTx
	r.allowGlobal = false
	r.allowEmptySet = false
	r.inWhere = false
	r.inHaving = false
	r.inSetOpOrder = false
	r.aggDepth = 0
	r.jsonRowsDepth = 0
	r.inDistinct = false
	r.hasCursor = false
	r.hasNullableKey = false
	r.cursorCols = nil
	r.nullableKeyCols = nil
	r.optCount = 0
	r.emptyCondCount = 0
	r.requiredConstrained = nil
	r.unscoped = nil
	r.mysqlExcluded = nil
	r.mysqlExcludedFromSelect = false
	r.mysqlWroteExcludedAlias = false
	r.sqliteReturningRel = nil
	r.currentProj = nil
	r.setOpLeftCols = nil
	r.err = nil
}

func (r *renderer) fail(kind error, format string, a ...any) {
	if r.err == nil {
		msg := format
		if len(a) > 0 {
			msg = fmt.Sprintf(format, a...)
		}
		if !strings.HasPrefix(msg, "deform: ") {
			msg = "deform: " + r.dialect.Name() + ": " + msg
		}
		r.err = &reason{text: msg, is: kind}
	}
}

func (r *renderer) w(s string) { r.buf = append(r.buf, s...) }
func (r *renderer) wb(b byte)  { r.buf = append(r.buf, b) }

func (r *renderer) writeIdent(name string) {
	if name == "" {
		r.fail(ErrIdentifier, "empty identifier")
		return
	}
	if strings.IndexByte(name, 0) >= 0 {
		r.fail(ErrIdentifier, "identifier %q contains NUL byte", name)
		return
	}
	if r.dialect.Limits.Identifier > 0 {
		if r.dialect.Limits.IdentifierBytes {
			if len(name) > r.dialect.Limits.Identifier {
				r.fail(ErrIdentifier, "identifier %q exceeds %d bytes", name, r.dialect.Limits.Identifier)
				return
			}
		} else {
			if utf8.RuneCountInString(name) > r.dialect.Limits.Identifier {
				r.fail(ErrIdentifier, "identifier %q exceeds %d characters", name, r.dialect.Limits.Identifier)
				return
			}
		}
	}
	q := r.dialect.Quote
	if q == 0 {
		q = '"'
	}
	r.wb(q)
	for i := 0; i < len(name); i++ {
		if name[i] == q {
			r.wb(q)
		}
		r.wb(name[i])
	}
	r.wb(q)
}

func (r *renderer) effectiveSchema(rel *ir.Rel) (string, error) {
	if rel == nil {
		return "", nil
	}
	if rel.ID.Kind == ir.RelTempTable {
		switch r.db {
		case ir.PostgreSQL:
			return "pg_temp", nil
		case ir.SQLite:
			return "temp", nil
		default:
			return "", nil
		}
	}
	schema := rel.ID.Schema
	from := rel.ID.SchemaFrom
	if from == ir.SchemaFixed {
		return schema, nil
	}
	if r.client != nil && r.client.schema != "" {
		schema = r.client.schema
		from = ir.SchemaCode
	}
	if schema == "" {
		return "", nil
	}
	switch r.dialect.SchemaMode {
	case ir.SchemaNative, ir.SchemaAsDatabase, ir.SchemaAsAttached:
		return schema, nil
	case ir.SchemaAsPrefix:
		return "", nil // handled inline by prefixing table name
	case ir.SchemaIgnore:
		if from == ir.SchemaCode {
			return "", &reason{
				text: fmt.Sprintf("deform: %s: schema %q cannot be written with SchemaIgnore (WithSchema / InSchema); set SchemaAsDatabase/SchemaAsPrefix or SchemaAsAttached on the dialect", r.dialect.Name(), schema),
				is:   ErrUnsupportedByDialect,
			}
		}
		return "", nil
	}
	return schema, nil
}

func (r *renderer) writeRelQualName(rel *ir.Rel) {
	if rel == nil {
		r.fail(ErrDefinition, "relation was not bound by NewTable")
		return
	}
	if rel.Err != nil {
		r.err = rel.Err
		return
	}
	if rel.ID.Kind == ir.RelTempTable {
		r.places &= ir.InConn | ir.InTx | ir.InConnTx
		if r.inDDL {
			r.writeIdent(rel.ID.Name)
			return
		}
		switch r.db {
		case ir.PostgreSQL:
			r.w("pg_temp.")
		case ir.SQLite:
			r.w("temp.")
		}
		r.writeIdent(rel.ID.Name)
		return
	}
	if rel.ID.Kind == ir.RelDerived && rel.ID.Body != nil && r.inVisibleCTE(rel) {
		r.writeIdent(rel.ID.Name)
		return
	}
	schema := rel.ID.Schema
	if rel.ID.SchemaFrom != ir.SchemaFixed && r.client != nil && r.client.schema != "" {
		schema = r.client.schema
	}
	if rel.ID.SchemaFrom != ir.SchemaFixed && r.dialect.SchemaMode == ir.SchemaAsPrefix && schema != "" {
		r.writeIdent(schema + "_" + rel.ID.Name)
		return
	}
	effSchema, err := r.effectiveSchema(rel)
	if err != nil {
		if r.err == nil {
			r.err = err
		}
		return
	}
	if effSchema != "" {
		r.writeIdent(effSchema)
		r.wb('.')
	}
	r.writeIdent(rel.ID.Name)
}

func (r *renderer) writeRelRefName(rel *ir.Rel) {
	if rel == nil {
		return
	}
	if rel.Alias != "" {
		r.writeIdent(rel.Alias)
		return
	}
	if rel.ID.Kind == ir.RelDerived || rel.ID.Kind == ir.RelRowSource || rel.ID.Kind == ir.RelFuncTable {
		r.writeIdent(rel.ID.Name)
		return
	}
	if rel.ID.Kind == ir.RelExcluded {
		if r.db == ir.MySQL && r.mysqlExcluded != nil {
			r.writeIdent("_excluded")
			return
		}
		r.w("excluded")
		return
	}
	if rel.ID.Kind == ir.RelOld {
		if r.inTriggerBody && r.triggerInsertOnly {
			r.fail(ErrNotVisible, "OLD row is not available in an INSERT-only trigger")
			return
		}
		if r.inReturning && r.returningOldAlias != "" {
			r.writeIdent(r.returningOldAlias)
			return
		}
		r.w("old")
		return
	}
	if rel.ID.Kind == ir.RelNew {
		if r.inTriggerBody && r.triggerOnlyDelete {
			r.fail(ErrNotVisible, "NEW row is not available in a DELETE-only trigger")
			return
		}
		if r.inReturning && r.returningNewAlias != "" {
			r.writeIdent(r.returningNewAlias)
			return
		}
		r.w("new")
		return
	}
	if r.dialect.SchemaMode == ir.SchemaAsPrefix || r.hasSameNameInDifferentSchema(rel) {
		r.writeRelQualName(rel)
		return
	}
	r.writeIdent(rel.ID.Name)
}

func (r *renderer) hasSameNameInDifferentSchema(rel *ir.Rel) bool {
	if rel == nil || rel.Alias != "" || len(r.scopes) == 0 {
		return false
	}
	relSchema, _ := r.effectiveSchema(rel)
	for i := len(r.scopes) - 1; i >= 0; i-- {
		sc := r.scopes[i]
		inThisScope := sc.targetRel != nil && sc.targetRel.Same(rel)
		if !inThisScope {
			for _, f := range sc.from {
				if f != nil && f.Same(rel) {
					inThisScope = true
					break
				}
			}
		}
		if !inThisScope {
			continue
		}
		checkOther := func(other *ir.Rel) bool {
			if other == nil || other == rel || other.Alias != "" || other.ID.Name != rel.ID.Name {
				return false
			}
			otherSchema, _ := r.effectiveSchema(other)
			return otherSchema != relSchema
		}
		if checkOther(sc.targetRel) {
			return true
		}
		for _, other := range sc.from {
			if checkOther(other) {
				return true
			}
		}
		return false
	}
	return false
}

func (r *renderer) relLabel(rel *ir.Rel) string {
	if rel == nil {
		return ""
	}
	if rel.Alias != "" {
		return rel.Alias
	}
	return rel.ID.Name
}

func (r *renderer) recordRead(rel *ir.Rel) {
	if rel == nil || rel.ID.Name == "" || rel.ID.Kind == ir.RelDerived || rel.ID.Kind == ir.RelRowSource || rel.ID.Kind == ir.RelFuncTable {
		return
	}
	for _, x := range r.reads {
		if x == rel.ID.Name {
			return
		}
	}
	r.reads = append(r.reads, rel.ID.Name)
}

func (r *renderer) recordTarget(rel *ir.Rel) {
	if rel == nil || rel.ID.Name == "" {
		return
	}
	for _, x := range r.targets {
		if x == rel.ID.Name {
			return
		}
	}
	r.targets = append(r.targets, rel.ID.Name)
}

func (r *renderer) inVisibleCTE(rel *ir.Rel) bool {
	if rel == nil || rel.ID.Body == nil && rel.ID.Rows == nil {
		return false
	}
	for i := len(r.scopes) - 1; i >= 0; i-- {
		for _, w := range r.scopes[i].with {
			if w.SameDefinition(rel) {
				return true
			}
		}
	}
	return false
}

func (r *renderer) visibleCTEs() []*ir.Rel {
	var out []*ir.Rel
	for _, sc := range r.scopes {
		out = append(out, sc.with...)
	}
	return out
}

func (r *renderer) isVisible(rel *ir.Rel) bool {
	if rel == nil {
		return false
	}
	if rel.ID.Kind == ir.RelExcluded || rel.ID.Kind == ir.RelOld || rel.ID.Kind == ir.RelNew {
		return true
	}
	if len(r.scopes) == 0 {
		return true
	}
	for i := len(r.scopes) - 1; i >= 0; i-- {
		sc := r.scopes[i]
		if sc.targetRel != nil && sc.targetRel.Same(rel) {
			return true
		}
		for _, f := range sc.from {
			if f.Same(rel) {
				return true
			}
		}
		if !sc.isSubquery && !sc.isLateral {
			break
		}
	}
	// Check enclosing scopes for correlated references.
	for i := len(r.scopes) - 2; i >= 0; i-- {
		sc := r.scopes[i]
		if sc.targetRel != nil && sc.targetRel.Same(rel) {
			return true
		}
		for _, f := range sc.from {
			if f.Same(rel) {
				return true
			}
		}
	}
	return false
}

func (r *renderer) isNullableInScope(rel *ir.Rel) bool {
	if rel == nil {
		return false
	}
	for i := len(r.scopes) - 1; i >= 0; i-- {
		if r.scopes[i].nullable[rel] {
			return true
		}
		for _, f := range r.scopes[i].from {
			if f.Same(rel) {
				return false
			}
		}
	}
	return false
}

func (r *renderer) checkDB(dbs ir.Databases, what string) bool {
	if dbs == 0 {
		r.fail(ErrUnsupportedByDialect, "%s has no database mark", what)
		return false
	}
	if dbs&r.db == 0 {
		r.fail(ErrUnsupportedByDialect, "%s is not supported on %s", what, r.dialect.Name())
		return false
	}
	return true
}

func (r *renderer) checkSince(since uint16, what string) bool {
	if since == 0 || r.minVer == 0 {
		return true
	}
	if r.minVer < since {
		r.fail(ErrNeedsVersion, "%s requires server version %d (declared min %s)", what, since, r.dialect.Min)
		return false
	}
	return true
}

func (r *renderer) checkForm(formID ir.FormID) *ir.Form {
	f, ok := r.dialect.Forms[formID]
	if !ok {
		return nil
	}
	if len(f.Phrases) > 0 {
		for _, p := range f.Phrases {
			if p.Text == "" && p.Verdict != ir.Supported {
				r.fail(ErrUnsupportedByDialect, "%s: %s", formID, p.Instead)
				return f
			}
		}
	}
	if f.Place == 0 && f.Since == 0 && len(f.Phrases) == 0 {
		r.fail(ErrUnsupportedByDialect, "%s is not supported on %s", formID, r.dialect.Name())
		return f
	}
	if f.Since != 0 {
		r.checkSince(f.Since, string(formID))
	}
	if f.Place != 0 {
		r.places &= f.Place
	}
	if f.Commits {
		r.commits = true
	}
	return f
}

func (r *renderer) checkPhrase(f *ir.Form, phrase string) {
	if f == nil {
		return
	}
	for _, p := range f.Phrases {
		if p.Text != phrase {
			continue
		}
		if p.Verdict == ir.Unsupported || p.Verdict == ir.Ignored || p.Verdict == ir.Different {
			r.fail(ErrUnsupportedByDialect, "%s: %s (%s); %s", f.ID, phrase, p.Go, p.Instead)
			return
		}
		if p.Since != 0 {
			r.checkSince(p.Since, string(f.ID)+" "+phrase)
		}
		if p.Place != 0 {
			r.places &= p.Place
		}
		return
	}
}

func (r *renderer) checkNestedClient(s *ir.Stmt) bool {
	if s == nil || s.Client == nil {
		return true
	}
	inner, ok := s.Client.(*Client)
	if !ok || inner == nil || inner == r.client {
		return true
	}
	if !sameDialect(inner.dialect, r.dialect) || inner.schema != r.client.schema {
		r.fail(ErrShape, "nested query belongs to a client with a different dialect or WithSchema")
		return false
	}
	return true
}

func sameDialect(a, b *ir.Dialect) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.DB != b.DB || a.Quote != b.Quote || a.SchemaMode != b.SchemaMode || a.Min != b.Min || a.Caps != b.Caps {
		return false
	}
	if !sameLoc(a.Loc, b.Loc) {
		return false
	}
	// Check SQLite WithPreserveTimeArg (Encode == nil vs non-nil on time.Time).
	ta := a.Types[reflect.TypeFor[time.Time]()]
	tb := b.Types[reflect.TypeFor[time.Time]()]
	if (ta != nil && ta.Encode != nil) != (tb != nil && tb.Encode != nil) {
		return false
	}
	return true
}

func sameLoc(a, b *time.Location) bool {
	if a == nil {
		a = time.UTC
	}
	if b == nil {
		b = time.UTC
	}
	return a.String() == b.String()
}

// addParam emits a positional placeholder ($n or ?) and records the argument (or inline literal).
func (r *renderer) addParam(v any, n *ir.Node, castType string) {
	if s, ok := v.(ir.Secret); ok {
		r.hasSecret = true
		if r.inlineMode {
			r.w("'***'")
			return
		}
		v = s
	}
	if r.inLitCtx || r.inlineMode {
		r.writeLiteral(v, n)
		return
	}
	// AD-04: When replaying a previously numbered PG term, emit the recorded $n placeholder (with identical CAST)
	// without allocating a new parameter slot or duplicating args/bindings.
	if r.db == ir.PostgreSQL && len(r.replayFrames) > 0 {
		f := r.replayFrames[len(r.replayFrames)-1]
		if f.reused != nil {
			if f.pos >= len(f.reused) {
				r.fail(ErrShape, "internal parameter replay overflow")
				return
			}
			if castType != "" {
				r.w("CAST(")
			}
			r.writePlaceholder(f.reused[f.pos])
			f.pos++
			if castType != "" {
				r.w(" AS ")
				r.w(castType)
				r.wb(')')
			}
			return
		}
	}
	if castType != "" {
		r.w("CAST(")
	}
	// Encode using dialect TypeRecord or global TypeRecord
	encVal := v
	if late, isLate := v.(ir.Late); isLate {
		r.paramCount++
		num := r.paramCount
		if len(r.replayFrames) > 0 {
			f := r.replayFrames[len(r.replayFrames)-1]
			if f.active != nil {
				f.active.nums = append(f.active.nums, num)
			}
		}
		if r.hasCompileParam {
			val, err := evalLate(late, r.compileParam)
			if err != nil {
				r.err = err
				return
			}
			encVal = r.encodeValue(val, n)
			r.args = append(r.args, encVal)
		} else {
			r.bindings = append(r.bindings, paramBinding{
				argIndex: num - 1,
				node:     n,
				get:      late.Get,
				isLate:   true,
			})
			r.args = append(r.args, v)
		}
		r.writePlaceholder(num)
	} else {
		encVal = r.encodeValue(v, n)
		if r.err != nil {
			return
		}
		r.paramCount++
		num := r.paramCount
		if len(r.replayFrames) > 0 {
			f := r.replayFrames[len(r.replayFrames)-1]
			if f.active != nil {
				f.active.nums = append(f.active.nums, num)
			}
		}
		if r.compiling {
			r.bindings = append(r.bindings, paramBinding{
				argIndex: num - 1,
				node:     n,
			})
		}
		r.args = append(r.args, encVal)
		r.writePlaceholder(num)
	}
	if castType != "" {
		r.w(" AS ")
		r.w(castType)
		r.wb(')')
	}
}

func (r *renderer) writePlaceholder(num int) {
	if r.db == ir.PostgreSQL {
		if num > 0 && num < len(dollarPlaceholders) {
			r.w(dollarPlaceholders[num])
		} else {
			r.wb('$')
			r.w(strconv.Itoa(num))
		}
		return
	}
	r.wb('?')
}

func (r *renderer) encodeValue(v any, n *ir.Node) any {
	if v == nil {
		return nil
	}
	if s, ok := v.(ir.Secret); ok {
		r.hasSecret = true
		return s
	}
	if raw, ok := v.(RawJSON); ok {
		if len(raw) == 0 {
			r.fail(ErrOperandType, "RawJSON has length 0; use nil or a valid JSON document")
			return nil
		}
		return string(raw)
	}
	if n != nil && n.Kind() == ir.KindJSON {
		if dv, ok := v.(driver.Valuer); ok {
			enc, err := dv.Value()
			if err != nil {
				r.err = err
				return nil
			}
			return enc
		}
		b, err := json.Marshal(v)
		if err != nil {
			r.err = err
			return nil
		}
		return string(b)
	}
	// Check date column semantics for time.Time
	if tm, ok := v.(time.Time); ok {
		if n != nil && n.Type() == ir.DateType {
			return tm.Format(time.DateOnly)
		}
		if r.dialect.Types != nil {
			if rec := r.dialect.Types[reflect.TypeFor[time.Time]()]; rec != nil && rec.Encode != nil {
				enc, err := rec.Encode(tm)
				if err != nil {
					r.err = err
					return nil
				}
				return enc
			}
		}
		return tm
	}
	var rec *ir.TypeRecord
	if n != nil {
		rec = n.Type()
	}
	if rec == nil {
		rec = ir.RegisteredType(reflect.TypeOf(v))
	}
	if rec != nil {
		ir.MarkUsed(rec)
		if rec.Encode != nil {
			enc, err := rec.Encode(v)
			if err != nil {
				r.err = err
				return nil
			}
			if _, ok := enc.(ir.Secret); ok {
				r.hasSecret = true
			}
			return enc
		}
	}
	if r.dialect.Types != nil {
		if rec := r.dialect.Types[reflect.TypeOf(v)]; rec != nil && rec.Encode != nil {
			enc, err := rec.Encode(v)
			if err != nil {
				r.err = err
				return nil
			}
			return enc
		}
	}
	if dv, ok := v.(driver.Valuer); ok {
		enc, err := dv.Value()
		if err != nil {
			r.err = err
			return nil
		}
		return enc
	}
	return v
}

func (r *renderer) writeLiteral(v any, n *ir.Node) {
	if v == nil {
		r.w("NULL")
		return
	}
	if late, ok := v.(ir.Late); ok {
		if !r.hasCompileParam {
			r.fail(ErrLiteral, "compiled parameter cannot be written as a literal")
			return
		}
		var err error
		v, err = evalLate(late, r.compileParam)
		if err != nil {
			r.err = err
			return
		}
	}
	if s, ok := v.(ir.Secret); ok {
		r.hasSecret = true
		if r.inlineMode {
			r.w("'***'")
			return
		}
		sv, _ := s.Value()
		v = sv
	}
	if n != nil && n.Kind() == ir.KindJSON {
		if raw, ok := v.(RawJSON); ok {
			if len(raw) == 0 {
				r.fail(ErrOperandType, "RawJSON has length 0")
				return
			}
			r.writeStringLit(string(raw))
			return
		}
		if dv, ok := v.(driver.Valuer); ok {
			ev, err := dv.Value()
			if err != nil {
				r.fail(ErrLiteral, "%v", err)
				return
			}
			switch x := ev.(type) {
			case nil:
				r.w("NULL")
			case []byte:
				r.writeStringLit(string(x))
			case string:
				r.writeStringLit(x)
			default:
				b, err := json.Marshal(x)
				if err != nil {
					r.fail(ErrLiteral, "%v", err)
					return
				}
				r.writeStringLit(string(b))
			}
			return
		}
		b, err := json.Marshal(v)
		if err != nil {
			r.fail(ErrLiteral, "%v", err)
			return
		}
		r.writeStringLit(string(b))
		return
	}
	var litRec *ir.TypeRecord
	if n != nil {
		litRec = n.Type()
	}
	if litRec == nil {
		litRec = ir.RegisteredType(reflect.TypeOf(v))
	}
	if litRec != nil {
		ir.MarkUsed(litRec)
		if litRec.Literal != nil {
			lit, err := litRec.Literal(r.db, v)
			if err != nil {
				r.fail(ErrLiteral, "%v", err)
				return
			}
			r.w(lit)
			return
		}
		if litRec.Encode != nil {
			ev, err := litRec.Encode(v)
			if err != nil {
				r.fail(ErrLiteral, "%v", err)
				return
			}
			if s, ok := ev.(ir.Secret); ok {
				r.hasSecret = true
				if r.inlineMode {
					r.w("'***'")
					return
				}
				sv, _ := s.Value()
				ev = sv
			}
			r.writeLiteral(ev, nil)
			return
		}
	}
	switch x := v.(type) {
	case bool:
		if x {
			r.w("TRUE")
		} else {
			r.w("FALSE")
		}
	case int:
		r.writeSignedLit(int64(x))
	case int8:
		r.writeSignedLit(int64(x))
	case int16:
		r.writeSignedLit(int64(x))
	case int32:
		r.writeSignedLit(int64(x))
	case int64:
		r.writeSignedLit(x)
	case uint:
		r.w(strconv.FormatUint(uint64(x), 10))
	case uint8:
		r.w(strconv.FormatUint(uint64(x), 10))
	case uint16:
		r.w(strconv.FormatUint(uint64(x), 10))
	case uint32:
		r.w(strconv.FormatUint(uint64(x), 10))
	case uint64:
		if r.db == ir.SQLite && x > math.MaxInt64 {
			r.fail(ErrLiteral, "uint64 %d overflows SQLite signed 64-bit integer", x)
			return
		}
		r.w(strconv.FormatUint(x, 10))
	case float32:
		f := float64(x)
		if math.IsNaN(f) || math.IsInf(f, 0) {
			if r.db != ir.PostgreSQL {
				r.fail(ErrLiteral, "NaN/Inf has no literal form on %s", r.dialect.Name())
				return
			}
			r.w("CAST(")
			r.writeStringLit(strconv.FormatFloat(f, 'g', -1, 32))
			r.w(" AS real)")
			return
		}
		s := strconv.FormatFloat(f, 'g', -1, 32)
		if f < 0 {
			r.wb('(')
			r.w(s)
			r.wb(')')
		} else {
			r.w(s)
		}
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			if r.db != ir.PostgreSQL {
				r.fail(ErrLiteral, "NaN/Inf has no literal form on %s", r.dialect.Name())
				return
			}
			r.w("CAST(")
			r.writeStringLit(strconv.FormatFloat(x, 'g', -1, 64))
			r.w(" AS double precision)")
			return
		}
		s := strconv.FormatFloat(x, 'g', -1, 64)
		if x < 0 {
			r.wb('(')
			r.w(s)
			r.wb(')')
		} else {
			r.w(s)
		}
	case string:
		r.writeStringLit(x)
	case []byte:
		if x == nil {
			r.w("NULL")
			return
		}
		switch r.db {
		case ir.PostgreSQL:
			r.w(`E'\\x`)
			r.w(hex.EncodeToString(x))
			r.wb('\'')
		default:
			r.w("X'")
			r.w(strings.ToUpper(hex.EncodeToString(x)))
			r.wb('\'')
		}
	case time.Time:
		if n != nil && n.Type() == ir.DateType {
			r.writeStringLit(x.Format(time.DateOnly))
			return
		}
		switch r.db {
		case ir.PostgreSQL:
			r.writeStringLit(x.UTC().Format("2006-01-02 15:04:05.000000+00"))
		case ir.MySQL:
			r.writeStringLit(x.UTC().Format("2006-01-02 15:04:05.000000000"))
		case ir.SQLite:
			if r.dialect.Types != nil {
				if rec := r.dialect.Types[reflect.TypeFor[time.Time]()]; rec != nil && rec.Encode == nil {
					r.fail(ErrOperandType, "time literal cannot be compared with sqlite.WithPreserveTimeArg(); bind as parameter instead")
					return
				}
			}
			r.writeStringLit(x.UTC().Format("2006-01-02 15:04:05.999999999"))
		}
	case RawJSON:
		if len(x) == 0 {
			r.fail(ErrOperandType, "RawJSON has length 0")
			return
		}
		r.writeStringLit(string(x))
	default:
		if dv, ok := v.(driver.Valuer); ok {
			ev, err := dv.Value()
			if err != nil {
				r.fail(ErrLiteral, "%v", err)
				return
			}
			r.writeLiteral(ev, n)
			return
		}
		// Enum strings (~string)
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.String {
			r.writeStringLit(rv.String())
			return
		}
		if rv.Kind() == reflect.Int || rv.Kind() == reflect.Int8 || rv.Kind() == reflect.Int16 || rv.Kind() == reflect.Int32 || rv.Kind() == reflect.Int64 {
			r.writeSignedLit(rv.Int())
			return
		}
		if rv.Kind() == reflect.Uint || rv.Kind() == reflect.Uint8 || rv.Kind() == reflect.Uint16 || rv.Kind() == reflect.Uint32 || rv.Kind() == reflect.Uint64 {
			r.w(strconv.FormatUint(rv.Uint(), 10))
			return
		}
		b, err := json.Marshal(v)
		if err != nil {
			r.fail(ErrLiteral, "cannot format %T as SQL literal: %v", v, err)
			return
		}
		r.writeStringLit(string(b))
	}
}

func (r *renderer) writeSignedLit(v int64) {
	if v < 0 {
		r.wb('(')
		r.w(strconv.FormatInt(v, 10))
		r.wb(')')
	} else {
		r.w(strconv.FormatInt(v, 10))
	}
}

func (r *renderer) writeStringLit(s string) {
	if !utf8.ValidString(s) {
		r.fail(ErrLiteral, "string literal is not valid UTF-8")
		return
	}
	if strings.IndexByte(s, 0) >= 0 && r.db != ir.MySQL {
		r.fail(ErrLiteral, "string literal contains NUL byte")
		return
	}
	if r.db == ir.PostgreSQL && strings.IndexByte(s, '\\') >= 0 {
		r.w("E'")
		for i := 0; i < len(s); i++ {
			switch s[i] {
			case '\'':
				r.w("''")
			case '\\':
				r.w(`\\`)
			default:
				r.wb(s[i])
			}
		}
		r.wb('\'')
		return
	}
	if r.db == ir.MySQL && strings.IndexByte(s, '\\') >= 0 {
		if r.inDDL {
			r.fail(ErrLiteral, "no form of a backslash reads the same under every sql_mode; remove it")
			return
		}
		r.w("_utf8mb4 X'")
		r.w(strings.ToUpper(hex.EncodeToString([]byte(s))))
		r.wb('\'')
		return
	}
	r.wb('\'')
	for i := 0; i < len(s); i++ {
		if s[i] == '\'' {
			r.w("''")
		} else {
			r.wb(s[i])
		}
	}
	r.wb('\'')
}

// evalLate invokes a Late parameter extractor func(P) V against p.
func evalLate(late ir.Late, p any) (any, error) {
	if late.Get == nil {
		return p, nil
	}
	if direct, ok := late.Get.(func(any) any); ok {
		return direct(p), nil
	}
	fn := reflect.ValueOf(late.Get)
	pv := reflect.ValueOf(p)
	if !pv.IsValid() {
		pv = reflect.Zero(fn.Type().In(0))
	}
	out := fn.Call([]reflect.Value{pv})
	if len(out) == 0 {
		return nil, nil
	}
	return out[0].Interface(), nil
}

// --- AD-04: Scoped PG $n Replay Stack ---

func (r *renderer) isReplayablePGTerm(n *ir.Node) bool {
	if r.db != ir.PostgreSQL || n == nil {
		return false
	}
	switch n.Op() {
	case ir.OpCast:
		return true
	case ir.OpSubquery:
		return true
	case ir.OpCase:
		// Must contain at least one strongly-typed non-param THEN/ELSE branch.
		return caseHasStrongBranch(n)
	case ir.OpCall:
		name := strings.ToUpper(n.Name())
		if name == "ROW" || name == "VALUES" || name == "ANY" || name == "ALL" {
			return false
		}
		switch name {
		case "COALESCE", "NULLIF", "GREATEST", "LEAST":
			return hasStrongNonParamArg(n)
		}
		if n.Flag()&ir.FlagTypeFromArgs != 0 {
			return r.callArgsSelfTyped(n)
		}
		return true
	case ir.OpSyntax:
		argc := n.NumArgs()
		for i := range argc {
			if !r.nodeSelfTyped(n.ArgAt(i)) {
				return false
			}
		}
		return true
	case ir.OpInfix, ir.OpAdd, ir.OpSub, ir.OpMul, ir.OpDiv, ir.OpIntDiv, ir.OpMod,
		ir.OpEq, ir.OpNeq, ir.OpGt, ir.OpGte, ir.OpLt, ir.OpLte,
		ir.OpBetween, ir.OpNotBetween, ir.OpLike, ir.OpNotLike, ir.OpILike, ir.OpNotILike,
		ir.OpIsDistinctFrom, ir.OpIsNotDistinctFrom:
		// Exclude bare param vs bare param.
		if n.X() == nil || n.Y() == nil {
			return false
		}
		if n.X().Op() == ir.OpParam && n.Y().Op() == ir.OpParam {
			return false
		}
		return true
	case ir.OpRaw:
		return rawIsSelfTyped(n.Name())
	}
	return false
}

// callArgsSelfTyped verifies that every argument of a FlagTypeFromArgs call fixes its
// PostgreSQL parameter type (direct OpParam args are explicitly CAST by renderCall when
// polyArgCast returns a non-empty type).
func (r *renderer) callArgsSelfTyped(n *ir.Node) bool {
	argc := n.NumArgs()
	for i := range argc {
		arg := n.ArgAt(i)
		if arg == nil {
			continue
		}
		if arg.Op() == ir.OpParam {
			if r.polyArgCast(arg, n) == "" {
				return false
			}
			continue
		}
		if !r.nodeSelfTyped(arg) {
			return false
		}
	}
	return true
}

func (r *renderer) nodeSelfTyped(n *ir.Node) bool {
	if n == nil {
		return true
	}
	switch n.Op() {
	case ir.OpColumn, ir.OpLiteral, ir.OpNull, ir.OpDefault, ir.OpIdent, ir.OpKeyword, ir.OpRelation:
		return true
	case ir.OpReadAs, ir.OpAlias:
		return r.nodeSelfTyped(n.X())
	case ir.OpParam:
		return false
	default:
		return r.isReplayablePGTerm(n)
	}
}

func hasStrongNonParamArg(n *ir.Node) bool {
	argc := n.NumArgs()
	for i := range argc {
		a := n.ArgAt(i)
		if a == nil {
			continue
		}
		if a.Op() == ir.OpColumn || a.Op() == ir.OpCast || (a.Op() == ir.OpCall && !strings.EqualFold(a.Name(), "NULL")) {
			return true
		}
	}
	return false
}

func caseHasStrongBranch(n *ir.Node) bool {
	argc := n.NumArgs()
	for i := range argc {
		a := n.ArgAt(i)
		if a == nil {
			continue
		}
		if a.Op() == ir.OpWhen && a.Y() != nil && a.Y().Op() != ir.OpParam && a.Y().Op() != ir.OpNull {
			return true
		}
		if a.Op() == ir.OpElse && a.X() != nil && a.X().Op() != ir.OpParam && a.X().Op() != ir.OpNull {
			return true
		}
	}
	return false
}

// rawIsSelfTyped checks conservatively whether a raw SQL template fixes its own parameter types.
func rawIsSelfTyped(tpl string) bool {
	t := strings.TrimSpace(tpl)
	if t == "" || !strings.Contains(t, "?") {
		return false
	}
	if err := forms.ValidateRawSyntax(ir.PostgreSQL, t, false); err != nil {
		return false
	}
	// Accept single function call outside parens: name(...)
	paren := strings.IndexByte(t, '(')
	if paren > 0 && strings.HasSuffix(t, ")") {
		depth := 0
		closedAt := -1
		for i := paren; i < len(t); i++ {
			switch t[i] {
			case '(':
				depth++
			case ')':
				depth--
				if depth == 0 {
					closedAt = i
				}
			}
			if closedAt >= 0 {
				break
			}
		}
		if closedAt == len(t)-1 {
			fnName := strings.TrimSpace(t[:paren])
			upper := strings.ToUpper(fnName)
			if upper != "" && upper != "ROW" && upper != "VALUES" && upper != "ANY" && upper != "ALL" && !strings.ContainsAny(fnName, " ,+-*/") {
				return true
			}
		}
	}
	return false
}

func (r *renderer) collectReplayTerms(nodes ...*ir.Node) []*ir.Node {
	var out []*ir.Node
	var walk func(n *ir.Node)
	walk = func(n *ir.Node) {
		if n == nil {
			return
		}
		switch n.Op() {
		case ir.OpReadAs, ir.OpCollate, ir.OpAlias, ir.OpAsc, ir.OpDesc, ir.OpNullsFirst, ir.OpNullsLast, ir.OpOrderUsing, ir.OpTuple:
			argc := n.NumArgs()
			for i := range argc {
				walk(n.ArgAt(i))
			}
			return
		}
		if r.isReplayablePGTerm(n) && n.Op() != ir.OpSubquery {
			out = append(out, n)
		}
	}
	for _, n := range nodes {
		walk(n)
	}
	return out
}

func sameReplayNode(a, b *ir.Node) bool {
	if a == b {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	if a.Op() == ir.OpSubquery || a.Op() == ir.OpRaw {
		return false
	}
	if a.Op() != b.Op() || a.Kind() != b.Kind() || a.Null() != b.Null() || a.Flag() != b.Flag() ||
		a.DBs() != b.DBs() || a.Place() != b.Place() || a.Since() != b.Since() ||
		a.Name() != b.Name() || a.Type() != b.Type() {
		return false
	}
	if a.Op() == ir.OpColumn {
		return a.Rel() != nil && b.Rel() != nil && a.Rel().Same(b.Rel()) && a.Name() == b.Name()
	}
	if a.Op() == ir.OpParam || a.Op() == ir.OpLiteral {
		av, bv := a.Val(), b.Val()
		if _, ok := av.(ir.Late); ok {
			return false
		}
		if _, ok := av.(ir.Secret); ok {
			return false
		}
		if _, ok := bv.(ir.Late); ok {
			return false
		}
		if _, ok := bv.(ir.Secret); ok {
			return false
		}
		if at, ok := av.(time.Time); ok {
			bt, ok := bv.(time.Time)
			if !ok {
				return false
			}
			_, ao := at.Zone()
			_, bo := bt.Zone()
			return at.Equal(bt) && ao == bo
		}
		if af, ok := av.(float64); ok && math.IsNaN(af) {
			return false
		}
		if af, ok := av.(float32); ok && math.IsNaN(float64(af)) {
			return false
		}
		if av == nil && bv == nil {
			return true
		}
		if av == nil || bv == nil {
			return false
		}
		at, bt := reflect.TypeOf(av), reflect.TypeOf(bv)
		if at != bt || !at.Comparable() || at.Kind() == reflect.Pointer {
			return false
		}
		return av == bv
	}
	argc := a.NumArgs()
	if argc != b.NumArgs() {
		return false
	}
	for i := range argc {
		if !sameReplayNode(a.ArgAt(i), b.ArgAt(i)) {
			return false
		}
	}
	return true
}

func (r *renderer) tryBeginReplay(n *ir.Node) (reused bool, entryIdx int, finish func()) {
	if r.db != ir.PostgreSQL || len(r.replayFrames) == 0 || n == nil {
		return false, -1, nil
	}
	f := r.replayFrames[len(r.replayFrames)-1]
	if f.active != nil || f.reused != nil {
		return false, -1, nil
	}
	for i := range f.entries {
		if !sameReplayNode(f.entries[i].term, n) {
			continue
		}
		if len(f.entries[i].nums) > 0 {
			// Reuse recorded $n numbers in order.
			f.reused = f.entries[i].nums
			f.pos = 0
			return true, i, func() {
				if f.pos != len(f.reused) {
					r.fail(ErrShape, "internal parameter replay mismatch: consumed %d of %d", f.pos, len(f.reused))
				}
				f.reused = nil
				f.pos = 0
			}
		}
		f.active = &f.entries[i]
		return false, i, func() {
			f.active = nil
		}
	}
	return false, -1, nil
}

// --- Top-level render entrypoints (zero generic type parameters) ---

func (r *renderer) runStmt(s *ir.Stmt, inline bool) bool {
	r.inlineMode = inline
	r.renderStmt(s)
	if r.err != nil {
		return false
	}
	// Trailing comment (after SQL, except when empty)
	if len(r.buf) > 0 && s.Attr != nil && s.Attr.Comment != "" && !inline {
		if strings.Contains(s.Attr.Comment, "/*") || strings.Contains(s.Attr.Comment, "*/") {
			r.err = &reason{
				text: fmt.Sprintf("deform: %s: comment must not contain /* or */", r.dialect.Name()),
				is:   ErrLiteral,
			}
			return false
		}
		r.w(" /* ")
		r.w(s.Attr.Comment)
		r.w(" */")
	}
	r.finalize(s)
	return r.err == nil
}

func (r *renderer) buildRendered(c *Client, s *ir.Stmt) *Rendered {
	name := ""
	if s.Attr != nil && s.Attr.Name != "" {
		name = s.Attr.Name
	} else if c.name != "" {
		name = c.name
	}
	var argsCopy []any
	if len(r.args) > 0 {
		argsCopy = make([]any, len(r.args))
		copy(argsCopy, r.args)
	}
	var readsCopy []string
	if len(r.reads) > 0 {
		readsCopy = make([]string, len(r.reads))
		copy(readsCopy, r.reads)
	}
	var targetsCopy []string
	if len(r.targets) > 0 {
		targetsCopy = make([]string, len(r.targets))
		copy(targetsCopy, r.targets)
	}
	return &Rendered{
		SQL:        string(r.buf),
		Args:       argsCopy,
		Name:       name,
		Places:     Place(r.places),
		Writes:     r.writes,
		Commits:    r.commits,
		Rerunnable: !r.writes,
		Reads:      readsCopy,
		Targets:    targetsCopy,
		MinVersion: r.dialect.Min,
	}
}

func renderSQL(c *Client, s *ir.Stmt) (string, []any, error) {
	if s == nil {
		return "", nil, ErrShape
	}
	if s.Err != nil {
		return "", nil, s.Err
	}
	if c == nil {
		c, _ = s.Client.(*Client)
	}
	if c == nil {
		return "", nil, ErrNoExecutor
	}
	r := acquireRenderer(c)
	defer releaseRenderer(r)
	if !r.runStmt(s, false) {
		return "", nil, r.err
	}
	var argsCopy []any
	if len(r.args) > 0 {
		argsCopy = make([]any, len(r.args))
		copy(argsCopy, r.args)
	}
	return string(r.buf), argsCopy, nil
}

func renderStatement(c *Client, s *ir.Stmt, inline bool) (*Rendered, *selectPlan, []paramBinding, bool, error) {
	if s == nil {
		return nil, nil, nil, false, ErrShape
	}
	if s.Err != nil {
		return nil, nil, nil, false, s.Err
	}
	if c == nil {
		if sc, ok := s.Client.(*Client); ok && sc != nil {
			c = sc
		}
	}
	if c == nil {
		return nil, nil, nil, false, ErrNoExecutor
	}
	r := acquireRenderer(c)
	defer releaseRenderer(r)
	if !r.runStmt(s, inline) {
		return nil, nil, nil, r.hasSecret, r.err
	}
	var bindingsCopy []paramBinding
	if len(r.bindings) > 0 {
		bindingsCopy = make([]paramBinding, len(r.bindings))
		copy(bindingsCopy, r.bindings)
	}
	return r.buildRendered(c, s), r.plan, bindingsCopy, r.hasSecret, nil
}

func (r *renderer) finalize(s *ir.Stmt) {
	if r.dialect.Limits.Params > 0 && len(r.args) > r.dialect.Limits.Params {
		r.fail(ErrTooManyParams, "statement has %d parameters, limit is %d; split the batch with slices.Chunk", len(r.args), r.dialect.Limits.Params)
		return
	}
	if r.inDDL && s.Form != "CREATE TABLE AS" && s.Form != "COPY FROM" && len(r.args) > 0 {
		r.fail(ErrArgsInDDL, "%s cannot take parameters (%d found)", s.Form, len(r.args))
		return
	}
	if r.inWrite {
		if r.optCount > 0 {
			r.fail(ErrOptionalCond, "Opt cannot be used in a write statement; use an if statement")
			return
		}
		if r.emptyCondCount > 0 {
			r.fail(ErrEmptyCond, "empty condition in a write statement")
			return
		}
	}
}

func (r *renderer) renderStmt(s *ir.Stmt) {
	if s == nil {
		return
	}
	if s.Err != nil && r.err == nil {
		r.err = s.Err
		return
	}
	if !r.checkNestedClient(s) {
		return
	}
	if s.Attr != nil {
		if s.Attr.AllowGlobal {
			r.allowGlobal = true
		}
		if s.Attr.AllowEmptySet {
			r.allowEmptySet = true
		}
		if len(s.Attr.AllowUnscoped) > 0 {
			r.unscoped = append(r.unscoped, s.Attr.AllowUnscoped...)
		}
	}
	form := r.checkForm(s.Form)
	if r.err != nil {
		return
	}
	switch s.Form {
	case "SELECT":
		r.renderSelect(s, form)
	case "UNION", "UNION ALL", "INTERSECT", "INTERSECT ALL", "EXCEPT", "EXCEPT ALL":
		r.renderSetOp(s, form)
	case "INSERT":
		r.inWrite, r.writes = true, true
		r.renderInsert(s, form)
	case "UPDATE":
		r.inWrite, r.writes = true, true
		r.renderUpdate(s, form)
	case "DELETE":
		r.inWrite, r.writes = true, true
		r.renderDelete(s, form)
	case "MERGE":
		r.inWrite, r.writes = true, true
		r.renderMerge(s, form)
	case "RAW":
		r.renderRawStmt(s)
	default:
		r.renderDDLOrUtility(s, form)
	}
}

// isDecimalText reports whether s is a valid base-10 decimal literal string.
func isDecimalText(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	if s == "" {
		return false
	}
	dots := 0
	digits := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '.' {
			dots++
			if dots > 1 {
				return false
			}
			continue
		}
		if c < '0' || c > '9' {
			return false
		}
		digits++
	}
	return digits > 0
}

func mysqlDecimalFits(s string) bool {
	s = strings.TrimSpace(s)
	if s == "" {
		return false
	}
	if s[0] == '+' || s[0] == '-' {
		s = s[1:]
	}
	intPart, fracPart, _ := strings.Cut(s, ".")
	intPart = strings.TrimLeft(intPart, "0")
	return len(intPart) <= 35 && len(fracPart) <= 30
}

// jsonValueMarshal encodes a Go value using encoding/json/v2 so unexported-only structs are rejected properly (H-10).
func jsonValueMarshal(v any) (jsontext.Value, error) {
	if raw, ok := v.(RawJSON); ok {
		if len(raw) == 0 {
			return nil, fmt.Errorf("RawJSON has length 0")
		}
		return jsontext.Value(raw), nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	return jsontext.Value(b), nil
}

// renderJSONRowsTime encodes a Go time in MySQL JSON wall-clock format using d.Loc (OA-1).
func (r *renderer) formatMySQLJSONTime(t time.Time) string {
	if t.IsZero() {
		return "0000-01-01 00:00:00.000000000"
	}
	loc := r.dialect.Loc
	if loc == nil {
		loc = time.UTC
	}
	return t.In(loc).Format("2006-01-02 15:04:05.000000000")
}

// helper to inspect clauses of a statement without allocating.
func firstClause(s *ir.Stmt, phrase string) (ir.Clause, bool) {
	for _, c := range s.Clauses {
		if c.Phrase == phrase {
			return c, true
		}
	}
	return ir.Clause{}, false
}

func hasClause(s *ir.Stmt, phrase string) bool {
	_, ok := firstClause(s, phrase)
	return ok
}

func isRowLockPhrase(phrase string) bool {
	switch phrase {
	case "FOR UPDATE", "FOR NO KEY UPDATE", "FOR SHARE", "FOR KEY SHARE":
		return true
	}
	return false
}

func isJoinPhrase(phrase string) bool {
	return phrase == "JOIN" || strings.HasPrefix(phrase, "JOIN ") || strings.HasSuffix(phrase, " JOIN") || strings.Contains(phrase, " JOIN ")
}

func (r *renderer) checkColumnRequired(rel *ir.Rel, colName string) {
	if rel == nil || rel.Of == nil || len(rel.Of.Required) == 0 {
		return
	}
	if r.requiredConstrained == nil {
		r.requiredConstrained = make(map[string]bool)
	}
	r.requiredConstrained[r.relLabel(rel)+"."+colName] = true
}

func (r *renderer) isRelUnscoped(rel *ir.Rel) bool {
	for _, u := range r.unscoped {
		if u.Same(rel) || u.SameDefinition(rel) {
			return true
		}
	}
	return false
}

func (r *renderer) checkRequiredColumns(rels []*ir.Rel) {
	for _, rel := range rels {
		if rel == nil || rel.Of == nil || r.isRelUnscoped(rel) {
			continue
		}
		for _, req := range rel.Of.Required {
			if req.DBs != 0 && req.DBs&r.db == 0 {
				continue
			}
			key := r.relLabel(rel) + "." + req.Name
			if !r.requiredConstrained[key] {
				r.fail(ErrMissingRequired, "required column %q.%q is not constrained; add Where or AllowUnscoped", r.relLabel(rel), req.Name)
				return
			}
		}
	}
}

func nodeIsOpt(n *ir.Node) bool {
	return n != nil && n.Op() == ir.OpOptional
}

func nodeIsEmptyCond(n *ir.Node) bool {
	return n != nil && (n.Flag()&ir.FlagNothing != 0 || n.Op() == ir.OpTrue || n.Op() == ir.OpFalse)
}

func nodeIsDateCol(n *ir.Node, db ir.Databases) bool {
	if n == nil {
		return false
	}
	if n.Type() == ir.DateType {
		return true
	}
	if n.Op() == ir.OpColumn && n.Rel() != nil && n.Rel().Of != nil {
		for _, c := range n.Rel().Of.Columns {
			if c.Name == n.Name() && c.DateDBs&db != 0 {
				return true
			}
		}
	}
	return false
}

func nodeIsMySQLTimeCol(n *ir.Node) bool {
	if n == nil {
		return false
	}
	if n.Op() == ir.OpColumn && n.Rel() != nil && n.Rel().Of != nil {
		for _, c := range n.Rel().Of.Columns {
			if c.Name == n.Name() {
				tag := strings.ToLower(c.Tag)
				return strings.Contains(tag, "type:time") || strings.Contains(tag, "mysql:time")
			}
		}
	}
	if n.Op() == ir.OpCall {
		switch strings.ToUpper(n.Name()) {
		case "TIMEDIFF", "SEC_TO_TIME", "MAKETIME", "ADDTIME", "SUBTIME", "CURTIME", "CURRENT_TIME":
			return true
		}
	}
	return false
}

func nodeIsDecimal(n *ir.Node) bool {
	if n == nil || n.Type() == nil {
		return false
	}
	for _, nm := range n.Type().Names {
		l := strings.ToLower(nm)
		if strings.HasPrefix(l, "numeric") || strings.HasPrefix(l, "decimal") {
			return true
		}
	}
	return false
}

func nodeIsInt(n *ir.Node) bool {
	if n == nil {
		return false
	}
	if n.Type() != nil && n.Type().Go != nil {
		switch n.Type().Go.Kind() {
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
			reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64:
			return true
		}
	}
	return false
}

func nodeIsFloat(n *ir.Node) bool {
	if n == nil {
		return false
	}
	if n.Op() == ir.OpParam || n.Op() == ir.OpLiteral {
		switch n.Val().(type) {
		case float32, float64:
			return true
		}
	}
	if n.Type() != nil && n.Type().Go != nil {
		k := n.Type().Go.Kind()
		return k == reflect.Float32 || k == reflect.Float64
	}
	return false
}

func isUnsignedInt(v any) bool {
	switch v.(type) {
	case uint, uint8, uint16, uint32, uint64:
		return true
	}
	return false
}

// castTypeForGoValue returns the dialect CAST type name for a bare parameter (without length/precision, D-1).
func (r *renderer) castTypeForGoValue(v any, n *ir.Node) string {
	if n != nil && n.Type() != nil {
		if n.Type() == ir.DateType {
			return "date"
		}
		idx := 0
		if r.db == ir.MySQL {
			idx = 1
		} else if r.db == ir.SQLite {
			idx = 2
		}
		if nm := n.Type().Casts[idx]; nm != "" {
			return nm
		}
		if nm := n.Type().Names[idx]; nm != "" {
			return stripTypeLen(nm, r.db)
		}
	}
	if v == nil {
		return ""
	}
	switch v.(type) {
	case int, int8, int16, int32, int64:
		switch r.db {
		case ir.PostgreSQL:
			return "bigint"
		case ir.MySQL:
			return "SIGNED"
		default:
			return "INTEGER"
		}
	case uint, uint8, uint16, uint32, uint64:
		switch r.db {
		case ir.PostgreSQL:
			return "numeric"
		case ir.MySQL:
			return "UNSIGNED"
		default:
			return "INTEGER"
		}
	case float32:
		if r.db == ir.PostgreSQL {
			return "real"
		}
		if r.db == ir.MySQL {
			return "DOUBLE"
		}
		return "REAL"
	case float64:
		if r.db == ir.PostgreSQL {
			return "double precision"
		}
		if r.db == ir.MySQL {
			return "DOUBLE"
		}
		return "REAL"
	case string:
		if r.db == ir.PostgreSQL {
			return "text"
		}
		if r.db == ir.MySQL {
			return "CHAR"
		}
		return "TEXT"
	case bool:
		if r.db == ir.PostgreSQL {
			return "boolean"
		}
		return ""
	case time.Time:
		if r.db == ir.PostgreSQL {
			return "timestamptz"
		}
		if r.db == ir.MySQL {
			return "DATETIME(6)"
		}
		return ""
	case []byte:
		if r.db == ir.PostgreSQL {
			return "bytea"
		}
		return ""
	}
	rv := reflect.TypeOf(v)
	if rec := ir.RegisteredType(rv); rec != nil {
		idx := 0
		if r.db == ir.MySQL {
			idx = 1
		} else if r.db == ir.SQLite {
			idx = 2
		}
		if nm := rec.Casts[idx]; nm != "" {
			return nm
		}
		if nm := rec.Names[idx]; nm != "" {
			return stripTypeLen(nm, r.db)
		}
	}
	if rv.Kind() == reflect.Slice {
		if r.db == ir.PostgreSQL {
			elem := stripTypeLen(ir.TypeOf(rv.Elem()).Names[0], r.db)
			if elem != "" {
				return elem + "[]"
			}
		}
	}
	if n != nil && nodeIsDecimal(n) {
		switch r.db {
		case ir.PostgreSQL:
			return "numeric"
		case ir.MySQL:
			return "DECIMAL(65,30)"
		case ir.SQLite:
			return "NUMERIC"
		}
	}
	return ""
}

// pgBareParamCast returns the PostgreSQL CAST type for a bare parameter that has no surrounding type source.
func (r *renderer) pgBareParamCast(n *ir.Node) string {
	if r.db != ir.PostgreSQL || n == nil || n.Op() != ir.OpParam {
		return ""
	}
	if n.Kind() == ir.KindJSON {
		return "jsonb"
	}
	v := n.Val()
	if v != nil {
		if _, isValuer := v.(driver.Valuer); isValuer && n.Type() == nil && ir.RegisteredType(reflect.TypeOf(v)) == nil {
			return ""
		}
	}
	cast := r.castTypeForGoValue(v, n)
	if cast == "text" || cast == "bytea" {
		return ""
	}
	return cast
}

// renderProjExpr renders a SELECT or RETURNING projection item, casting bare PostgreSQL parameters
// when no enclosing set operation fixes the column type.
func (r *renderer) renderProjExpr(n *ir.Node) {
	if !r.projInferred && r.db == ir.PostgreSQL && n != nil {
		if n.Op() == ir.OpParam {
			if cast := r.pgBareParamCast(n); cast != "" {
				r.renderParam(n, cast)
				return
			}
		} else if n.Op() == ir.OpAlias && n.X() != nil && n.X().Op() == ir.OpParam {
			if cast := r.pgBareParamCast(n.X()); cast != "" {
				r.renderParam(n.X(), cast)
				r.w(" AS ")
				r.writeIdent(n.Name())
				return
			}
		}
	}
	r.renderNode(n)
}

// stripTypeLen removes (n)/(p,s) while keeping qualifiers and [] suffixes (H-7 / P1-02).
func stripTypeLen(t string, db ir.Databases) string {
	s := strings.TrimSpace(t)
	if s == "" {
		return ""
	}
	// Preserve trailing array brackets.
	suffix := ""
	for strings.HasSuffix(s, "[]") {
		suffix += "[]"
		s = strings.TrimSpace(strings.TrimSuffix(s, "[]"))
	}
	// Strip parenthesized precision/length, preserving trailing qualifiers (e.g. "with time zone").
	if open := strings.IndexByte(s, '('); open >= 0 {
		if closeIdx := strings.IndexByte(s[open:], ')'); closeIdx >= 0 {
			s = strings.TrimSpace(s[:open]) + s[open+closeIdx+1:]
			s = strings.Join(strings.Fields(s), " ")
		}
	}
	if db == ir.PostgreSQL {
		switch strings.ToLower(s) {
		case "bit varying", "bit":
			return "varbit" + suffix
		case "char", "character":
			return "bpchar" + suffix
		case "serial", "serial4":
			return "integer" + suffix
		case "bigserial", "serial8":
			return "bigint" + suffix
		case "smallserial", "serial2":
			return "smallint" + suffix
		case "numeric", "decimal":
			return "numeric" + suffix
		}
	}
	if db == ir.MySQL {
		l := strings.ToLower(s)
		switch {
		case strings.HasPrefix(l, "numeric") || strings.HasPrefix(l, "decimal"):
			return "DECIMAL(65,30)"
		case l == "bigint" || l == "int" || l == "integer" || l == "smallint" || l == "tinyint":
			return "SIGNED"
		case strings.Contains(l, "unsigned"):
			return "UNSIGNED"
		case l == "text" || l == "varchar" || l == "char":
			return "CHAR"
		case l == "datetime" || l == "timestamp":
			return "DATETIME(6)"
		}
	}
	return s + suffix
}
