package deform

import (
	"fmt"
	"math"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/ecospec/go-deform/internal/forms"
	"github.com/ecospec/go-deform/internal/ir"
)

func (r *renderer) renderDDLOrUtility(s *ir.Stmt, form *ir.Form) {
	fid := string(s.Form)
	switch {
	case fid == "CREATE TABLE":
		r.inDDL, r.writes = true, true
		r.renderCreateTable(s, form)
	case fid == "CREATE TABLE AS":
		r.writes = true
		r.renderCreateTableAs(s)
	case fid == "CREATE INDEX":
		r.inDDL, r.writes = true, true
		r.renderCreateIndex(s, form)
	case fid == "DROP INDEX":
		r.inDDL, r.writes = true, true
		r.renderDropIndex(s, form)
	case fid == "CREATE VIEW", fid == "CREATE MATERIALIZED VIEW":
		r.inDDL, r.writes = true, true
		r.renderCreateView(s, fid == "CREATE MATERIALIZED VIEW")
	case fid == "DROP TABLE", fid == "DROP VIEW", fid == "DROP MATERIALIZED VIEW", fid == "DROP TRIGGER":
		r.inDDL, r.writes = true, true
		r.renderDropGeneric(s, form, fid)
	case fid == "CREATE TABLE PARTITION OF":
		r.inDDL, r.writes = true, true
		r.renderCreatePartition(s)
	case fid == "ALTER TABLE ATTACH PARTITION":
		r.inDDL, r.writes = true, true
		r.renderAttachPartition(s)
	case fid == "ALTER TABLE DETACH PARTITION":
		r.inDDL, r.writes = true, true
		r.renderDetachPartition(s, form)
	case fid == "CREATE SEQUENCE":
		r.inDDL, r.writes = true, true
		r.renderCreateSequence(s)
	case fid == "DROP SEQUENCE":
		r.inDDL, r.writes = true, true
		r.renderDropSequence(s, form)
	case fid == "CREATE TYPE":
		r.inDDL, r.writes = true, true
		r.renderCreateType(s)
	case fid == "DROP TYPE":
		r.inDDL, r.writes = true, true
		r.renderDropType(s, form)
	case fid == "ALTER TYPE":
		r.inDDL, r.writes = true, true
		r.renderAlterType(s)
	case fid == "CREATE DOMAIN":
		r.inDDL, r.writes = true, true
		r.renderCreateDomain(s)
	case fid == "DROP DOMAIN":
		r.inDDL, r.writes = true, true
		r.renderDropDomain(s, form)
	case fid == "CREATE EXTENSION":
		r.inDDL, r.writes = true, true
		r.renderCreateExtension(s)
	case fid == "DROP EXTENSION":
		r.inDDL, r.writes = true, true
		r.renderDropExtension(s, form)
	case fid == "CREATE PUBLICATION":
		r.inDDL, r.writes = true, true
		r.renderCreatePublication(s)
	case fid == "DROP PUBLICATION":
		r.inDDL, r.writes = true, true
		r.renderDropPublication(s, form)
	case fid == "CREATE POLICY":
		r.inDDL, r.writes = true, true
		r.renderCreatePolicy(s)
	case fid == "DROP POLICY":
		r.inDDL, r.writes = true, true
		r.renderDropPolicy(s, form)
	case fid == "CREATE ROLE", fid == "ALTER ROLE", fid == "DROP ROLE":
		r.inDDL, r.writes = true, true
		r.renderRoleStmt(s, fid)
	case fid == "CREATE USER", fid == "ALTER USER", fid == "DROP USER":
		r.inDDL, r.writes = true, true
		r.renderMySQLUserStmt(s, fid)
	case fid == "DROP SCHEMA", fid == "DROP DATABASE":
		r.inDDL, r.writes = true, true
		r.renderDropNamed(s, form, fid)
	case fid == "CREATE SCHEMA", fid == "CREATE DATABASE":
		r.inDDL, r.writes = true, true
		r.renderCreateNamed(s, fid)
	case fid == "CREATE TRIGGER":
		r.inDDL, r.writes = true, true
		r.renderCreateTrigger(s)
	case fid == "CREATE FUNCTION":
		r.inDDL, r.writes = true, true
		r.renderCreateFunction(s)
	case fid == "DROP FUNCTION":
		r.inDDL, r.writes = true, true
		r.renderDropFunction(s, form)
	case fid == "EXECUTE FUNCTION":
		r.renderExecuteFunction(s)
	case fid == "SET NEW":
		r.renderSetNew(s)
	case fid == "IF THEN":
		r.renderIfThen(s)
	case fid == "SIGNAL":
		r.renderSignal(s)
	case fid == "SELECT RAISE":
		r.renderSelectRaise(s)
	case fid == "ALTER TABLE":
		r.inDDL, r.writes = true, true
		r.renderAlterTable(s)
	case fid == "RENAME TABLE":
		r.inDDL, r.writes = true, true
		r.renderRenameTable(s)
	case fid == "RENAME VIEW":
		r.inDDL, r.writes = true, true
		r.renderRenameView(s)
	case fid == "TRUNCATE":
		r.inDDL, r.writes = true, true
		r.renderTruncate(s)
	case fid == "GRANT", fid == "REVOKE":
		r.inDDL, r.writes = true, true
		r.renderGrantRevoke(s, fid)
	case fid == "EXPLAIN":
		r.renderExplain(s)
	case fid == "EXPLAIN QUERY PLAN":
		r.renderLiteExplain(s)
	case fid == "COPY FROM":
		r.writes = true
		r.renderCopyFrom(s)
	case fid == "REFRESH MATERIALIZED VIEW":
		r.inDDL, r.writes = true, true
		r.renderRefreshMatView(s, form)
	case fid == "CREATE VIRTUAL TABLE":
		r.inDDL, r.writes = true, true
		r.renderCreateVirtualTable(s)
	case fid == "INSERT FTS COMMAND":
		r.writes = true
		r.renderFTSCommand(s)
	case fid == "SHOW FULL COLUMNS FROM", fid == "SHOW INDEX FROM":
		r.renderMySQLShow(s, fid)
	case fid == "ANALYZE TABLE", fid == "CHECK TABLE", fid == "OPTIMIZE TABLE":
		r.renderMySQLMaint(s, fid)
	case fid == "PRAGMA":
		r.renderPragma(s)
	case fid == "ATTACH DATABASE":
		r.inDDL, r.writes = true, true
		r.renderAttachDatabase(s)
	case fid == "DETACH DATABASE":
		r.inDDL, r.writes = true, true
		r.renderDetachDatabase(s)
	case fid == "ALTER TABLE ADD PARTITION":
		r.inDDL, r.writes = true, true
		r.renderMySQLAddPartition(s)
	case fid == "ALTER TABLE DROP PARTITION", fid == "ALTER TABLE TRUNCATE PARTITION":
		r.inDDL, r.writes = true, true
		r.renderMySQLSimplePartition(s, fid)
	case fid == "ALTER TABLE REORGANIZE PARTITION":
		r.inDDL, r.writes = true, true
		r.renderMySQLReorganizePartition(s)
	case fid == "VACUUM", fid == "VACUUM INTO", fid == "ANALYZE", fid == "REINDEX TABLE", fid == "CHECKPOINT":
		r.renderMaintenance(s, fid)
	case fid == "SET SESSION":
		r.inDDL = true
		r.renderSetSession(s, false)
	case fid == "SET LOCAL":
		r.inDDL = true
		r.renderSetSession(s, true)
	case fid == "SET TRANSACTION":
		r.inDDL = true
		r.renderSetTransaction(s)
	case fid == "SET CONSTRAINTS":
		r.inDDL = true
		r.renderSetConstraints(s)
	case fid == "LOCK TABLE":
		r.inDDL = true
		r.renderLockTable(s)
	case fid == "NOTIFY":
		r.inDDL = true
		r.renderNotify(s)
	case fid == "LISTEN", fid == "UNLISTEN":
		r.inDDL = true
		r.renderListenUnlisten(s, fid)
	case fid == "RESET":
		r.inDDL = true
		r.renderReset(s)
	case fid == "KILL":
		r.inDDL = true
		r.renderKill(s)
	case fid == "CREATE TYPE", strings.HasPrefix(fid, "CREATE "), strings.HasPrefix(fid, "DROP "), strings.HasPrefix(fid, "ALTER "):
		r.inDDL, r.writes = true, true
		r.renderGenericDDL(s, fid)
	default:
		r.fail(ErrUnsupportedByDialect, "unsupported statement form %q", fid)
	}
}

func (r *renderer) renderCreateTable(s *ir.Stmt, form *ir.Form) {
	tblClause, ok := firstClause(s, "TABLE")
	if !ok || len(tblClause.Rels) == 0 {
		r.fail(ErrDefinition, "CREATE TABLE missing relation")
		return
	}
	rel := tblClause.Rels[0]
	tbl := rel.Table()
	if tbl == nil {
		r.fail(ErrDefinition, "CREATE TABLE requires a model bound by NewTable")
		return
	}
	r.recordTarget(rel)
	isTemp := rel.ID.Kind == ir.RelTempTable
	r.w("CREATE ")
	if isTemp {
		r.w("TEMPORARY ")
	}
	r.w("TABLE ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	r.writeRelQualName(rel)
	r.w(" (")

	omitFK := hasClause(s, "OMIT FOREIGN KEYS")
	withIdx := hasClause(s, "WITH INDEXES")
	wrote := 0
	var pkColNames []string
	hasExplicitPKObj := false
	for _, obj := range tbl.Objects {
		if obj != nil && obj.Kind == ir.ObjectPrimaryKey && obj.Definition(r.db) != nil {
			hasExplicitPKObj = true
			break
		}
	}
	for _, col := range tbl.Columns {
		if col.PrimaryKey {
			pkColNames = append(pkColNames, col.Name)
		}
		if wrote > 0 {
			r.w(", ")
		}
		r.writeColumnDefWithOpts(rel, tbl, col, false, false)
		if r.err != nil {
			return
		}
		wrote++
	}
	if len(pkColNames) > 1 && !hasExplicitPKObj {
		if wrote > 0 {
			r.w(", ")
		}
		r.w("PRIMARY KEY (")
		for i, nm := range pkColNames {
			if i > 0 {
				r.w(", ")
			}
			r.writeIdent(nm)
		}
		r.wb(')')
		wrote++
	}
	// Table constraints from DefineTable (PrimaryKey, Unique, Check, ForeignKey, Exclude)
	for _, obj := range tbl.Objects {
		if obj == nil {
			continue
		}
		def := obj.Definition(r.db)
		if def == nil {
			continue
		}
		switch obj.Kind {
		case ir.ObjectPrimaryKey:
			if wrote > 0 {
				r.w(", ")
			}
			if obj.Name != "" && r.db != ir.MySQL {
				r.w("CONSTRAINT ")
				r.writeIdent(obj.Name)
				r.wb(' ')
			}
			r.w("PRIMARY KEY (")
			r.renderBareNodes(def.Keys)
			r.wb(')')
			wrote++
		case ir.ObjectUnique:
			if wrote > 0 {
				r.w(", ")
			}
			if obj.Name != "" {
				r.w("CONSTRAINT ")
				r.writeIdent(obj.Name)
				r.wb(' ')
			}
			r.w("UNIQUE (")
			r.renderBareNodes(def.Keys)
			r.wb(')')
			wrote++
		case ir.ObjectCheck:
			if def.Cond == nil {
				continue
			}
			if wrote > 0 {
				r.w(", ")
			}
			if obj.Name != "" {
				r.w("CONSTRAINT ")
				r.writeIdent(obj.Name)
				r.wb(' ')
			}
			r.w("CHECK (")
			prevBare, prevLit := r.bareCols, r.inLitCtx
			r.bareCols, r.inLitCtx = true, true
			r.renderNode(def.Cond)
			r.bareCols, r.inLitCtx = prevBare, prevLit
			r.wb(')')
			wrote++
		case ir.ObjectForeignKey:
			if omitFK {
				continue
			}
			if wrote > 0 {
				r.w(", ")
			}
			r.writeForeignKeyDef(obj, def)
			wrote++
		case ir.ObjectExclude:
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "EXCLUDE constraint %q is only supported on PostgreSQL", obj.Name)
				return
			}
			if wrote > 0 {
				r.w(", ")
			}
			r.writeExcludeDef(obj, def)
			wrote++
		case ir.ObjectIndex:
			if r.db == ir.MySQL && (withIdx || hasMySQLSpecialIndexKind(def)) {
				if wrote > 0 {
					r.w(", ")
				}
				r.writeMySQLInlineIndexDef(obj, def)
				wrote++
			}
		}
	}
	r.wb(')')
	// Table options from DefineTable + Ext (skipping column-scoped options)
	sqliteTableOpts := 0
	for _, opt := range tbl.Options {
		if opt.ForColumn {
			continue
		}
		if opt.DBs != 0 && opt.DBs&r.db == 0 {
			continue
		}
		if opt.Phrase == "FORCE ROW LEVEL SECURITY" || opt.Phrase == "ENABLE ROW LEVEL SECURITY" {
			continue
		}
		if r.db == ir.SQLite && (opt.Phrase == "STRICT" || opt.Phrase == "WITHOUT ROWID") {
			if sqliteTableOpts > 0 {
				r.w(", ")
			} else {
				r.wb(' ')
			}
			r.w(opt.Phrase)
			sqliteTableOpts++
			continue
		}
		r.writeTableOrDDLOption(opt, true)
	}
	if r.db == ir.MySQL {
		for _, cm := range tbl.Comment {
			if cm.DBs == 0 || cm.DBs&ir.MySQL != 0 {
				r.w(" COMMENT = ")
				r.writeLiteral(cm.Text, nil)
			}
		}
	}
	for _, c := range s.Clauses {
		if c.Phrase == "TABLE" || c.Phrase == "IF NOT EXISTS" || c.Phrase == "WITH INDEXES" || c.Phrase == "OMIT FOREIGN KEYS" {
			continue
		}
		if r.writeTempOnCommitClause(c, isTemp) {
			if r.err != nil {
				return
			}
			continue
		}
		r.writeTableOrDDLOption(c, true)
	}
}

type parsedColAttrs struct {
	charsetNode   *ir.Node
	collateNode   *ir.Node
	genExpr       *ir.Node
	genStorage    string
	defaultNode   *ir.Node
	hasDefault    bool
	identityAlw   bool
	onUpdateTS    bool
	invisible     bool
	commentNode   *ir.Node
	rawColOptions []*ir.Node
}

func (r *renderer) collectColumnAttrs(tbl *ir.Table, colName string) parsedColAttrs {
	var a parsedColAttrs
	if tbl == nil {
		return a
	}
	for _, opt := range tbl.Options {
		if !opt.ForColumn || len(opt.Nodes) == 0 || opt.Nodes[0] == nil || opt.Nodes[0].Name() != colName {
			continue
		}
		if opt.DBs != 0 && opt.DBs&r.db == 0 {
			continue
		}
		switch opt.Phrase {
		case "CHARACTER SET":
			if len(opt.Nodes) > 1 {
				a.charsetNode = opt.Nodes[1]
			}
		case "COLLATE":
			if len(opt.Nodes) > 1 {
				a.collateNode = opt.Nodes[1]
			}
		case "GENERATED ALWAYS AS":
			if len(opt.Nodes) > 1 {
				a.genExpr = opt.Nodes[1]
				a.genStorage = "STORED"
				if len(opt.Nodes) > 2 && opt.Nodes[2] != nil && opt.Nodes[2].Name() != "" {
					a.genStorage = opt.Nodes[2].Name()
				}
			}
		case "DEFAULT":
			if len(opt.Nodes) > 1 {
				a.defaultNode = opt.Nodes[1]
				a.hasDefault = true
			}
		case "GENERATED ALWAYS AS IDENTITY":
			a.identityAlw = true
		case "ON UPDATE CURRENT_TIMESTAMP":
			a.onUpdateTS = true
		case "INVISIBLE":
			a.invisible = true
		case "COMMENT":
			if len(opt.Nodes) > 1 {
				a.commentNode = opt.Nodes[1]
			}
		case "":
			a.rawColOptions = append(a.rawColOptions, opt.Nodes[1:]...)
		}
	}
	return a
}

func mysqlTimestampPrecision(sqlType string) string {
	lower := strings.ToLower(strings.TrimSpace(sqlType))
	if strings.HasPrefix(lower, "datetime(") || strings.HasPrefix(lower, "timestamp(") {
		if open := strings.IndexByte(sqlType, '('); open >= 0 {
			if close := strings.IndexByte(sqlType[open:], ')'); close >= 0 {
				return sqlType[open : open+close+1]
			}
		}
	}
	return ""
}

func irNodeMayBeNull(n *ir.Node, r *renderer) bool {
	if n == nil {
		return true
	}
	switch n.Null() {
	case ir.NullByUserWord:
		return false
	case ir.NullNever:
		if r != nil && n.Op() == ir.OpColumn && n.Rel() != nil && r.isNullableInScope(n.Rel()) {
			return true
		}
		return false
	case ir.NullAlways, ir.NullIfNoRow, ir.NullUndeclared:
		return true
	case ir.NullIfAnyArg:
		for i := range n.NumArgs() {
			if irNodeMayBeNull(n.ArgAt(i), r) {
				return true
			}
		}
		return false
	case ir.NullIfAllArgs:
		if n.NumArgs() == 0 {
			return true
		}
		for i := range n.NumArgs() {
			if !irNodeMayBeNull(n.ArgAt(i), r) {
				return false
			}
		}
		return true
	case ir.NullIfLastArg:
		if n.NumArgs() == 0 {
			return true
		}
		return irNodeMayBeNull(n.ArgAt(n.NumArgs()-1), r)
	default:
		return true
	}
}

func (r *renderer) nodeMayBeNull(n *ir.Node) bool { return irNodeMayBeNull(n, r) }

func tableUsesConstraintPK(tbl *ir.Table, db ir.Databases) bool {
	if tbl == nil {
		return false
	}
	for _, obj := range tbl.Objects {
		if obj != nil && obj.Kind == ir.ObjectPrimaryKey && obj.Definition(db) != nil {
			return true
		}
	}
	pkCount := 0
	for _, c := range tbl.Columns {
		if c.PrimaryKey {
			pkCount++
			if pkCount > 1 {
				return true
			}
		}
	}
	return false
}

func (r *renderer) writeColumnDefaultExpr(rel *ir.Rel, col ir.Column, sqlType string, defNode *ir.Node, forceNull bool) {
	if defNode == nil {
		r.w("NULL")
		return
	}
	if !col.Nullable && !forceNull && defNode.Op() != ir.OpLiteral && r.nodeMayBeNull(defNode) {
		r.fail(ErrMayBeNull, "NOT NULL column %q.%q cannot have a nullable DefaultExpr", rel.ID.Name, col.Name)
		return
	}
	prevBare, prevLit := r.bareCols, r.inLitCtx
	r.bareCols, r.inLitCtx = true, true
	defer func() { r.bareCols, r.inLitCtx = prevBare, prevLit }()

	if defNode.Op() == ir.OpLiteral || defNode.Op() == ir.OpNull {
		r.renderNode(defNode)
		return
	}
	if defNode.Op() == ir.OpKeyword {
		kw := strings.ToUpper(defNode.Name())
		if kw == "CURRENT_TIMESTAMP" || kw == "CURRENT_DATE" || kw == "CURRENT_TIME" {
			if r.db == ir.MySQL && kw == "CURRENT_TIMESTAMP" {
				r.w("CURRENT_TIMESTAMP")
				r.w(mysqlTimestampPrecision(sqlType))
				return
			}
			r.w(kw)
			return
		}
	}
	r.wb('(')
	r.renderNode(defNode)
	r.wb(')')
}

func (r *renderer) writeColumnDef(rel *ir.Rel, col ir.Column) {
	var tbl *ir.Table
	if rel != nil {
		tbl = rel.Table()
	}
	r.writeColumnDefWithOpts(rel, tbl, col, false, false)
}

func (r *renderer) writeColumnDefWithOpts(rel *ir.Rel, tbl *ir.Table, col ir.Column, forceNull, forceDefaultNull bool) {
	r.writeIdent(col.Name)
	r.wb(' ')
	sqlType := r.columnSQLType(rel, col)
	if r.err != nil {
		return
	}
	r.w(sqlType)
	attrs := r.collectColumnAttrs(tbl, col.Name)
	if attrs.charsetNode != nil && r.db == ir.MySQL {
		r.w(" CHARACTER SET ")
		r.renderNode(attrs.charsetNode)
	}
	if attrs.collateNode != nil {
		r.w(" COLLATE ")
		r.renderNode(attrs.collateNode)
	}

	inlinePK := col.PrimaryKey && !tableUsesConstraintPK(tbl, r.db)

	// Auto-increment / Identity columns
	if col.Auto || (attrs.identityAlw && r.db == ir.PostgreSQL) {
		switch r.db {
		case ir.PostgreSQL:
			if attrs.identityAlw {
				r.w(" GENERATED ALWAYS AS IDENTITY")
			} else {
				r.w(" GENERATED BY DEFAULT AS IDENTITY")
			}
			if inlinePK {
				r.w(" PRIMARY KEY")
			} else if !col.Nullable && !forceNull {
				r.w(" NOT NULL")
			}
		case ir.MySQL:
			if attrs.invisible {
				r.w(" INVISIBLE")
			}
			r.w(" AUTO_INCREMENT")
			if inlinePK {
				r.w(" PRIMARY KEY")
			} else if !col.Nullable && !forceNull {
				r.w(" NOT NULL")
			}
			if attrs.commentNode != nil {
				r.w(" COMMENT ")
				prevLit := r.inLitCtx
				r.inLitCtx = true
				r.renderNode(attrs.commentNode)
				r.inLitCtx = prevLit
			}
		case ir.SQLite:
			if inlinePK {
				r.w(" PRIMARY KEY AUTOINCREMENT")
			} else if !col.Nullable && !forceNull {
				r.w(" NOT NULL")
			}
		}
		for _, rn := range attrs.rawColOptions {
			r.wb(' ')
			prevBare, prevLit := r.bareCols, r.inLitCtx
			r.bareCols, r.inLitCtx = true, true
			r.renderNode(rn)
			r.bareCols, r.inLitCtx = prevBare, prevLit
		}
		return
	}

	// Generated columns: GENERATED ALWAYS AS (expr) STORED|VIRTUAL precedes NOT NULL on MySQL 8.4 and is valid on PG & SQLite.
	if attrs.genExpr != nil {
		if r.db == ir.PostgreSQL && attrs.genStorage == "VIRTUAL" && !r.checkSince(18, "GENERATED ALWAYS AS ... VIRTUAL") {
			return
		}
		r.w(" GENERATED ALWAYS AS (")
		prevBare, prevLit := r.bareCols, r.inLitCtx
		r.bareCols, r.inLitCtx = true, true
		r.renderNode(attrs.genExpr)
		r.bareCols, r.inLitCtx = prevBare, prevLit
		r.w(") ")
		r.w(attrs.genStorage)
		if forceNull {
			r.w(" NULL")
		} else if inlinePK {
			r.w(" PRIMARY KEY")
		} else if !col.Nullable {
			r.w(" NOT NULL")
		}
		if attrs.invisible && r.db == ir.MySQL {
			r.w(" INVISIBLE")
		}
		if attrs.commentNode != nil && r.db == ir.MySQL {
			r.w(" COMMENT ")
			prevLit2 := r.inLitCtx
			r.inLitCtx = true
			r.renderNode(attrs.commentNode)
			r.inLitCtx = prevLit2
		}
		for _, rn := range attrs.rawColOptions {
			r.wb(' ')
			prevBare2, prevLit2 := r.bareCols, r.inLitCtx
			r.bareCols, r.inLitCtx = true, true
			r.renderNode(rn)
			r.bareCols, r.inLitCtx = prevBare2, prevLit2
		}
		return
	}

	// Standard column attributes
	if forceNull {
		r.w(" NULL")
	} else if !inlinePK && !col.Nullable {
		r.w(" NOT NULL")
	}
	if forceDefaultNull {
		r.w(" DEFAULT NULL")
	} else if attrs.hasDefault {
		r.w(" DEFAULT ")
		r.writeColumnDefaultExpr(rel, col, sqlType, attrs.defaultNode, forceNull)
		if r.err != nil {
			return
		}
	}
	if attrs.onUpdateTS && r.db == ir.MySQL {
		r.w(" ON UPDATE CURRENT_TIMESTAMP")
		r.w(mysqlTimestampPrecision(sqlType))
	}
	if attrs.invisible && r.db == ir.MySQL {
		r.w(" INVISIBLE")
	}
	if inlinePK {
		r.w(" PRIMARY KEY")
	}
	if attrs.commentNode != nil && r.db == ir.MySQL {
		r.w(" COMMENT ")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(attrs.commentNode)
		r.inLitCtx = prevLit
	}
	for _, rn := range attrs.rawColOptions {
		r.wb(' ')
		prevBare, prevLit := r.bareCols, r.inLitCtx
		r.bareCols, r.inLitCtx = true, true
		r.renderNode(rn)
		r.bareCols, r.inLitCtx = prevBare, prevLit
	}
}

func (r *renderer) columnSQLType(rel *ir.Rel, col ir.Column) string {
	// Check explicit db tag override: pg:..., mysql:..., sqlite:..., type:...
	opts, _ := splitTagFlags(col.Tag)
	for _, part := range opts {
		p := strings.TrimSpace(part)
		switch r.db {
		case ir.PostgreSQL:
			if v, ok := strings.CutPrefix(p, "pg:"); ok && v != "" {
				return v
			}
		case ir.MySQL:
			if v, ok := strings.CutPrefix(p, "mysql:"); ok && v != "" {
				return v
			}
		case ir.SQLite:
			if v, ok := strings.CutPrefix(p, "sqlite:"); ok && v != "" {
				return v
			}
		}
		if v, ok := strings.CutPrefix(p, "type:"); ok && v != "" {
			if r.db == ir.SQLite && strings.EqualFold(v, "date") {
				return "TEXT" // type:date stays TEXT on SQLite per 5.1.6 / SD-M4
			}
			return v
		}
	}
	if col.Type != nil {
		idx := 0
		if r.db == ir.MySQL {
			idx = 1
		} else if r.db == ir.SQLite {
			idx = 2
		}
		if nm := col.Type.Names[idx]; nm != "" {
			if r.db == ir.MySQL && strings.EqualFold(nm, "ENUM") && len(col.Type.Labels) > 0 {
				var sb strings.Builder
				sb.WriteString("ENUM(")
				for i, l := range col.Type.Labels {
					if i > 0 {
						sb.WriteString(", ")
					}
					sb.WriteByte('\'')
					sb.WriteString(strings.ReplaceAll(l, "'", "''"))
					sb.WriteByte('\'')
				}
				sb.WriteByte(')')
				return sb.String()
			}
			return nm
		}
	}
	// Resolve deform.Array[T] lazily when element type was registered after table declaration.
	if r.db == ir.PostgreSQL && col.Type != nil && col.Type.Go != nil &&
		col.Type.Go.Kind() == reflect.Slice &&
		col.Type.Go.PkgPath() == "github.com/ecospec/go-deform" &&
		strings.HasPrefix(col.Type.Go.Name(), "Array[") {
		if elemRec := ir.TypeOf(col.Type.Go.Elem()); elemRec != nil && elemRec.Names[0] != "" {
			return elemRec.Names[0] + "[]"
		}
	}
	// MySQL string without explicit length errors cleanly (5.1.6).
	if r.db == ir.MySQL && col.Type != nil && col.Type.Go != nil && col.Type.Go.Kind() == reflect.String {
		r.fail(ErrDefinition, "%q.%q is a Go string, which has no single mysql type; add type:varchar(n) to its db tag", rel.ID.Name, col.Name)
		return ""
	}
	return "TEXT"
}

func (r *renderer) writeForeignKeyDef(obj *ir.Object, def *ir.Def) {
	if obj.Name != "" {
		r.w("CONSTRAINT ")
		r.writeIdent(obj.Name)
		r.wb(' ')
	}
	r.w("FOREIGN KEY (")
	r.renderBareNodes(def.Keys)
	if len(def.Refs) == 0 || def.Refs[0].Rel() == nil {
		r.fail(ErrDefinition, "FOREIGN KEY %q missing References", obj.Name)
		return
	}
	r.w(") REFERENCES ")
	r.writeRelQualName(def.Refs[0].Rel())
	r.w(" (")
	r.renderBareNodes(def.Refs)
	r.wb(')')
	for _, cl := range def.Clauses {
		if cl.Phrase != "" {
			r.wb(' ')
			r.w(cl.Phrase)
		}
		if len(cl.Nodes) > 0 {
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "%s (column list) is only supported on PostgreSQL", cl.Phrase)
				return
			}
			if cl.Phrase != "ON DELETE SET NULL" && cl.Phrase != "ON DELETE SET DEFAULT" {
				r.fail(ErrDefinition, "%s does not accept a column list; only SET NULL and SET DEFAULT do", cl.Phrase)
				return
			}
			r.w(" (")
			r.renderBareNodes(cl.Nodes)
			r.wb(')')
		}
	}
}

func (r *renderer) renderBareNodes(nodes []*ir.Node) {
	prevBare, prevLit := r.bareCols, r.inLitCtx
	r.bareCols, r.inLitCtx = true, true
	defer func() { r.bareCols, r.inLitCtx = prevBare, prevLit }()
	for i, n := range nodes {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(n)
	}
}

func (r *renderer) writeTempOnCommitClause(c ir.Clause, isTemp bool) bool {
	switch c.Phrase {
	case "ON COMMIT DROP", "ON COMMIT DELETE ROWS", "ON COMMIT PRESERVE ROWS":
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "%s is only supported on PostgreSQL", c.Phrase)
			return true
		}
		if !isTemp {
			r.fail(ErrShape, "%s requires a temporary table", c.Phrase)
			return true
		}
		if c.Phrase == "ON COMMIT DROP" || c.Phrase == "ON COMMIT DELETE ROWS" {
			r.places &= ir.InTx | ir.InConnTx
		}
		r.wb(' ')
		r.w(c.Phrase)
		return true
	}
	return false
}

func (r *renderer) renderCreateTableAs(s *ir.Stmt) {
	tblClause, ok := firstClause(s, "TABLE")
	if !ok || len(tblClause.Rels) == 0 {
		r.fail(ErrDefinition, "CREATE TABLE AS missing target table")
		return
	}
	rel := tblClause.Rels[0]
	r.recordTarget(rel)
	isTemp := rel.ID.Kind == ir.RelTempTable
	r.w("CREATE ")
	if isTemp {
		r.w("TEMPORARY ")
	}
	r.w("TABLE ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	prevDDL := r.inDDL
	r.inDDL = true
	r.writeRelQualName(rel)
	r.inDDL = prevDDL
	for _, c := range s.Clauses {
		if c.Phrase == "TABLE" || c.Phrase == "IF NOT EXISTS" || c.Phrase == "AS" {
			continue
		}
		if r.writeTempOnCommitClause(c, isTemp) {
			if r.err != nil {
				return
			}
			continue
		}
		r.writeTableOrDDLOption(c, true)
	}
	r.w(" AS ")
	if asClause, ok := firstClause(s, "AS"); ok && len(asClause.Stmts) > 0 {
		r.renderStmt(asClause.Stmts[0])
	}
	r.plan = nil
}

func hasMySQLSpecialIndexKind(def *ir.Def) bool {
	if def == nil {
		return false
	}
	for _, cl := range def.Clauses {
		if cl.Phrase == "FULLTEXT" || cl.Phrase == "SPATIAL" {
			return true
		}
	}
	return false
}

func (r *renderer) writeMySQLInlineIndexDef(obj *ir.Object, def *ir.Def) {
	for _, cl := range def.Clauses {
		if cl.Phrase == "UNIQUE" || cl.Phrase == "FULLTEXT" || cl.Phrase == "SPATIAL" {
			r.w(cl.Phrase)
			r.wb(' ')
		}
	}
	r.w("INDEX ")
	r.writeIdent(obj.Name)
	r.w(" (")
	r.renderBareNodes(def.Keys)
	r.wb(')')
	for _, cl := range def.Clauses {
		switch cl.Phrase {
		case "WITH PARSER":
			if len(cl.Nodes) > 0 {
				r.w(" WITH PARSER ")
				r.renderNode(cl.Nodes[0])
			}
		case "COMMENT":
			if len(cl.Nodes) > 0 {
				r.w(" COMMENT ")
				prevLit := r.inLitCtx
				r.inLitCtx = true
				r.renderNode(cl.Nodes[0])
				r.inLitCtx = prevLit
			}
		}
	}
}

func (r *renderer) writeExcludeDef(obj *ir.Object, def *ir.Def) {
	if obj.Name != "" {
		r.w("CONSTRAINT ")
		r.writeIdent(obj.Name)
		r.wb(' ')
	}
	r.w("EXCLUDE")
	for _, cl := range def.Clauses {
		if cl.Phrase == "USING" && len(cl.Nodes) > 0 {
			r.w(" USING ")
			r.w(identNodeName(cl.Nodes[0]))
		}
	}
	r.w(" (")
	r.renderBareNodes(def.Keys)
	r.wb(')')
	if def.Cond != nil {
		r.w(" WHERE (")
		prevBare, prevLit := r.bareCols, r.inLitCtx
		r.bareCols, r.inLitCtx = true, true
		r.renderNode(def.Cond)
		r.bareCols, r.inLitCtx = prevBare, prevLit
		r.wb(')')
	}
}

func (r *renderer) renderCreateIndex(s *ir.Stmt, form *ir.Form) {
	idxClause, ok := firstClause(s, "INDEX")
	if !ok || len(idxClause.Objs) == 0 {
		r.fail(ErrDefinition, "CREATE INDEX missing index handle")
		return
	}
	obj := idxClause.Objs[0]
	def := obj.Definition(r.db)
	if def == nil {
		r.fail(ErrDefinition, "index %q has no definition", obj.Name)
		return
	}
	r.w("CREATE ")
	isUnique, isFullText, isSpatial := false, false, false
	usingMethod := ""
	var includeCols []*ir.Node
	nullsNotDistinct := false
	var withPairs []ir.Clause
	var withParser *ir.Node
	var commentNode *ir.Node
	var extraDefClauses []ir.Clause

	for _, cl := range def.Clauses {
		if cl.DBs != 0 && cl.DBs&r.db == 0 {
			r.checkDB(cl.DBs, cl.Phrase)
			return
		}
		switch cl.Phrase {
		case "UNIQUE":
			isUnique = true
		case "FULLTEXT":
			isFullText = true
		case "SPATIAL":
			isSpatial = true
		case "USING":
			if r.db == ir.SQLite {
				r.fail(ErrUnsupportedByDialect, "CREATE INDEX ... USING is not supported on SQLite")
				return
			}
			if len(cl.Nodes) > 0 {
				usingMethod = identNodeName(cl.Nodes[0])
			}
		case "INCLUDE":
			r.checkPhrase(form, "INCLUDE")
			if r.err != nil {
				return
			}
			includeCols = append(includeCols, cl.Nodes...)
		case "NULLS NOT DISTINCT":
			nullsNotDistinct = true
		case "WITH":
			withPairs = append(withPairs, cl)
		case "WITH PARSER":
			if len(cl.Nodes) > 0 {
				withParser = cl.Nodes[0]
			}
		case "COMMENT":
			if len(cl.Nodes) > 0 {
				commentNode = cl.Nodes[0]
			}
		default:
			extraDefClauses = append(extraDefClauses, cl)
		}
	}
	if isUnique {
		r.w("UNIQUE ")
	} else if isFullText {
		r.w("FULLTEXT ")
	} else if isSpatial {
		r.w("SPATIAL ")
	}
	r.w("INDEX ")
	if hasClause(s, "CONCURRENTLY") {
		r.checkPhrase(form, "CONCURRENTLY")
		r.w("CONCURRENTLY ")
	}
	if hasClause(s, "IF NOT EXISTS") {
		r.checkPhrase(form, "IF NOT EXISTS")
		r.w("IF NOT EXISTS ")
	}
	r.writeIdent(obj.Name)
	r.w(" ON ")
	r.writeRelQualName(obj.Owner)
	if usingMethod != "" && r.db == ir.PostgreSQL {
		r.w(" USING ")
		r.w(usingMethod)
	}
	r.w(" (")
	r.renderBareNodes(def.Keys)
	r.wb(')')
	if usingMethod != "" && r.db == ir.MySQL {
		r.w(" USING ")
		r.w(strings.ToUpper(usingMethod))
	}
	if len(includeCols) > 0 {
		r.w(" INCLUDE (")
		r.renderBareNodes(includeCols)
		r.wb(')')
	}
	if nullsNotDistinct {
		r.w(" NULLS NOT DISTINCT")
	}
	if len(withPairs) > 0 {
		r.w(" WITH (")
		for i, wp := range withPairs {
			if i > 0 {
				r.w(", ")
			}
			if len(wp.Nodes) >= 2 {
				r.w(identNodeName(wp.Nodes[0]))
				r.w(" = ")
				prevLit := r.inLitCtx
				r.inLitCtx = true
				r.renderNode(wp.Nodes[1])
				r.inLitCtx = prevLit
			}
		}
		r.wb(')')
	}
	if def.Cond != nil {
		if r.db == ir.MySQL {
			r.fail(ErrUnsupportedByDialect, "partial index WHERE is not supported on MySQL")
			return
		}
		r.w(" WHERE ")
		prevBare, prevLit := r.bareCols, r.inLitCtx
		r.bareCols, r.inLitCtx = true, true
		r.renderNode(def.Cond)
		r.bareCols, r.inLitCtx = prevBare, prevLit
	}
	if withParser != nil && r.db == ir.MySQL {
		r.w(" WITH PARSER ")
		r.renderNode(withParser)
	}
	if commentNode != nil && r.db == ir.MySQL {
		r.w(" COMMENT ")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(commentNode)
		r.inLitCtx = prevLit
	}
	for _, cl := range extraDefClauses {
		r.writeTableOrDDLOption(cl, true)
	}
	for _, c := range s.Clauses {
		if c.Phrase == "INDEX" || c.Phrase == "IF NOT EXISTS" || c.Phrase == "CONCURRENTLY" {
			continue
		}
		r.writeTableOrDDLOption(c, true)
	}
}

func (r *renderer) renderDropIndex(s *ir.Stmt, form *ir.Form) {
	idxClause, ok := firstClause(s, "INDEX")
	if !ok || len(idxClause.Objs) == 0 {
		r.fail(ErrDefinition, "DROP INDEX missing index handle")
		return
	}
	obj := idxClause.Objs[0]
	if obj.Owner != nil {
		r.recordTarget(obj.Owner)
	}
	r.w("DROP INDEX ")
	if hasClause(s, "CONCURRENTLY") {
		r.checkPhrase(form, "CONCURRENTLY")
		r.w("CONCURRENTLY ")
	}
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeIdent(obj.Name)
	if r.db == ir.MySQL && obj.Owner != nil {
		// Rewrite 20b: MySQL DROP INDEX requires ON table.
		r.w(" ON ")
		r.writeRelQualName(obj.Owner)
	}
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderCreateView(s *ir.Stmt, materialized bool) {
	phrase := "VIEW"
	if materialized {
		phrase = "MATERIALIZED VIEW"
	}
	vc, ok := firstClause(s, phrase)
	if !ok {
		vc, ok = firstClause(s, "VIEW")
	}
	var rel *ir.Rel
	name := ""
	if ok && len(vc.Objs) > 0 && vc.Objs[0] != nil {
		rel = vc.Objs[0].Owner
		name = vc.Objs[0].Name
	} else if ok && len(vc.Rels) > 0 && vc.Rels[0] != nil {
		rel = vc.Rels[0]
		name = rel.ID.Name
	}
	if rel == nil {
		r.fail(ErrDefinition, "CREATE %s missing view", phrase)
		return
	}
	tbl := rel.Table()
	if tbl == nil || tbl.Query == nil {
		r.fail(ErrDefinition, "view %q has no DefineView query", name)
		return
	}
	hasOrReplace := hasClause(s, "OR REPLACE")
	if hasOrReplace && r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "CREATE OR REPLACE VIEW is not supported on SQLite")
		return
	}
	if hasOrReplace && materialized {
		r.fail(ErrUnsupportedByDialect, "CREATE OR REPLACE MATERIALIZED VIEW is not supported on PostgreSQL")
		return
	}
	hasIfNotExists := hasClause(s, "IF NOT EXISTS")
	if hasIfNotExists && !materialized && r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "CREATE VIEW IF NOT EXISTS is only supported on SQLite; use OrReplace")
		return
	}

	var (
		definerOpt     *ir.Clause
		sqlSecurityOpt string
		withOpts       []ir.Clause
		hasCheckOpt    bool
		trailingOpts   []ir.Clause
	)
	collectOpt := func(opt ir.Clause) {
		if opt.DBs != 0 && opt.DBs&r.db == 0 {
			return
		}
		switch opt.Phrase {
		case "DEFINER":
			if r.db == ir.MySQL && !materialized && len(opt.Nodes) > 0 {
				c := opt
				definerOpt = &c
			}
		case "SQL SECURITY INVOKER", "SQL SECURITY DEFINER":
			if r.db == ir.MySQL && !materialized {
				sqlSecurityOpt = opt.Phrase
			}
		case "WITH":
			if r.db == ir.PostgreSQL && len(opt.Nodes) >= 2 {
				withOpts = append(withOpts, opt)
			}
		case "WITH CHECK OPTION":
			if !materialized && r.db != ir.SQLite {
				hasCheckOpt = true
			}
		default:
			trailingOpts = append(trailingOpts, opt)
		}
	}
	for _, opt := range tbl.Options {
		collectOpt(opt)
	}
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "VIEW", "MATERIALIZED VIEW", "OR REPLACE", "IF NOT EXISTS", "WITH NO DATA":
			continue
		default:
			collectOpt(c)
		}
	}

	r.recordTarget(rel)
	r.w("CREATE ")
	if hasOrReplace {
		r.w("OR REPLACE ")
	}
	if definerOpt != nil {
		r.w("DEFINER = ")
		r.writeRoleNode(definerOpt.Nodes[0])
		r.wb(' ')
	}
	if sqlSecurityOpt != "" {
		r.w(sqlSecurityOpt)
		r.wb(' ')
	}
	if materialized {
		r.w("MATERIALIZED ")
	}
	r.w("VIEW ")
	if hasIfNotExists {
		r.w("IF NOT EXISTS ")
	}
	r.writeRelQualName(rel)
	if len(withOpts) > 0 {
		r.w(" WITH (")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		for i, opt := range withOpts {
			if i > 0 {
				r.w(", ")
			}
			r.w(nodeIdentName(opt.Nodes[0]))
			r.w(" = ")
			r.renderNode(opt.Nodes[1])
		}
		r.inLitCtx = prevLit
		r.wb(')')
	}
	r.w(" AS ")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderStmt(tbl.Query)
	r.inLitCtx = prevLit
	if materialized && hasClause(s, "WITH NO DATA") {
		r.w(" WITH NO DATA")
	}
	if hasCheckOpt {
		r.w(" WITH CHECK OPTION")
	}
	for _, opt := range trailingOpts {
		r.writeTableOrDDLOption(opt, true)
	}
	r.plan = nil
}

func (r *renderer) renderDropGeneric(s *ir.Stmt, form *ir.Form, fid string) {
	if len(s.Clauses) == 0 || len(s.Clauses[0].Objs) == 0 {
		r.fail(ErrDefinition, "%s missing target", fid)
		return
	}
	objs := s.Clauses[0].Objs
	if r.db == ir.SQLite && len(objs) > 1 {
		r.fail(ErrUnsupportedByDialect, "SQLite %s accepts only one target per statement; drop each target separately", fid)
		return
	}
	r.w(fid)
	r.wb(' ')
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	for i, o := range objs {
		if i > 0 {
			r.w(", ")
		}
		if o.Owner != nil && (fid == "DROP TABLE" || fid == "DROP VIEW" || fid == "DROP MATERIALIZED VIEW") {
			r.recordTarget(o.Owner)
			r.writeRelQualName(o.Owner)
		} else {
			if fid == "DROP TRIGGER" && r.db == ir.SQLite && o != nil {
				if def := o.Definition(r.db); def != nil {
					for _, cl := range def.Clauses {
						if cl.Phrase == "TEMP" {
							r.places &= ir.InConn | ir.InConnTx
							r.w("temp.")
							break
						}
					}
				}
			}
			r.writeIdent(o.Name)
			if fid == "DROP TRIGGER" && r.db == ir.PostgreSQL && o.Owner != nil {
				// Rewrite 20b: PostgreSQL DROP TRIGGER requires ON table.
				r.w(" ON ")
				r.writeRelQualName(o.Owner)
			}
		}
	}
	if hasClause(s, "CASCADE") {
		if fid == "DROP TRIGGER" && r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "DROP TRIGGER ... CASCADE is only supported on PostgreSQL")
			return
		}
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderDropNamed(s *ir.Stmt, form *ir.Form, fid string) {
	r.w(fid)
	r.wb(' ')
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	if len(s.Clauses) > 0 && len(s.Clauses[0].Nodes) > 0 {
		r.renderNode(s.Clauses[0].Nodes[0])
	}
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderCreateNamed(s *ir.Stmt, fid string) {
	r.w(fid)
	r.wb(' ')
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	if len(s.Clauses) > 0 && len(s.Clauses[0].Nodes) > 0 {
		r.renderNode(s.Clauses[0].Nodes[0])
	}
}

func (r *renderer) renderCreateFunction(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE FUNCTION is only supported on PostgreSQL")
		return
	}
	if hasClause(s, "IF NOT EXISTS") {
		r.fail(ErrUnsupportedByDialect, "CREATE FUNCTION has no IF NOT EXISTS on PostgreSQL; use OrReplace()")
		return
	}
	fc, ok := firstClause(s, "FUNCTION")
	if !ok || len(fc.Objs) == 0 || fc.Objs[0] == nil || fc.Objs[0].Name == "" {
		r.fail(ErrDefinition, "CREATE FUNCTION missing function definition")
		return
	}
	obj := fc.Objs[0]
	def := obj.Definition(r.db)
	if def == nil || len(def.Clauses) == 0 {
		r.fail(ErrDefinition, "function %q has no definition", obj.Name)
		return
	}
	r.w("CREATE ")
	if hasClause(s, "OR REPLACE") {
		r.w("OR REPLACE ")
	}
	r.w("FUNCTION ")
	r.writeIdent(obj.Name)
	r.w("() RETURNS trigger LANGUAGE plpgsql AS ")

	var bodyRaw *ir.Node
	for _, cl := range def.Clauses {
		if cl.Phrase == "RETURNS trigger LANGUAGE plpgsql AS" && len(cl.Nodes) > 0 {
			bodyRaw = cl.Nodes[0]
			break
		}
	}
	if bodyRaw == nil {
		r.fail(ErrDefinition, "trigger function %q missing PL/pgSQL body", obj.Name)
		return
	}
	bodyText := r.renderRoutineBodyNode(bodyRaw)
	if r.err != nil {
		return
	}
	delim := chooseDollarTag(bodyText)
	r.w(delim)
	r.w(bodyText)
	r.w(delim)

	for _, cl := range def.Clauses {
		if cl.Phrase == "RETURNS trigger LANGUAGE plpgsql AS" {
			continue
		}
		r.writeTableOrDDLOption(cl, true)
	}
	for _, c := range s.Clauses {
		if c.Phrase == "FUNCTION" || c.Phrase == "OR REPLACE" || c.Phrase == "IF NOT EXISTS" {
			continue
		}
		r.writeTableOrDDLOption(c, true)
	}
}

func chooseDollarTag(body string) string {
	tag := "$deform$"
	if !strings.Contains(body, tag) {
		return tag
	}
	for i := 1; ; i++ {
		tag = fmt.Sprintf("$deform_%d$", i)
		if !strings.Contains(body, tag) {
			return tag
		}
	}
}

func (r *renderer) renderRoutineBodyNode(n *ir.Node) string {
	tpl := n.Name()
	if err := forms.ValidateRawBodySyntax(r.db, tpl); err != nil {
		r.fail(ErrRawArgMismatch, "%v", err)
		return ""
	}
	parts := forms.SplitRawPlaceholders(r.db, tpl)
	argc := n.NumArgs()
	if len(parts)-1 != argc {
		r.fail(ErrRawArgMismatch, "trigger function body has %d placeholders but got %d arguments", len(parts)-1, argc)
		return ""
	}
	savedBuf := r.buf
	savedPlaces := r.places
	savedLit := r.inLitCtx
	savedTrig := r.inTriggerBody
	r.buf = make([]byte, 0, len(tpl)+64)
	r.inLitCtx = true
	r.inTriggerBody = true
	for i, part := range parts {
		r.w(part)
		if i < argc {
			r.renderRawArg(n.ArgAt(i))
		}
	}
	rendered := string(r.buf)
	r.buf = savedBuf
	r.places = savedPlaces
	r.inLitCtx = savedLit
	r.inTriggerBody = savedTrig
	return rendered
}

func (r *renderer) renderDropFunction(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "DROP FUNCTION is only supported on PostgreSQL")
		return
	}
	fc, ok := firstClause(s, "FUNCTION")
	if !ok || len(fc.Objs) == 0 || fc.Objs[0] == nil || fc.Objs[0].Name == "" {
		r.fail(ErrDefinition, "DROP FUNCTION missing function")
		return
	}
	r.w("DROP FUNCTION ")
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeIdent(fc.Objs[0].Name)
	r.w("()")
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderExecuteFunction(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "pg.ExecuteFunction is only supported on PostgreSQL")
		return
	}
	if !r.inTriggerBody {
		r.fail(ErrShape, "pg.ExecuteFunction can only be used inside TriggerSpec.Do")
		return
	}
	ec, ok := firstClause(s, "EXECUTE FUNCTION")
	if !ok || len(ec.Objs) == 0 || ec.Objs[0] == nil || ec.Objs[0].Name == "" {
		r.fail(ErrDefinition, "pg.ExecuteFunction missing trigger function")
		return
	}
	r.w("EXECUTE FUNCTION ")
	r.writeIdent(ec.Objs[0].Name)
	r.w("()")
}

func (r *renderer) renderSetNew(s *ir.Stmt) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "my.SetNew is only supported on MySQL")
		return
	}
	if !r.inTriggerBody {
		r.fail(ErrShape, "my.SetNew can only be used inside a trigger body")
		return
	}
	if r.triggerTiming == "AFTER" {
		r.fail(ErrDefinition, "my.SetNew cannot be used in an AFTER trigger")
		return
	}
	if r.triggerOnlyDelete {
		r.fail(ErrShape, "BEFORE DELETE has no NEW row (my.SetNew)")
		return
	}
	sc, ok := firstClause(s, "SET NEW")
	if !ok || len(sc.Sets) == 0 || sc.Sets[0].Col == nil {
		r.fail(ErrShape, "my.SetNew missing assignment")
		return
	}
	assign := sc.Sets[0]
	if r.triggerTarget != nil && assign.Col.Rel() != nil && !assign.Col.Rel().SameDefinition(r.triggerTarget) {
		r.fail(ErrForeignColumn, "my.SetNew column %q belongs to %q, not trigger table %q", assign.Col.Name(), assign.Col.Rel().ID.Name, r.triggerTarget.ID.Name)
		return
	}
	colSpec := columnSpecForNode(r.triggerTarget, assign.Col)
	if colSpec.Generated {
		r.fail(ErrNotWritable, "cannot assign generated column %q in my.SetNew", colSpec.Name)
		return
	}
	if !colSpec.Nullable && assign.Src != nil && assign.Src.Op() != ir.OpLiteral && r.nodeMayBeNull(assign.Src) {
		tblName := ""
		if r.triggerTarget != nil {
			tblName = r.triggerTarget.ID.Name
		}
		r.fail(ErrMayBeNull, "%q.%q is NOT NULL, its source in my.SetNew can be NULL; use fn.Coalesce", tblName, colSpec.Name)
		return
	}
	r.w("SET NEW.")
	r.writeIdent(assign.Col.Name())
	r.w(" = ")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderNode(assign.Src)
	r.inLitCtx = prevLit
}

func (r *renderer) renderIfThen(s *ir.Stmt) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "my.IfThen is only supported on MySQL")
		return
	}
	if !r.inTriggerBody {
		r.fail(ErrShape, "my.IfThen can only be used inside a trigger body")
		return
	}
	ic, ok := firstClause(s, "IF")
	if !ok || len(ic.Nodes) == 0 || ic.Nodes[0] == nil {
		r.fail(ErrShape, "my.IfThen missing condition")
		return
	}
	if len(ic.Stmts) == 0 {
		r.fail(ErrShape, "my.IfThen requires at least one body statement")
		return
	}
	r.w("IF ")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderNode(ic.Nodes[0])
	r.w(" THEN ")
	for _, bs := range ic.Stmts {
		r.renderStmt(bs)
		r.w("; ")
	}
	r.inLitCtx = prevLit
	r.w("END IF")
}

func (r *renderer) renderSignal(s *ir.Stmt) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "my.Signal is only supported on MySQL")
		return
	}
	sc, ok := firstClause(s, "SIGNAL SQLSTATE")
	if !ok || len(sc.Nodes) < 2 {
		r.fail(ErrShape, "my.Signal missing sqlstate or message")
		return
	}
	r.w("SIGNAL SQLSTATE ")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderNode(sc.Nodes[0])
	r.w(" SET MESSAGE_TEXT = ")
	r.renderNode(sc.Nodes[1])
	r.inLitCtx = prevLit
}

func (r *renderer) renderSelectRaise(s *ir.Stmt) {
	if r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "SELECT RAISE is only supported on SQLite")
		return
	}
	if !r.inTriggerBody {
		r.fail(ErrShape, "lite.Raise* can only be used inside a trigger body")
		return
	}
	if len(s.Clauses) == 0 {
		r.fail(ErrShape, "SELECT RAISE missing action")
		return
	}
	c := s.Clauses[0]
	action := strings.TrimPrefix(c.Phrase, "RAISE ")
	r.w("SELECT RAISE(")
	r.w(action)
	if len(c.Nodes) > 0 && c.Nodes[0] != nil {
		r.w(", ")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(c.Nodes[0])
		r.inLitCtx = prevLit
	}
	r.wb(')')
}

func (r *renderer) renderCreateTrigger(s *ir.Stmt) {
	tc, ok := firstClause(s, "TRIGGER")
	if !ok || len(tc.Objs) == 0 {
		r.fail(ErrDefinition, "CREATE TRIGGER missing trigger")
		return
	}
	obj := tc.Objs[0]
	def := obj.Definition(r.db)
	if def == nil {
		r.fail(ErrDefinition, "trigger %q has no definition on %s", obj.Name, r.dialect.Name())
		return
	}
	orReplace := hasClause(s, "OR REPLACE")
	ifNotExists := hasClause(s, "IF NOT EXISTS")
	if orReplace && r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE OR REPLACE TRIGGER is only supported on PostgreSQL")
		return
	}
	if ifNotExists && r.db == ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE TRIGGER IF NOT EXISTS is not supported on PostgreSQL; use OrReplace()")
		return
	}

	isTemp := false
	timing := ""
	hasStmtGranularity := false
	var events []ir.Clause
	hasInsert, hasUpdate, hasDelete := false, false, false

	for _, cl := range def.Clauses {
		switch cl.Phrase {
		case "TEMP":
			if r.db != ir.SQLite {
				r.fail(ErrUnsupportedByDialect, "TEMP trigger is only supported on SQLite")
				return
			}
			isTemp = true
			r.places &= ir.InConn | ir.InConnTx
		case "BEFORE", "AFTER", "INSTEAD OF":
			if cl.Phrase == "INSTEAD OF" {
				if r.db == ir.MySQL {
					r.fail(ErrUnsupportedByDialect, "INSTEAD OF trigger is not supported on MySQL")
					return
				}
				if obj.Owner != nil && obj.Owner.ID.Kind != ir.RelView {
					r.fail(ErrDefinition, "INSTEAD OF trigger %q is only valid on a view", obj.Name)
					return
				}
			}
			timing = cl.Phrase
		case "INSERT":
			hasInsert = true
			events = append(events, cl)
		case "UPDATE":
			hasUpdate = true
			events = append(events, cl)
		case "UPDATE OF":
			if r.db == ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "UPDATE OF is not supported on MySQL triggers")
				return
			}
			hasUpdate = true
			events = append(events, cl)
		case "DELETE":
			hasDelete = true
			events = append(events, cl)
		case "FOR EACH STATEMENT":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "FOR EACH STATEMENT trigger is only supported on PostgreSQL")
				return
			}
			hasStmtGranularity = true
		}
	}
	if len(events) == 0 {
		r.fail(ErrDefinition, "trigger %q specifies no event (Insert, Update, or Delete)", obj.Name)
		return
	}
	if len(events) > 1 && r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "%s triggers accept only one event per trigger", r.dialect.Name())
		return
	}
	if def.Cond != nil && r.db == ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "WHEN on CREATE TRIGGER is not supported on MySQL; use my.IfThen in Do")
		return
	}
	if len(def.Body) == 0 {
		r.fail(ErrDefinition, "trigger %q has no Do body", obj.Name)
		return
	}
	if r.db == ir.PostgreSQL && (len(def.Body) != 1 || def.Body[0].Form != "EXECUTE FUNCTION") {
		r.fail(ErrShape, "PostgreSQL TriggerSpec.Do requires a single pg.ExecuteFunction(fn)")
		return
	}

	r.w("CREATE ")
	if orReplace {
		r.w("OR REPLACE ")
	}
	if isTemp {
		r.w("TEMP ")
	}
	r.w("TRIGGER ")
	if ifNotExists {
		r.w("IF NOT EXISTS ")
	}
	r.writeIdent(obj.Name)
	if timing != "" {
		r.wb(' ')
		r.w(timing)
	}
	for i, ev := range events {
		if i == 0 {
			r.wb(' ')
		} else {
			r.w(" OR ")
		}
		r.w(ev.Phrase)
		if ev.Phrase == "UPDATE OF" {
			for j, col := range ev.Nodes {
				if j == 0 {
					r.wb(' ')
				} else {
					r.w(", ")
				}
				r.writeIdent(col.Name())
			}
		}
	}
	r.w(" ON ")
	r.writeRelQualName(obj.Owner)
	if hasStmtGranularity {
		r.w(" FOR EACH STATEMENT")
	} else {
		r.w(" FOR EACH ROW")
	}

	prevTrig := r.inTriggerBody
	prevTarget := r.triggerTarget
	prevTiming := r.triggerTiming
	prevOnlyDel := r.triggerOnlyDelete
	prevInsOnly := r.triggerInsertOnly
	prevPlaces := r.places

	r.inTriggerBody = true
	r.triggerTarget = obj.Owner
	r.triggerTiming = timing
	r.triggerOnlyDelete = hasDelete && !hasInsert && !hasUpdate
	r.triggerInsertOnly = hasInsert && !hasUpdate && !hasDelete

	if def.Cond != nil {
		r.w(" WHEN (")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(def.Cond)
		r.inLitCtx = prevLit
		r.wb(')')
	}
	if r.db == ir.MySQL || r.db == ir.SQLite {
		r.w(" BEGIN ")
		for _, bs := range def.Body {
			prevLit := r.inLitCtx
			r.inLitCtx = true
			r.renderStmt(bs)
			r.inLitCtx = prevLit
			r.w("; ")
		}
		r.w("END")
	} else {
		r.wb(' ')
		r.renderStmt(def.Body[0])
	}

	r.places = prevPlaces
	r.inTriggerBody = prevTrig
	r.triggerTarget = prevTarget
	r.triggerTiming = prevTiming
	r.triggerOnlyDelete = prevOnlyDel
	r.triggerInsertOnly = prevInsOnly
}

func identNodeName(n *ir.Node) string {
	if n == nil {
		return ""
	}
	if parts, ok := n.Val().([]string); ok && len(parts) > 0 {
		return parts[0]
	}
	if n.Name() != "" {
		return n.Name()
	}
	if s, ok := n.Val().(string); ok {
		return s
	}
	return fmt.Sprint(n.Val())
}

func (r *renderer) writeTargetObjName(obj *ir.Object) {
	if obj == nil {
		return
	}
	if obj.Owner != nil {
		r.writeRelQualName(obj.Owner)
		return
	}
	r.writeIdent(obj.Name)
}

func (r *renderer) writeConstraintBody(obj *ir.Object, def *ir.Def) {
	switch obj.Kind {
	case ir.ObjectPrimaryKey:
		if obj.Name != "" && r.db != ir.MySQL {
			r.w("CONSTRAINT ")
			r.writeIdent(obj.Name)
			r.wb(' ')
		}
		r.w("PRIMARY KEY (")
		r.renderBareNodes(def.Keys)
		r.wb(')')
	case ir.ObjectUnique:
		if obj.Name != "" {
			r.w("CONSTRAINT ")
			r.writeIdent(obj.Name)
			r.wb(' ')
		}
		r.w("UNIQUE (")
		r.renderBareNodes(def.Keys)
		r.wb(')')
	case ir.ObjectCheck:
		if obj.Name != "" {
			r.w("CONSTRAINT ")
			r.writeIdent(obj.Name)
			r.wb(' ')
		}
		r.w("CHECK (")
		prevBare, prevLit := r.bareCols, r.inLitCtx
		r.bareCols, r.inLitCtx = true, true
		r.renderNode(def.Cond)
		r.bareCols, r.inLitCtx = prevBare, prevLit
		r.wb(')')
	case ir.ObjectForeignKey:
		r.writeForeignKeyDef(obj, def)
	case ir.ObjectExclude:
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "EXCLUDE constraint %q is only supported on PostgreSQL", obj.Name)
			return
		}
		r.writeExcludeDef(obj, def)
	case ir.ObjectNotNull:
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "NOT NULL constraint object is only supported on PostgreSQL 18+")
			return
		}
		if !r.checkSince(18, "ADD CONSTRAINT ... NOT NULL") {
			return
		}
		if obj.Name != "" {
			r.w("CONSTRAINT ")
			r.writeIdent(obj.Name)
			r.wb(' ')
		}
		r.w("NOT NULL ")
		if len(def.Keys) > 0 {
			r.writeIdent(def.Keys[0].Name())
		}
	default:
		r.fail(ErrDefinition, "unsupported constraint kind %d on %q", obj.Kind, obj.Name)
	}
}

func (r *renderer) renderAlterTable(s *ir.Stmt) {
	tc, ok := firstClause(s, "TABLE")
	if !ok || len(tc.Rels) == 0 {
		r.fail(ErrDefinition, "ALTER TABLE missing table")
		return
	}
	rel := tc.Rels[0]
	tbl := rel.Table()
	r.recordTarget(rel)
	// Rewrite 20a: PostgreSQL RENAME INDEX is a standalone ALTER INDEX statement.
	if r.db == ir.PostgreSQL {
		if ri, ok := firstClause(s, "RENAME INDEX"); ok && len(ri.Objs) >= 2 {
			if len(s.Clauses) != 2 {
				r.fail(ErrUnsupportedByDialect, "RENAME INDEX cannot be combined with other ALTER TABLE actions on PostgreSQL")
				return
			}
			r.w("ALTER INDEX ")
			r.writeIdent(ri.Objs[0].Name)
			r.w(" RENAME TO ")
			r.writeIdent(ri.Objs[1].Name)
			return
		}
	}
	r.w("ALTER TABLE ")
	r.writeRelQualName(rel)
	wrote := 0
	hasRenameAction := false
	for i := 0; i < len(s.Clauses); i++ {
		c := s.Clauses[i]
		if c.Phrase == "TABLE" {
			continue
		}
		if c.DBs != 0 && c.DBs&r.db == 0 {
			r.checkDB(c.DBs, c.Phrase)
			return
		}
		if r.db == ir.SQLite && wrote >= 1 {
			r.fail(ErrUnsupportedByDialect, "SQLite ALTER TABLE supports only one action per statement")
			return
		}
		if wrote > 0 {
			if r.db == ir.PostgreSQL && (hasRenameAction || c.Phrase == "RENAME COLUMN" || c.Phrase == "RENAME CONSTRAINT") {
				r.fail(ErrUnsupportedByDialect, "%s cannot be combined with other ALTER TABLE actions on PostgreSQL", c.Phrase)
				return
			}
			r.w(", ")
		} else {
			r.wb(' ')
		}
		switch c.Phrase {
		case "ADD COLUMN":
			forceNull := false
			forceDefaultNull := false
			for i+1 < len(s.Clauses) {
				next := s.Clauses[i+1].Phrase
				if next == "NULL" {
					forceNull = true
					i++
				} else if next == "DEFAULT NULL" {
					forceDefaultNull = true
					i++
				} else {
					break
				}
			}
			if len(c.Nodes) > 0 {
				col := columnSpecForNode(rel, c.Nodes[0])
				if r.db == ir.MySQL && !col.Nullable && !forceNull && !col.Auto && !col.Generated {
					attrs := r.collectColumnAttrs(tbl, col.Name)
					if !attrs.hasDefault && !forceDefaultNull {
						r.fail(ErrDefinition, "MySQL ADD COLUMN %q.%q is NOT NULL without a default (would fill existing rows with zero/empty); add a Default in DefineTable or call .Null() first", rel.ID.Name, col.Name)
						return
					}
				}
				r.w("ADD COLUMN ")
				r.writeColumnDefWithOpts(rel, tbl, col, forceNull, forceDefaultNull)
			}
		case "DROP COLUMN":
			r.w("DROP COLUMN ")
			if len(c.Nodes) > 0 {
				r.writeIdent(identNodeName(c.Nodes[0]))
			}
		case "RENAME COLUMN":
			hasRenameAction = true
			r.w("RENAME COLUMN ")
			if len(c.Nodes) > 0 {
				r.writeIdent(identNodeName(c.Nodes[0]))
			}
			if i+1 < len(s.Clauses) && s.Clauses[i+1].Phrase == "TO" {
				i++
				r.w(" TO ")
				if len(s.Clauses[i].Nodes) > 0 {
					r.writeIdent(identNodeName(s.Clauses[i].Nodes[0]))
				}
			}
		case "ALTER COLUMN TYPE":
			if r.db != ir.PostgreSQL {
				if r.db == ir.MySQL {
					r.fail(ErrUnsupportedByDialect, "SetType is not supported on MySQL; use ModifyColumn")
				} else {
					r.fail(ErrUnsupportedByDialect, "SetType is not supported on SQLite; rebuild the table")
				}
				return
			}
			if len(c.Nodes) > 0 {
				col := columnSpecForNode(rel, c.Nodes[0])
				r.w("ALTER COLUMN ")
				r.writeIdent(col.Name)
				r.w(" TYPE ")
				sqlType := r.columnSQLType(rel, col)
				if r.err != nil {
					return
				}
				r.w(sqlType)
				attrs := r.collectColumnAttrs(tbl, col.Name)
				if attrs.collateNode != nil {
					r.w(" COLLATE ")
					r.renderNode(attrs.collateNode)
				}
				if i+1 < len(s.Clauses) && s.Clauses[i+1].Phrase == "USING" {
					i++
					r.w(" USING ")
					if len(s.Clauses[i].Nodes) > 0 {
						prevBare, prevLit := r.bareCols, r.inLitCtx
						r.bareCols, r.inLitCtx = true, true
						r.renderNode(s.Clauses[i].Nodes[0])
						r.bareCols, r.inLitCtx = prevBare, prevLit
					}
				}
			}
		case "MODIFY COLUMN":
			if r.db != ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "ModifyColumn is only supported on MySQL")
				return
			}
			if len(c.Nodes) > 0 {
				col := columnSpecForNode(rel, c.Nodes[0])
				r.w("MODIFY COLUMN ")
				r.writeColumnDefWithOpts(rel, tbl, col, false, false)
			}
		case "SET DEFAULT":
			if r.db == ir.SQLite {
				r.fail(ErrUnsupportedByDialect, "SetDefault is not supported on SQLite; rebuild the table")
				return
			}
			if len(c.Nodes) > 0 {
				col := columnSpecForNode(rel, c.Nodes[0])
				attrs := r.collectColumnAttrs(tbl, col.Name)
				if !attrs.hasDefault {
					r.fail(ErrDefinition, "SetDefault on %q.%q requires a Default or DefaultExpr in DefineTable", rel.ID.Name, col.Name)
					return
				}
				sqlType := r.columnSQLType(rel, col)
				if r.err != nil {
					return
				}
				r.w("ALTER COLUMN ")
				r.writeIdent(col.Name)
				r.w(" SET DEFAULT ")
				r.writeColumnDefaultExpr(rel, col, sqlType, attrs.defaultNode, false)
			}
		case "DROP DEFAULT":
			if r.db == ir.SQLite {
				r.fail(ErrUnsupportedByDialect, "DropDefault is not supported on SQLite; rebuild the table")
				return
			}
			if len(c.Nodes) > 0 {
				r.w("ALTER COLUMN ")
				r.writeIdent(c.Nodes[0].Name())
				r.w(" DROP DEFAULT")
			}
		case "SET NOT NULL":
			if r.db == ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "SetNotNull is not supported on MySQL; use ModifyColumn")
				return
			}
			if r.db == ir.SQLite && !r.checkSince(35300, "ALTER COLUMN ... SET NOT NULL") {
				return
			}
			if len(c.Nodes) > 0 {
				r.w("ALTER COLUMN ")
				r.writeIdent(c.Nodes[0].Name())
				r.w(" SET NOT NULL")
			}
		case "DROP NOT NULL":
			if r.db == ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "DropNotNull is not supported on MySQL; use ModifyColumn")
				return
			}
			if r.db == ir.SQLite && !r.checkSince(35300, "ALTER COLUMN ... DROP NOT NULL") {
				return
			}
			if len(c.Nodes) > 0 {
				r.w("ALTER COLUMN ")
				r.writeIdent(c.Nodes[0].Name())
				r.w(" DROP NOT NULL")
			}
		case "ADD CONSTRAINT":
			notValid := false
			if i+1 < len(s.Clauses) && s.Clauses[i+1].Phrase == "NOT VALID" {
				i++
				if r.db != ir.PostgreSQL {
					r.fail(ErrUnsupportedByDialect, "NOT VALID is only supported on PostgreSQL")
					return
				}
				notValid = true
			}
			for j, obj := range c.Objs {
				if j > 0 {
					if r.db == ir.SQLite {
						r.fail(ErrUnsupportedByDialect, "SQLite ALTER TABLE supports only one action per statement")
						return
					}
					r.w(", ")
				}
				def := obj.Definition(r.db)
				if def == nil {
					r.fail(ErrDefinition, "constraint %q has no definition on %s", obj.Name, r.dialect.Name())
					return
				}
				if r.db == ir.SQLite {
					if obj.Kind != ir.ObjectCheck {
						r.fail(ErrUnsupportedByDialect, "SQLite ADD CONSTRAINT supports CHECK constraints only")
						return
					}
					if !r.checkSince(35300, "ADD CONSTRAINT") {
						return
					}
				}
				r.w("ADD ")
				r.writeConstraintBody(obj, def)
				if notValid {
					r.w(" NOT VALID")
				}
			}
		case "VALIDATE CONSTRAINT":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "VALIDATE CONSTRAINT is only supported on PostgreSQL")
				return
			}
			if len(c.Objs) > 0 {
				r.w("VALIDATE CONSTRAINT ")
				r.writeIdent(c.Objs[0].Name)
			}
		case "DROP CONSTRAINT":
			if r.db == ir.SQLite && !r.checkSince(35300, "DROP CONSTRAINT") {
				return
			}
			if len(c.Objs) > 0 {
				r.w("DROP CONSTRAINT ")
				r.writeIdent(c.Objs[0].Name)
			}
		case "RENAME CONSTRAINT":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "RENAME CONSTRAINT is only supported on PostgreSQL")
				return
			}
			hasRenameAction = true
			if len(c.Objs) >= 2 {
				if c.Objs[0].Name == "" || c.Objs[1].Name == "" {
					r.fail(ErrDefinition, "RENAME CONSTRAINT requires named constraint handles")
					return
				}
				r.w("RENAME CONSTRAINT ")
				r.writeIdent(c.Objs[0].Name)
				r.w(" TO ")
				r.writeIdent(c.Objs[1].Name)
			}
		case "ADD INDEX":
			if r.db != ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "ALTER TABLE ... ADD INDEX is only supported on MySQL; use CreateIndex")
				return
			}
			if len(c.Objs) > 0 {
				obj := c.Objs[0]
				def := obj.Definition(r.db)
				if def == nil {
					r.fail(ErrDefinition, "index %q has no definition", obj.Name)
					return
				}
				r.w("ADD ")
				for _, cl := range def.Clauses {
					if cl.Phrase == "UNIQUE" || cl.Phrase == "FULLTEXT" || cl.Phrase == "SPATIAL" {
						r.w(cl.Phrase)
						r.wb(' ')
					}
				}
				r.w("INDEX ")
				r.writeIdent(obj.Name)
				r.w(" (")
				r.renderBareNodes(def.Keys)
				r.wb(')')
			}
		case "DROP INDEX":
			if r.db != ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "ALTER TABLE ... DROP INDEX is only supported on MySQL; use DropIndex")
				return
			}
			if len(c.Objs) > 0 {
				r.w("DROP INDEX ")
				r.writeIdent(c.Objs[0].Name)
			}
		case "RENAME INDEX":
			if r.db != ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "ALTER TABLE ... RENAME INDEX is not supported on %s", r.dialect.Name())
				return
			}
			if len(c.Objs) >= 2 {
				r.w("RENAME INDEX ")
				r.writeIdent(c.Objs[0].Name)
				r.w(" TO ")
				r.writeIdent(c.Objs[1].Name)
			}
		case "ENABLE ROW LEVEL SECURITY", "DISABLE ROW LEVEL SECURITY", "FORCE ROW LEVEL SECURITY", "NO FORCE ROW LEVEL SECURITY":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "%s is only supported on PostgreSQL", c.Phrase)
				return
			}
			r.w(c.Phrase)
		case "TO", "USING", "NULL", "DEFAULT NULL", "NOT VALID":
			r.fail(ErrShape, "%s must immediately follow its parent ALTER TABLE action", c.Phrase)
			return
		case "PARTITION BY":
			if r.db != ir.MySQL {
				r.fail(ErrUnsupportedByDialect, "my.PartitionBy is only supported on MySQL")
				return
			}
			foundPart := false
			if tbl != nil {
				for _, opt := range tbl.Options {
					if opt.Phrase == "PARTITION BY RANGE COLUMNS" || opt.Phrase == "PARTITION BY LIST COLUMNS" || (opt.Phrase == "PARTITION BY HASH" && opt.DBs&ir.MySQL != 0) {
						r.writeTableOrDDLOption(opt, false)
						foundPart = true
						break
					}
				}
			}
			if !foundPart {
				r.fail(ErrDefinition, "my.PartitionBy requires a partition definition on model %q", rel.ID.Name)
				return
			}
		default:
			r.writeTableOrDDLOption(c, false)
		}
		if r.err != nil {
			return
		}
		wrote++
	}
}

func columnSpecForNode(rel *ir.Rel, n *ir.Node) ir.Column {
	if rel != nil {
		if tbl := rel.Table(); tbl != nil {
			for _, c := range tbl.Columns {
				if c.Name == n.Name() {
					return c
				}
			}
		} else if rel.Of != nil {
			for _, c := range rel.Of.Columns {
				if c.Name == n.Name() {
					return c
				}
			}
		}
	}
	return ir.Column{Name: n.Name(), Type: n.Type(), Nullable: irNodeMayBeNull(n, nil)}
}

func (r *renderer) renderRenameTable(s *ir.Stmt) {
	if r.db == ir.MySQL {
		r.w("RENAME TABLE ")
		wrote := 0
		for i := 0; i+1 < len(s.Clauses); i += 2 {
			if wrote > 0 {
				r.w(", ")
			}
			r.writeTargetObjName(s.Clauses[i].Objs[0])
			r.w(" TO ")
			r.writeIdent(identNodeName(s.Clauses[i+1].Nodes[0]))
			wrote++
		}
		return
	}
	if len(s.Clauses) > 2 {
		r.fail(ErrUnsupportedByDialect, "multi-table RenameTable.And is only supported on MySQL")
		return
	}
	r.w("ALTER TABLE ")
	r.writeTargetObjName(s.Clauses[0].Objs[0])
	r.w(" RENAME TO ")
	r.writeIdent(identNodeName(s.Clauses[1].Nodes[0]))
}

func (r *renderer) renderRenameView(s *ir.Stmt) {
	if r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "RENAME VIEW is not supported on SQLite; drop and recreate the view")
		return
	}
	obj := s.Clauses[0].Objs[0]
	to := identNodeName(s.Clauses[1].Nodes[0])
	if r.db == ir.MySQL {
		r.w("RENAME TABLE ")
		r.writeTargetObjName(obj)
		r.w(" TO ")
		r.writeIdent(to)
		return
	}
	if obj.Gone {
		r.fail(ErrShape, "cannot determine whether Gone view %q is a view or materialized view on PostgreSQL", obj.Name)
		return
	}
	if obj.Owner != nil && obj.Owner.ID.Kind == ir.RelMaterializedView {
		r.w("ALTER MATERIALIZED VIEW ")
	} else {
		r.w("ALTER VIEW ")
	}
	r.writeTargetObjName(obj)
	r.w(" RENAME TO ")
	r.writeIdent(to)
}

func (r *renderer) renderTruncate(s *ir.Stmt) {
	if r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "TRUNCATE is not supported on SQLite; use Delete(T).AllowGlobal()")
		return
	}
	r.w("TRUNCATE TABLE ")
	tc, _ := firstClause(s, "TABLE")
	for i, rel := range tc.Rels {
		if i > 0 {
			r.w(", ")
		}
		r.recordTarget(rel)
		r.writeRelQualName(rel)
	}
	if hasClause(s, "RESTART IDENTITY") {
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "RESTART IDENTITY is only supported on PostgreSQL")
			return
		}
		r.w(" RESTART IDENTITY")
	}
	if hasClause(s, "CASCADE") {
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "TRUNCATE ... CASCADE is only supported on PostgreSQL")
			return
		}
		r.w(" CASCADE")
	}
}

func (r *renderer) renderGrantRevoke(s *ir.Stmt, fid string) {
	if r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "%s is not supported on SQLite", fid)
		return
	}
	if len(s.Clauses) == 0 || len(s.Clauses[0].Nodes) == 0 {
		r.fail(ErrDefinition, "%s requires at least one privilege", fid)
		return
	}
	// Column-level privileges attach to each privilege before ON: GRANT SELECT (c1, c2) ON tbl TO role.
	var grantCols []*ir.Node
	if onC, ok := firstClause(s, "ON"); ok && len(onC.Nodes) > 0 {
		grantCols = onC.Nodes
	}
	r.w(fid)
	r.wb(' ')
	for i, n := range s.Clauses[0].Nodes {
		if i > 0 {
			r.w(", ")
		}
		r.w(n.Name())
		if len(grantCols) > 0 {
			r.w(" (")
			for j, col := range grantCols {
				if j > 0 {
					r.w(", ")
				}
				r.writeIdent(col.Name())
			}
			r.wb(')')
		}
	}
	for _, c := range s.Clauses[1:] {
		r.wb(' ')
		switch c.Phrase {
		case "ON":
			r.w("ON ")
			if len(c.Objs) == 0 || c.Objs[0] == nil {
				r.fail(ErrDefinition, "%s ON missing target object", fid)
				return
			}
			obj := c.Objs[0]
			switch {
			case obj.Owner != nil:
				r.writeRelQualName(obj.Owner)
			case obj.Kind == ir.ObjectSequence:
				if r.db != ir.PostgreSQL {
					r.fail(ErrUnsupportedByDialect, "%s ON SEQUENCE is only supported on PostgreSQL", fid)
					return
				}
				r.w("SEQUENCE ")
				r.writeIdent(obj.Name)
			case obj.Kind == ir.ObjectFunction:
				if r.db != ir.PostgreSQL {
					r.fail(ErrUnsupportedByDialect, "%s ON FUNCTION is only supported on PostgreSQL", fid)
					return
				}
				r.w("FUNCTION ")
				r.writeIdent(obj.Name)
				r.w("()")
			case obj.Kind == ir.ObjectSchema:
				if r.db == ir.MySQL {
					r.writeIdent(obj.Name)
					r.w(".*")
				} else {
					r.w("SCHEMA ")
					r.writeIdent(obj.Name)
				}
			default:
				r.writeIdent(obj.Name)
			}
		case "ON SCHEMA":
			if r.db != ir.PostgreSQL {
				r.fail(ErrUnsupportedByDialect, "%s ON SCHEMA is only supported on PostgreSQL; use my.AllTables on MySQL", fid)
				return
			}
			r.w("ON SCHEMA ")
			if len(c.Nodes) > 0 {
				r.writeIdent(nodeIdentName(c.Nodes[0]))
			}
		case "TO", "FROM":
			r.w(c.Phrase)
			r.wb(' ')
			for i, n := range c.Nodes {
				if i > 0 {
					r.w(", ")
				}
				r.writeRoleNode(n)
			}
		default:
			r.w(c.Phrase)
		}
	}
}

func (r *renderer) renderExplain(s *ir.Stmt) {
	switch r.db {
	case ir.PostgreSQL:
		r.renderPGExplain(s)
	case ir.MySQL:
		r.renderMySQLExplain(s)
	default:
		r.fail(ErrUnsupportedByDialect, "EXPLAIN is not supported on %s; use lite.ExplainQueryPlan", r.dialect.Name())
	}
}

func (r *renderer) renderPGExplain(s *ir.Stmt) {
	r.w("EXPLAIN")
	var opts []string
	var inner *ir.Stmt
	var extTarget interface{ ToSQL() (string, []any, error) }
	var rawNode *ir.Node
	analyze := false
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "OPTION":
			for _, n := range c.Nodes {
				opt := n.Name()
				if opt == "" {
					continue
				}
				opts = append(opts, opt)
				upper := strings.ToUpper(opt)
				if upper == "ANALYZE" || upper == "ANALYZE TRUE" {
					analyze = true
				}
			}
		case "STATEMENT":
			if len(c.Stmts) > 0 {
				inner = c.Stmts[0]
			} else if len(c.Nodes) > 0 {
				if et, ok := c.Nodes[0].Val().(interface{ ToSQL() (string, []any, error) }); ok {
					extTarget = et
				} else {
					rawNode = c.Nodes[0]
				}
			}
		}
	}
	if len(opts) > 0 {
		r.w(" (")
		r.w(strings.Join(opts, ", "))
		r.wb(')')
	}
	r.wb(' ')
	prevWrites := r.writes
	r.writes = false
	switch {
	case inner != nil:
		r.renderStmt(inner)
		if !analyze {
			r.writes = prevWrites
		}
	case extTarget != nil:
		txt, args, err := extTarget.ToSQL()
		if err != nil {
			r.err = err
			return
		}
		r.w(txt)
		r.args = append(r.args, args...)
		r.paramCount += len(args)
		if !analyze {
			r.writes = prevWrites
		}
	case rawNode != nil:
		r.renderNode(rawNode)
		if !analyze {
			r.writes = prevWrites
		}
	default:
		r.fail(ErrShape, "pg.Explain missing target statement")
		return
	}
	r.restoreExplainPlan(s)
}

func (r *renderer) restoreExplainPlan(s *ir.Stmt) {
	if r.err != nil {
		return
	}
	if s.Proj.Kind == ir.ProjFunc {
		p, err := planProjection(s)
		if err != nil {
			r.err = err
			return
		}
		r.plan = p
		return
	}
	r.plan = nil
}

func (r *renderer) renderMySQLExplain(s *ir.Stmt) {
	var opts []string
	var inner *ir.Stmt
	analyze := false
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "STATEMENT":
			if len(c.Stmts) > 0 {
				inner = c.Stmts[0]
			}
		case "ANALYZE":
			analyze = true
			opts = append(opts, "ANALYZE")
		case "":
		default:
			opts = append(opts, c.Phrase)
		}
	}
	if len(opts) == 0 {
		r.fail(ErrAmbiguousResult, "my.Explain requires ExplainAnalyze or ExplainFormat")
		return
	}
	if inner == nil || !isQueryOrWriteForm(inner.Form) {
		r.fail(ErrShape, "my.Explain accepts queries and write statements only")
		return
	}
	r.w("EXPLAIN ")
	r.w(strings.Join(opts, " "))
	r.wb(' ')
	prevWrites := r.writes
	r.writes = false
	r.renderStmt(inner)
	if !analyze {
		r.writes = prevWrites
	}
	r.restoreExplainPlan(s)
}

func (r *renderer) renderLiteExplain(s *ir.Stmt) {
	if r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "lite.ExplainQueryPlan is only supported on SQLite")
		return
	}
	r.w("EXPLAIN QUERY PLAN ")
	r.writes = false
	for _, c := range s.Clauses {
		if len(c.Stmts) > 0 {
			inner := c.Stmts[0]
			if !isQueryOrWriteForm(inner.Form) {
				r.fail(ErrShape, "lite.ExplainQueryPlan accepts queries and write statements only")
				return
			}
			r.renderStmt(inner)
			r.writes = false
		}
	}
	r.restoreExplainPlan(s)
}

func isQueryOrWriteForm(f ir.FormID) bool {
	switch f {
	case "SELECT", "UNION", "UNION ALL", "INTERSECT", "INTERSECT ALL", "EXCEPT", "EXCEPT ALL",
		"INSERT", "UPDATE", "DELETE", "MERGE":
		return true
	}
	return false
}

func (r *renderer) renderCopyFrom(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "pg.CopyFrom is only supported on PostgreSQL")
		return
	}
	r.w("COPY ")
	if cc, ok := firstClause(s, "COPY"); ok && len(cc.Rels) > 0 {
		r.recordTarget(cc.Rels[0])
		r.writeRelQualName(cc.Rels[0])
		if len(cc.Nodes) > 0 {
			if rs, ok := cc.Nodes[0].Val().(*ir.RowSet); ok && rs != nil && !rs.Once {
				for sets, err := range rs.Rows {
					if err == nil && len(sets) > 0 {
						r.w(" (")
						for i, a := range sets {
							if i > 0 {
								r.w(", ")
							}
							r.writeIdent(a.Col.Name())
						}
						r.wb(')')
					}
					break
				}
			}
		}
	}
	r.w(" FROM STDIN")
}

func (r *renderer) renderRefreshMatView(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "REFRESH MATERIALIZED VIEW is only supported on PostgreSQL")
		return
	}
	r.w("REFRESH MATERIALIZED VIEW ")
	if hasClause(s, "CONCURRENTLY") {
		r.checkPhrase(form, "CONCURRENTLY")
		r.w("CONCURRENTLY ")
	}
	if vc, ok := firstClause(s, "MATERIALIZED VIEW"); ok {
		if len(vc.Objs) > 0 && vc.Objs[0].Owner != nil {
			r.recordTarget(vc.Objs[0].Owner)
			r.writeRelQualName(vc.Objs[0].Owner)
		} else if len(vc.Rels) > 0 && vc.Rels[0] != nil {
			r.recordTarget(vc.Rels[0])
			r.writeRelQualName(vc.Rels[0])
		}
	}
	if hasClause(s, "WITH NO DATA") {
		r.w(" WITH NO DATA")
	}
}

func (r *renderer) renderCreateVirtualTable(s *ir.Stmt) {
	if r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "CREATE VIRTUAL TABLE is only supported on SQLite")
		return
	}
	r.w("CREATE VIRTUAL TABLE ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	vc, ok := firstClause(s, "VIRTUAL TABLE")
	if !ok || len(vc.Rels) == 0 || vc.Rels[0] == nil {
		r.fail(ErrDefinition, "CREATE VIRTUAL TABLE missing virtual table")
		return
	}
	rel := vc.Rels[0]
	r.recordTarget(rel)
	r.writeRelQualName(rel)
	tbl := rel.Table()
	if tbl == nil {
		return
	}
	for _, opt := range tbl.Options {
		if opt.Phrase != "USING" || len(opt.Nodes) == 0 {
			continue
		}
		r.w(" USING ")
		r.renderNode(opt.Nodes[0])
		r.w(" (")
		wrote := 0
		for _, col := range tbl.Columns {
			if wrote > 0 {
				r.w(", ")
			}
			r.writeIdent(col.Name)
			wrote++
		}
		for _, arg := range opt.Nodes[1:] {
			if wrote > 0 {
				r.w(", ")
			}
			r.inLitCtx = true
			r.renderNode(arg)
			r.inLitCtx = false
			wrote++
		}
		r.wb(')')
		return
	}
}

func (r *renderer) renderFTSCommand(s *ir.Stmt) {
	if r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "lite.FTSCommand is only supported on SQLite")
		return
	}
	into, ok := firstClause(s, "INTO")
	if !ok || len(into.Rels) == 0 || len(into.Nodes) == 0 {
		r.fail(ErrShape, "FTS command missing table or command")
		return
	}
	rel := into.Rels[0]
	r.recordTarget(rel)
	r.w("INSERT INTO ")
	r.writeRelQualName(rel)
	r.w(" (")
	r.writeIdent(rel.ID.Name)
	r.w(") VALUES (")
	r.inLitCtx = true
	r.renderNode(into.Nodes[0])
	r.inLitCtx = false
	r.wb(')')
}

func (r *renderer) renderMySQLShow(s *ir.Stmt, fid string) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "%s is only supported on MySQL", fid)
		return
	}
	r.w(fid)
	r.wb(' ')
	if len(s.Clauses) > 0 && len(s.Clauses[0].Rels) > 0 {
		r.writeRelQualName(s.Clauses[0].Rels[0])
	}
}

func (r *renderer) renderMySQLMaint(s *ir.Stmt, fid string) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "%s is only supported on MySQL", fid)
		return
	}
	r.w(fid)
	r.wb(' ')
	if len(s.Clauses) > 0 && len(s.Clauses[0].Rels) > 0 {
		r.recordTarget(s.Clauses[0].Rels[0])
		r.writeRelQualName(s.Clauses[0].Rels[0])
	}
}

func (r *renderer) renderPragma(s *ir.Stmt) {
	if r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "PRAGMA is only supported on SQLite")
		return
	}
	r.w("PRAGMA ")
	if len(s.Clauses) > 0 && len(s.Clauses[0].Nodes) > 0 {
		r.renderNode(s.Clauses[0].Nodes[0])
		if len(s.Clauses[0].Nodes) > 1 {
			r.w(" = ")
			r.renderSettingLiteral(s.Clauses[0].Nodes[1])
		}
	}
}

// renderSettingLiteral writes a literal value for PRAGMA / SET clauses whose SQL grammar
// expects a bare signed-number (e.g. -2000) rather than a parenthesized expression (-2000).
func (r *renderer) renderSettingLiteral(n *ir.Node) {
	if n != nil && (n.Op() == ir.OpLiteral || n.Op() == ir.OpParam) {
		switch x := n.Val().(type) {
		case int:
			r.w(strconv.FormatInt(int64(x), 10))
			return
		case int8:
			r.w(strconv.FormatInt(int64(x), 10))
			return
		case int16:
			r.w(strconv.FormatInt(int64(x), 10))
			return
		case int32:
			r.w(strconv.FormatInt(int64(x), 10))
			return
		case int64:
			r.w(strconv.FormatInt(x, 10))
			return
		case float32:
			if f := float64(x); !math.IsNaN(f) && !math.IsInf(f, 0) {
				r.w(strconv.FormatFloat(f, 'g', -1, 32))
				return
			}
		case float64:
			if !math.IsNaN(x) && !math.IsInf(x, 0) {
				r.w(strconv.FormatFloat(x, 'g', -1, 64))
				return
			}
		}
	}
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderNode(n)
	r.inLitCtx = prevLit
}

func (r *renderer) renderMaintenance(s *ir.Stmt, fid string) {
	switch fid {
	case "VACUUM":
		r.places &= ir.InPool | ir.InConn
		r.w("VACUUM")
		if r.db == ir.PostgreSQL {
			var opts []string
			for _, c := range s.Clauses {
				switch c.Phrase {
				case "FULL", "FREEZE", "ANALYZE":
					if !slices.Contains(opts, c.Phrase) {
						opts = append(opts, c.Phrase)
					}
				}
			}
			if len(opts) > 0 {
				r.w(" (")
				r.w(strings.Join(opts, ", "))
				r.wb(')')
			}
			firstRel := true
			for _, c := range s.Clauses {
				for _, rel := range c.Rels {
					if firstRel {
						r.wb(' ')
						firstRel = false
					} else {
						r.w(", ")
					}
					r.writeRelQualName(rel)
				}
			}
			return
		}
		for _, c := range s.Clauses {
			for _, n := range c.Nodes {
				r.wb(' ')
				r.renderNode(n)
			}
		}
	case "VACUUM INTO":
		r.places &= ir.InPool | ir.InConn
		r.w("VACUUM INTO")
		for _, c := range s.Clauses {
			for _, n := range c.Nodes {
				r.wb(' ')
				r.inLitCtx = true
				r.renderNode(n)
				r.inLitCtx = false
			}
		}
	case "ANALYZE":
		r.w("ANALYZE")
		firstRel := true
		for _, c := range s.Clauses {
			for _, rel := range c.Rels {
				if firstRel {
					r.wb(' ')
					firstRel = false
				} else {
					r.w(", ")
				}
				r.writeRelQualName(rel)
			}
		}
	case "REINDEX TABLE":
		r.w("REINDEX TABLE")
		if hasClause(s, "CONCURRENTLY") {
			r.places &= ir.InPool | ir.InConn
			r.w(" CONCURRENTLY")
		}
		for _, c := range s.Clauses {
			for _, rel := range c.Rels {
				r.wb(' ')
				r.writeRelQualName(rel)
			}
		}
	case "CHECKPOINT":
		r.w("CHECKPOINT")
	default:
		r.w(fid)
	}
}

func (r *renderer) renderSetSession(s *ir.Stmt, local bool) {
	phrase := "SET SESSION"
	if local {
		phrase = "SET LOCAL"
		if r.db != ir.PostgreSQL {
			r.fail(ErrUnsupportedByDialect, "SET LOCAL is only supported on PostgreSQL")
			return
		}
		r.places &= ir.InTx | ir.InConnTx
	} else {
		r.places &= ir.InConn | ir.InConnTx
	}
	sc, ok := firstClause(s, phrase)
	if !ok || len(sc.Nodes) < 2 {
		r.fail(ErrDefinition, "%s requires a parameter name and value", phrase)
		return
	}
	name := ""
	if parts, ok := sc.Nodes[0].Val().([]string); ok && len(parts) > 0 {
		name = parts[0]
	} else {
		name = sc.Nodes[0].Name()
	}
	lower := strings.ToLower(name)
	if r.db == ir.MySQL && (lower == "autocommit" || lower == "completion_type") {
		r.fail(ErrWrongPlace, "SET SESSION %s is forbidden because it starts or commits transactions invisibly", name)
		return
	}
	// Values follow optional "TO" keyword node (pg.SetLocal/SetSession).
	vals := sc.Nodes[1:]
	if vals[0] != nil && vals[0].Op() == ir.OpKeyword && vals[0].Name() == "TO" {
		vals = vals[1:]
	}
	if len(vals) == 0 {
		r.fail(ErrDefinition, "%s %q requires at least one value", phrase, name)
		return
	}
	// H-9 / D5-7: block commas in the exact 5 PostgreSQL multi-value string GUCs.
	if r.db == ir.PostgreSQL && forms.PGMultiValueGUCs[lower] {
		for _, v := range vals {
			if vs, ok := v.Val().(string); ok && strings.Contains(vs, ",") {
				r.fail(ErrLiteral, "setting %q splits values on commas; pass separate arguments", lower)
				return
			}
		}
	}
	r.w(phrase)
	r.wb(' ')
	r.writeIdent(name)
	if r.db == ir.PostgreSQL {
		r.w(" TO ")
	} else {
		r.w(" = ")
	}
	for i, v := range vals {
		if i > 0 {
			r.w(", ")
		}
		r.renderSettingLiteral(v)
	}
}

var pgLockModes = map[string]string{
	"ACCESS SHARE":           "ACCESS SHARE",
	"ROW SHARE":              "ROW SHARE",
	"ROW EXCLUSIVE":          "ROW EXCLUSIVE",
	"SHARE UPDATE EXCLUSIVE": "SHARE UPDATE EXCLUSIVE",
	"SHARE":                  "SHARE",
	"SHARE ROW EXCLUSIVE":    "SHARE ROW EXCLUSIVE",
	"EXCLUSIVE":              "EXCLUSIVE",
	"ACCESS EXCLUSIVE":       "ACCESS EXCLUSIVE",
}

func nodeIdentName(n *ir.Node) string {
	if n == nil {
		return ""
	}
	if parts, ok := n.Val().([]string); ok && len(parts) > 0 {
		return strings.Join(parts, ".")
	}
	return n.Name()
}

func (r *renderer) renderSetTransaction(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "SET TRANSACTION is only supported on PostgreSQL")
		return
	}
	r.places &= ir.InTx | ir.InConnTx
	r.w("SET TRANSACTION")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	defer func() { r.inLitCtx = prevLit }()
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "SET TRANSACTION SNAPSHOT", "SNAPSHOT":
			if len(c.Nodes) != 1 || c.Nodes[0] == nil {
				r.fail(ErrDefinition, "SET TRANSACTION SNAPSHOT requires a snapshot id")
				return
			}
			r.w(" SNAPSHOT ")
			r.renderNode(c.Nodes[0])
		case "SET TRANSACTION", "":
			for _, n := range c.Nodes {
				r.wb(' ')
				r.renderNode(n)
			}
		default:
			r.wb(' ')
			r.w(c.Phrase)
			for _, n := range c.Nodes {
				r.wb(' ')
				r.renderNode(n)
			}
		}
	}
}

func (r *renderer) renderSetConstraints(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "SET CONSTRAINTS is only supported on PostgreSQL")
		return
	}
	r.places &= ir.InTx | ir.InConnTx
	sc, ok := firstClause(s, "SET CONSTRAINTS")
	if !ok {
		r.fail(ErrDefinition, "SET CONSTRAINTS missing constraints clause")
		return
	}
	when := ""
	for _, c := range s.Clauses {
		if c.Phrase == "DEFERRED" || c.Phrase == "IMMEDIATE" {
			when = c.Phrase
			break
		}
	}
	if when == "" {
		r.fail(ErrDefinition, "SET CONSTRAINTS requires DEFERRED or IMMEDIATE")
		return
	}
	r.w("SET CONSTRAINTS ")
	if len(sc.Objs) == 0 {
		r.w("ALL")
	} else {
		for i, o := range sc.Objs {
			if o == nil || o.Name == "" {
				r.fail(ErrDefinition, "SET CONSTRAINTS contains nil or unnamed constraint")
				return
			}
			if i > 0 {
				r.w(", ")
			}
			if o.Owner != nil {
				if schema, _ := r.effectiveSchema(o.Owner); schema != "" {
					r.writeIdent(schema)
					r.wb('.')
				}
			}
			r.writeIdent(o.Name)
		}
	}
	r.wb(' ')
	r.w(when)
}

func (r *renderer) renderLockTable(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "LOCK TABLE is only supported on PostgreSQL")
		return
	}
	r.places &= ir.InTx | ir.InConnTx
	tc, ok := firstClause(s, "TABLE")
	if !ok || len(tc.Rels) == 0 {
		r.fail(ErrDefinition, "LOCK TABLE requires at least one table")
		return
	}
	inClause, ok := firstClause(s, "IN")
	if !ok || len(inClause.Nodes) == 0 || inClause.Nodes[0] == nil {
		r.fail(ErrDefinition, "LOCK TABLE missing lock mode")
		return
	}
	rawMode := inClause.Nodes[0].Name()
	norm := strings.ToUpper(strings.Join(strings.Fields(rawMode), " "))
	mode, ok := pgLockModes[norm]
	if !ok {
		r.fail(ErrDefinition, "LOCK TABLE invalid lock mode %q", rawMode)
		return
	}
	r.w("LOCK TABLE ")
	for i, rel := range tc.Rels {
		if rel == nil {
			r.fail(ErrDefinition, "LOCK TABLE contains nil table")
			return
		}
		if i > 0 {
			r.w(", ")
		}
		r.recordTarget(rel)
		r.writeRelQualName(rel)
	}
	r.w(" IN ")
	r.w(mode)
	r.w(" MODE")
	if hasClause(s, "NOWAIT") {
		r.w(" NOWAIT")
	}
}

func (r *renderer) renderNotify(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "NOTIFY is only supported on PostgreSQL")
		return
	}
	c, ok := firstClause(s, "NOTIFY")
	if !ok || len(c.Nodes) == 0 {
		r.fail(ErrDefinition, "NOTIFY requires a channel name")
		return
	}
	ch := nodeIdentName(c.Nodes[0])
	if ch == "" {
		r.fail(ErrDefinition, "NOTIFY channel name must not be empty")
		return
	}
	r.w("NOTIFY ")
	r.writeIdent(ch)
	if len(c.Nodes) > 1 && c.Nodes[1] != nil {
		r.w(", ")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(c.Nodes[1])
		r.inLitCtx = prevLit
	}
}

func (r *renderer) renderListenUnlisten(s *ir.Stmt, fid string) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "%s is only supported on PostgreSQL", fid)
		return
	}
	r.places &= ir.InConn | ir.InConnTx
	c, ok := firstClause(s, fid)
	if !ok || len(c.Nodes) == 0 {
		r.fail(ErrDefinition, "%s requires a channel name", fid)
		return
	}
	ch := nodeIdentName(c.Nodes[0])
	if ch == "" {
		r.fail(ErrDefinition, "%s channel name must not be empty", fid)
		return
	}
	r.w(fid)
	r.wb(' ')
	if fid == "UNLISTEN" && ch == "*" {
		r.wb('*')
		return
	}
	r.writeIdent(ch)
}

func (r *renderer) renderReset(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "RESET is only supported on PostgreSQL")
		return
	}
	r.places &= ir.InConn | ir.InConnTx
	c, ok := firstClause(s, "RESET")
	if !ok || len(c.Nodes) == 0 {
		r.fail(ErrDefinition, "RESET requires a parameter name")
		return
	}
	name := nodeIdentName(c.Nodes[0])
	if name == "" {
		r.fail(ErrDefinition, "RESET parameter name must not be empty")
		return
	}
	if strings.EqualFold(name, "ALL") {
		r.w("RESET ALL")
		return
	}
	r.w("RESET ")
	r.writeIdent(name)
}

func (r *renderer) renderKill(s *ir.Stmt) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "KILL is only supported on MySQL")
		return
	}
	r.w("KILL")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	defer func() { r.inLitCtx = prevLit }()
	for _, c := range s.Clauses {
		if c.Phrase != "" && c.Phrase != "KILL" {
			r.wb(' ')
			r.w(c.Phrase)
		}
		for _, n := range c.Nodes {
			r.wb(' ')
			r.renderNode(n)
		}
	}
}

func (r *renderer) writeQualIdent(raw string) {
	parts := strings.Split(raw, ".")
	for i, p := range parts {
		if i > 0 {
			r.wb('.')
		}
		r.writeIdent(strings.TrimSpace(p))
	}
}

func (r *renderer) writeRoleNode(n *ir.Node) {
	if n == nil {
		return
	}
	if parts, ok := n.Val().([]string); ok && len(parts) > 0 {
		if len(parts) == 2 && r.db == ir.MySQL {
			r.writeIdent(parts[0])
			r.wb('@')
			r.writeIdent(parts[1])
			return
		}
		if len(parts) == 1 {
			if r.db == ir.MySQL {
				if idx := strings.IndexByte(parts[0], 0); idx >= 0 {
					r.writeIdent(parts[0][:idx])
					r.wb('@')
					r.writeIdent(parts[0][idx+1:])
					return
				}
			}
			if strings.EqualFold(parts[0], "PUBLIC") {
				if r.db == ir.MySQL {
					r.fail(ErrUnsupportedByDialect, "PUBLIC role is not supported on MySQL")
					return
				}
				r.w("PUBLIC")
				return
			}
			r.writeIdent(parts[0])
			return
		}
	}
	r.renderNode(n)
}

func (r *renderer) writePGPartitionBounds(clauses []ir.Clause) bool {
	wrote := false
	for i := 0; i < len(clauses); i++ {
		c := clauses[i]
		switch c.Phrase {
		case "FOR VALUES FROM":
			r.w(" FOR VALUES FROM (")
			r.renderBareNodes(c.Nodes)
			r.wb(')')
			if i+1 < len(clauses) && clauses[i+1].Phrase == "TO" {
				i++
				r.w(" TO (")
				r.renderBareNodes(clauses[i].Nodes)
				r.wb(')')
			} else {
				r.fail(ErrShape, "FOR VALUES FROM requires To(...)")
				return false
			}
			wrote = true
		case "FOR VALUES IN":
			r.w(" FOR VALUES IN (")
			r.renderBareNodes(c.Nodes)
			r.wb(')')
			wrote = true
		case "FOR VALUES WITH":
			if len(c.Nodes) < 2 {
				r.fail(ErrShape, "FOR VALUES WITH requires modulus and remainder")
				return false
			}
			r.w(" FOR VALUES WITH (MODULUS ")
			prevLit := r.inLitCtx
			r.inLitCtx = true
			r.renderNode(c.Nodes[0])
			r.w(", REMAINDER ")
			r.renderNode(c.Nodes[1])
			r.inLitCtx = prevLit
			r.wb(')')
			wrote = true
		case "DEFAULT":
			r.w(" DEFAULT")
			wrote = true
		}
	}
	return wrote
}

func (r *renderer) renderCreatePartition(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "pg.CreatePartition is only supported on PostgreSQL")
		return
	}
	tc, okT := firstClause(s, "TABLE")
	pc, okP := firstClause(s, "PARTITION OF")
	if !okT || len(tc.Nodes) == 0 || !okP || len(pc.Rels) == 0 || pc.Rels[0] == nil {
		r.fail(ErrDefinition, "pg.CreatePartition missing partition name or parent table")
		return
	}
	r.recordTarget(pc.Rels[0])
	r.w("CREATE TABLE ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	r.writeQualIdent(identNodeName(tc.Nodes[0]))
	r.w(" PARTITION OF ")
	r.writeRelQualName(pc.Rels[0])
	if !r.writePGPartitionBounds(s.Clauses) && r.err == nil {
		r.fail(ErrShape, "pg.CreatePartition requires partition bounds (ForValuesFrom/To, ForValuesIn, ForValuesWith, or Default)")
	}
}

func (r *renderer) renderAttachPartition(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "pg.AttachPartition is only supported on PostgreSQL")
		return
	}
	ac, okA := firstClause(s, "ALTER TABLE")
	pc, okP := firstClause(s, "ATTACH PARTITION")
	if !okA || len(ac.Rels) == 0 || ac.Rels[0] == nil || !okP || len(pc.Rels) == 0 || pc.Rels[0] == nil {
		r.fail(ErrDefinition, "pg.AttachPartition missing parent or child table")
		return
	}
	r.recordTarget(ac.Rels[0])
	r.w("ALTER TABLE ")
	r.writeRelQualName(ac.Rels[0])
	r.w(" ATTACH PARTITION ")
	r.writeRelQualName(pc.Rels[0])
	if !r.writePGPartitionBounds(s.Clauses) && r.err == nil {
		r.fail(ErrShape, "pg.AttachPartition requires partition bounds (ForValuesFrom/To, ForValuesIn, ForValuesWith, or Default)")
	}
}

func (r *renderer) renderDetachPartition(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "pg.DetachPartition is only supported on PostgreSQL")
		return
	}
	ac, okA := firstClause(s, "ALTER TABLE")
	dc, okD := firstClause(s, "DETACH PARTITION")
	if !okA || len(ac.Rels) == 0 || ac.Rels[0] == nil || !okD || len(dc.Nodes) == 0 {
		r.fail(ErrDefinition, "pg.DetachPartition missing parent table or partition name")
		return
	}
	r.recordTarget(ac.Rels[0])
	r.w("ALTER TABLE ")
	r.writeRelQualName(ac.Rels[0])
	r.w(" DETACH PARTITION ")
	r.writeQualIdent(identNodeName(dc.Nodes[0]))
	if hasClause(s, "CONCURRENTLY") {
		r.checkPhrase(form, "CONCURRENTLY")
		r.w(" CONCURRENTLY")
	}
}

func (r *renderer) renderCreateSequence(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE SEQUENCE is only supported on PostgreSQL")
		return
	}
	sc, ok := firstClause(s, "SEQUENCE")
	if !ok || len(sc.Objs) == 0 || sc.Objs[0] == nil || sc.Objs[0].Name == "" {
		r.fail(ErrDefinition, "CREATE SEQUENCE missing sequence")
		return
	}
	r.w("CREATE SEQUENCE ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	r.writeQualIdent(sc.Objs[0].Name)
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "SEQUENCE", "IF NOT EXISTS":
			continue
		case "START WITH", "INCREMENT BY":
			if len(c.Nodes) > 0 {
				r.wb(' ')
				r.w(c.Phrase)
				r.wb(' ')
				prevLit := r.inLitCtx
				r.inLitCtx = true
				r.renderNode(c.Nodes[0])
				r.inLitCtx = prevLit
			}
		case "OWNED BY":
			if len(c.Nodes) > 0 && c.Nodes[0] != nil {
				r.w(" OWNED BY ")
				col := c.Nodes[0]
				if col.Rel() != nil {
					r.writeRelQualName(col.Rel())
					r.wb('.')
				}
				r.writeIdent(col.Name())
			}
		default:
			r.writeTableOrDDLOption(c, true)
		}
	}
}

func (r *renderer) renderDropSequence(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "DROP SEQUENCE is only supported on PostgreSQL")
		return
	}
	sc, ok := firstClause(s, "SEQUENCE")
	if !ok || len(sc.Objs) == 0 || sc.Objs[0] == nil || sc.Objs[0].Name == "" {
		r.fail(ErrDefinition, "DROP SEQUENCE missing sequence")
		return
	}
	r.w("DROP SEQUENCE ")
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeQualIdent(sc.Objs[0].Name)
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderCreateType(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE TYPE is only supported on PostgreSQL")
		return
	}
	if hasClause(s, "IF NOT EXISTS") {
		r.fail(ErrUnsupportedByDialect, "CREATE TYPE has no IF NOT EXISTS on PostgreSQL")
		return
	}
	tc, okT := firstClause(s, "TYPE")
	ec, okE := firstClause(s, "AS ENUM")
	if !okT || len(tc.Nodes) == 0 || identNodeName(tc.Nodes[0]) == "" {
		r.fail(ErrDefinition, "CREATE TYPE missing PostgreSQL type name")
		return
	}
	r.w("CREATE TYPE ")
	r.writeQualIdent(identNodeName(tc.Nodes[0]))
	if okE {
		r.w(" AS ENUM (")
		r.renderBareNodes(ec.Nodes)
		r.wb(')')
	}
}

func (r *renderer) renderDropType(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "DROP TYPE is only supported on PostgreSQL")
		return
	}
	tc, ok := firstClause(s, "TYPE")
	if !ok || len(tc.Nodes) == 0 || identNodeName(tc.Nodes[0]) == "" {
		r.fail(ErrDefinition, "DROP TYPE missing PostgreSQL type name")
		return
	}
	r.w("DROP TYPE ")
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeQualIdent(identNodeName(tc.Nodes[0]))
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderAlterType(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "ALTER TYPE is only supported on PostgreSQL")
		return
	}
	tc, ok := firstClause(s, "TYPE")
	if !ok || len(tc.Nodes) == 0 || identNodeName(tc.Nodes[0]) == "" {
		r.fail(ErrDefinition, "ALTER TYPE missing PostgreSQL type name")
		return
	}
	r.w("ALTER TYPE ")
	r.writeQualIdent(identNodeName(tc.Nodes[0]))
	if av, ok := firstClause(s, "ADD VALUE"); ok && len(av.Nodes) > 0 {
		r.w(" ADD VALUE ")
		if hasClause(s, "IF NOT EXISTS") {
			r.w("IF NOT EXISTS ")
		}
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(av.Nodes[0])
		if bc, ok := firstClause(s, "BEFORE"); ok && len(bc.Nodes) > 0 {
			r.w(" BEFORE ")
			r.renderNode(bc.Nodes[0])
		} else if ac, ok := firstClause(s, "AFTER"); ok && len(ac.Nodes) > 0 {
			r.w(" AFTER ")
			r.renderNode(ac.Nodes[0])
		}
		r.inLitCtx = prevLit
		return
	}
	if rv, ok := firstClause(s, "RENAME VALUE"); ok && len(rv.Nodes) >= 3 {
		r.w(" RENAME VALUE ")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(rv.Nodes[0])
		r.w(" TO ")
		r.renderNode(rv.Nodes[2])
		r.inLitCtx = prevLit
		return
	}
	r.fail(ErrShape, "ALTER TYPE requires AddValue or RenameValue")
}

func (r *renderer) renderCreateDomain(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE DOMAIN is only supported on PostgreSQL")
		return
	}
	dc, okD := firstClause(s, "DOMAIN")
	ac, okA := firstClause(s, "AS")
	if !okD || len(dc.Nodes) == 0 || identNodeName(dc.Nodes[0]) == "" || !okA || len(ac.Nodes) == 0 {
		r.fail(ErrDefinition, "CREATE DOMAIN missing domain name or base type")
		return
	}
	r.w("CREATE DOMAIN ")
	r.writeQualIdent(identNodeName(dc.Nodes[0]))
	r.w(" AS ")
	r.w(identNodeName(ac.Nodes[0]))
	if cc, ok := firstClause(s, "CHECK"); ok && len(cc.Nodes) > 0 {
		r.w(" CHECK (")
		prevLit := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(cc.Nodes[0])
		r.inLitCtx = prevLit
		r.wb(')')
	}
}

func (r *renderer) renderDropDomain(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "DROP DOMAIN is only supported on PostgreSQL")
		return
	}
	dc, ok := firstClause(s, "DOMAIN")
	if !ok || len(dc.Nodes) == 0 || identNodeName(dc.Nodes[0]) == "" {
		r.fail(ErrDefinition, "DROP DOMAIN missing domain name")
		return
	}
	r.w("DROP DOMAIN ")
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeQualIdent(identNodeName(dc.Nodes[0]))
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderCreateExtension(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE EXTENSION is only supported on PostgreSQL")
		return
	}
	ec, ok := firstClause(s, "EXTENSION")
	if !ok || len(ec.Nodes) == 0 {
		r.fail(ErrDefinition, "CREATE EXTENSION missing extension name")
		return
	}
	r.w("CREATE EXTENSION ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	r.renderNode(ec.Nodes[0])
	for _, c := range s.Clauses {
		if c.Phrase == "EXTENSION" || c.Phrase == "IF NOT EXISTS" {
			continue
		}
		r.writeTableOrDDLOption(c, true)
	}
}

func (r *renderer) renderDropExtension(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "DROP EXTENSION is only supported on PostgreSQL")
		return
	}
	ec, ok := firstClause(s, "EXTENSION")
	if !ok || len(ec.Nodes) == 0 {
		r.fail(ErrDefinition, "DROP EXTENSION missing extension name")
		return
	}
	r.w("DROP EXTENSION ")
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.renderNode(ec.Nodes[0])
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderCreatePublication(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE PUBLICATION is only supported on PostgreSQL")
		return
	}
	pc, ok := firstClause(s, "PUBLICATION")
	if !ok || len(pc.Nodes) == 0 {
		r.fail(ErrDefinition, "CREATE PUBLICATION missing publication name")
		return
	}
	r.w("CREATE PUBLICATION ")
	r.renderNode(pc.Nodes[0])
	if ft, ok := firstClause(s, "FOR TABLE"); ok {
		if len(ft.Rels) == 0 {
			r.w(" FOR ALL TABLES")
		} else {
			r.w(" FOR TABLE ")
			for i, rel := range ft.Rels {
				if i > 0 {
					r.w(", ")
				}
				r.writeRelQualName(rel)
			}
		}
	}
}

func (r *renderer) renderDropPublication(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "DROP PUBLICATION is only supported on PostgreSQL")
		return
	}
	pc, ok := firstClause(s, "PUBLICATION")
	if !ok || len(pc.Nodes) == 0 {
		r.fail(ErrDefinition, "DROP PUBLICATION missing publication name")
		return
	}
	r.w("DROP PUBLICATION ")
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.renderNode(pc.Nodes[0])
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderCreatePolicy(s *ir.Stmt) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "CREATE POLICY is only supported on PostgreSQL")
		return
	}
	if hasClause(s, "IF NOT EXISTS") || hasClause(s, "OR REPLACE") {
		r.fail(ErrUnsupportedByDialect, "CREATE POLICY supports neither IF NOT EXISTS nor OR REPLACE on PostgreSQL")
		return
	}
	pc, ok := firstClause(s, "POLICY")
	if !ok || len(pc.Objs) == 0 || pc.Objs[0] == nil || pc.Objs[0].Owner == nil {
		r.fail(ErrDefinition, "CREATE POLICY missing bound policy handle")
		return
	}
	obj := pc.Objs[0]
	def := obj.Definition(r.db)
	if def == nil {
		r.fail(ErrDefinition, "policy %q has no definition", obj.Name)
		return
	}
	r.recordTarget(obj.Owner)
	r.w("CREATE POLICY ")
	r.writeIdent(obj.Name)
	r.w(" ON ")
	r.writeRelQualName(obj.Owner)

	restrictive := false
	forCmd := ""
	var toRoles []*ir.Node
	var usingNode *ir.Node
	var checkNode *ir.Node
	for _, cl := range def.Clauses {
		switch cl.Phrase {
		case "AS RESTRICTIVE":
			restrictive = true
		case "FOR":
			if len(cl.Nodes) > 0 {
				forCmd = strings.ToUpper(identNodeName(cl.Nodes[0]))
			}
		case "TO":
			toRoles = append(toRoles, cl.Nodes...)
		case "USING":
			if len(cl.Nodes) > 0 {
				usingNode = cl.Nodes[0]
			}
		case "WITH CHECK":
			if len(cl.Nodes) > 0 {
				checkNode = cl.Nodes[0]
			}
		}
	}
	if restrictive {
		r.w(" AS RESTRICTIVE")
	}
	if forCmd != "" {
		r.w(" FOR ")
		r.w(forCmd)
	}
	if len(toRoles) > 0 {
		r.w(" TO ")
		for i, rn := range toRoles {
			if i > 0 {
				r.w(", ")
			}
			r.writeRoleNode(rn)
		}
	}
	prevBare, prevLit := r.bareCols, r.inLitCtx
	r.bareCols, r.inLitCtx = true, true
	if usingNode != nil {
		r.w(" USING (")
		r.renderNode(usingNode)
		r.wb(')')
	}
	if checkNode != nil {
		r.w(" WITH CHECK (")
		r.renderNode(checkNode)
		r.wb(')')
	}
	r.bareCols, r.inLitCtx = prevBare, prevLit
}

func (r *renderer) renderDropPolicy(s *ir.Stmt, form *ir.Form) {
	if r.db != ir.PostgreSQL {
		r.fail(ErrUnsupportedByDialect, "DROP POLICY is only supported on PostgreSQL")
		return
	}
	pc, ok := firstClause(s, "POLICY")
	if !ok || len(pc.Objs) == 0 || pc.Objs[0] == nil {
		r.fail(ErrDefinition, "DROP POLICY missing policy handle")
		return
	}
	obj := pc.Objs[0]
	if obj.Owner == nil {
		r.fail(ErrDefinition, "DROP POLICY %q requires an owner table (pass owner to deform.Gone)", obj.Name)
		return
	}
	r.recordTarget(obj.Owner)
	r.w("DROP POLICY ")
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeIdent(obj.Name)
	r.w(" ON ")
	r.writeRelQualName(obj.Owner)
	if hasClause(s, "CASCADE") {
		r.checkPhrase(form, "CASCADE")
		r.w(" CASCADE")
	}
}

func (r *renderer) renderRoleStmt(s *ir.Stmt, fid string) {
	if r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "%s is not supported on SQLite", fid)
		return
	}
	rc, ok := firstClause(s, "ROLE")
	if !ok || len(rc.Nodes) == 0 {
		r.fail(ErrDefinition, "%s missing role name", fid)
		return
	}
	r.w(fid)
	r.wb(' ')
	if fid == "CREATE ROLE" && hasClause(s, "IF NOT EXISTS") {
		if r.db != ir.MySQL {
			r.fail(ErrUnsupportedByDialect, "CREATE ROLE IF NOT EXISTS is only supported on MySQL")
			return
		}
		r.w("IF NOT EXISTS ")
	}
	if fid == "DROP ROLE" && hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeRoleNode(rc.Nodes[0])
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "ROLE", "IF NOT EXISTS", "IF EXISTS":
			continue
		case "LOGIN", "NOLOGIN":
			r.wb(' ')
			r.w(c.Phrase)
		case "PASSWORD":
			if len(c.Nodes) > 0 {
				r.w(" PASSWORD ")
				prevLit := r.inLitCtx
				r.inLitCtx = true
				r.renderNode(c.Nodes[0])
				r.inLitCtx = prevLit
			}
		case "IN ROLE":
			if len(c.Nodes) > 0 {
				r.w(" IN ROLE ")
				for i, rn := range c.Nodes {
					if i > 0 {
						r.w(", ")
					}
					r.writeRoleNode(rn)
				}
			}
		default:
			r.writeTableOrDDLOption(c, true)
		}
	}
}

func (r *renderer) renderMySQLUserStmt(s *ir.Stmt, fid string) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "%s is only supported on MySQL", fid)
		return
	}
	uc, ok := firstClause(s, "USER")
	if !ok || len(uc.Nodes) == 0 {
		r.fail(ErrDefinition, "%s missing user account", fid)
		return
	}
	r.w(fid)
	r.wb(' ')
	if fid == "CREATE USER" && hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	if fid == "DROP USER" && hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	r.writeRoleNode(uc.Nodes[0])
	for _, c := range s.Clauses {
		switch c.Phrase {
		case "USER", "IF NOT EXISTS", "IF EXISTS":
			continue
		case "IDENTIFIED BY":
			if len(c.Nodes) > 0 {
				r.w(" IDENTIFIED BY ")
				prevLit := r.inLitCtx
				r.inLitCtx = true
				r.renderNode(c.Nodes[0])
				r.inLitCtx = prevLit
			}
		case "ACCOUNT LOCK", "ACCOUNT UNLOCK":
			r.wb(' ')
			r.w(c.Phrase)
		default:
			r.writeTableOrDDLOption(c, true)
		}
	}
}

func (r *renderer) renderAttachDatabase(s *ir.Stmt) {
	if r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "ATTACH DATABASE is only supported on SQLite")
		return
	}
	r.places &= ir.InConn | ir.InConnTx
	ac, ok := firstClause(s, "ATTACH DATABASE")
	if !ok || len(ac.Nodes) < 3 {
		r.fail(ErrShape, "lite.Attach missing path or schema")
		return
	}
	r.w("ATTACH DATABASE ")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderNode(ac.Nodes[0])
	r.inLitCtx = prevLit
	r.w(" AS ")
	r.renderNode(ac.Nodes[2])
}

func (r *renderer) renderDetachDatabase(s *ir.Stmt) {
	if r.db != ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "DETACH DATABASE is only supported on SQLite")
		return
	}
	r.places &= ir.InConn | ir.InConnTx
	dc, ok := firstClause(s, "DETACH DATABASE")
	if !ok || len(dc.Nodes) == 0 {
		r.fail(ErrShape, "lite.Detach missing schema")
		return
	}
	r.w("DETACH DATABASE ")
	r.renderNode(dc.Nodes[0])
}

func (r *renderer) renderMySQLAddPartition(s *ir.Stmt) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "my.AddPartition is only supported on MySQL")
		return
	}
	tc, okT := firstClause(s, "ALTER TABLE")
	pc, okP := firstClause(s, "ADD PARTITION")
	if !okT || len(tc.Rels) == 0 || tc.Rels[0] == nil {
		r.fail(ErrDefinition, "my.AddPartition missing target table")
		return
	}
	if !okP || len(pc.Nodes) == 0 {
		r.fail(ErrShape, "my.AddPartition requires LessThan(...) or In(...)")
		return
	}
	r.recordTarget(tc.Rels[0])
	r.w("ALTER TABLE ")
	r.writeRelQualName(tc.Rels[0])
	r.w(" ADD PARTITION (")
	for i, n := range pc.Nodes {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(n)
	}
	r.wb(')')
}

func (r *renderer) renderMySQLSimplePartition(s *ir.Stmt, fid string) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "%s is only supported on MySQL", fid)
		return
	}
	verb := strings.TrimPrefix(fid, "ALTER TABLE ")
	tc, okT := firstClause(s, "ALTER TABLE")
	vc, okV := firstClause(s, verb)
	if !okT || len(tc.Rels) == 0 || tc.Rels[0] == nil {
		r.fail(ErrDefinition, "%s missing target table", fid)
		return
	}
	if !okV || len(vc.Nodes) == 0 {
		r.fail(ErrShape, "%s requires at least one partition name", fid)
		return
	}
	r.recordTarget(tc.Rels[0])
	r.w("ALTER TABLE ")
	r.writeRelQualName(tc.Rels[0])
	r.wb(' ')
	r.w(verb)
	r.wb(' ')
	for i, n := range vc.Nodes {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(n)
	}
}

func (r *renderer) renderMySQLReorganizePartition(s *ir.Stmt) {
	if r.db != ir.MySQL {
		r.fail(ErrUnsupportedByDialect, "my.ReorganizePartition is only supported on MySQL")
		return
	}
	tc, okT := firstClause(s, "ALTER TABLE")
	rc, okR := firstClause(s, "REORGANIZE PARTITION")
	if !okT || len(tc.Rels) == 0 || tc.Rels[0] == nil {
		r.fail(ErrDefinition, "my.ReorganizePartition missing target table")
		return
	}
	if !okR || len(rc.Nodes) == 0 {
		r.fail(ErrShape, "my.ReorganizePartition requires at least one source partition name")
		return
	}
	var intoNodes []*ir.Node
	sawLessThan, sawValuesIn := false, false
	for _, c := range s.Clauses {
		if c.Phrase == "INTO" {
			for _, n := range c.Nodes {
				intoNodes = append(intoNodes, n)
				if n != nil && n.NumArgs() >= 2 && n.ArgAt(1) != nil {
					kw := n.ArgAt(1).Name()
					if kw == "VALUES LESS THAN" {
						sawLessThan = true
					} else if kw == "VALUES IN" {
						sawValuesIn = true
					}
				}
			}
		}
	}
	if len(intoNodes) == 0 {
		r.fail(ErrShape, "my.ReorganizePartition requires at least one target partition (LessThan or In)")
		return
	}
	if sawLessThan && sawValuesIn {
		r.fail(ErrShape, "my.ReorganizePartition cannot mix LessThan and In partitions")
		return
	}
	r.recordTarget(tc.Rels[0])
	r.w("ALTER TABLE ")
	r.writeRelQualName(tc.Rels[0])
	r.w(" REORGANIZE PARTITION ")
	for i, n := range rc.Nodes {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(n)
	}
	r.w(" INTO (")
	for i, n := range intoNodes {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(n)
	}
	r.wb(')')
}

func (r *renderer) renderGenericDDL(s *ir.Stmt, fid string) {
	r.w(fid)
	for _, c := range s.Clauses {
		r.writeRawOrSimpleClause(c)
	}
}

func (r *renderer) writeTableOrDDLOption(c ir.Clause, leadingSpace bool) {
	if c.DBs != 0 && c.DBs&r.db == 0 {
		return
	}
	switch c.Phrase {
	case "PARTITION BY":
		r.fail(ErrShape, "my.PartitionBy is only valid in AlterTable(t).Ext")
		return
	case "ENGINE", "DEFAULT CHARACTER SET", "DEFAULT COLLATE", "AUTO_INCREMENT", "ALGORITHM", "LOCK", "DEFINER":
		if leadingSpace {
			r.wb(' ')
		}
		r.w(c.Phrase)
		r.w(" = ")
		if len(c.Nodes) > 0 {
			if c.Phrase == "DEFINER" {
				r.writeRoleNode(c.Nodes[0])
				return
			}
			prevBare, prevLit := r.bareCols, r.inLitCtx
			r.bareCols, r.inLitCtx = true, true
			r.renderNode(c.Nodes[0])
			r.bareCols, r.inLitCtx = prevBare, prevLit
		}
		return
	case "PARTITION BY RANGE COLUMNS", "PARTITION BY LIST COLUMNS":
		if leadingSpace {
			r.wb(' ')
		}
		var cols []*ir.Node
		var parts []*ir.Node
		for _, n := range c.Nodes {
			if n != nil && n.Op() == ir.OpSyntax && n.Name() == "PARTITION" {
				parts = append(parts, n)
			} else {
				cols = append(cols, n)
			}
		}
		if len(cols) == 0 || len(parts) == 0 {
			r.fail(ErrShape, "%s requires partition columns and at least one partition", c.Phrase)
			return
		}
		r.w(c.Phrase)
		r.w(" (")
		r.renderBareNodes(cols)
		r.w(") (")
		for i, p := range parts {
			if i > 0 {
				r.w(", ")
			}
			r.renderNode(p)
		}
		r.wb(')')
		return
	case "PARTITION BY HASH":
		if r.db == ir.MySQL && len(c.Nodes) == 2 && c.DBs&ir.MySQL != 0 && c.DBs&ir.PostgreSQL == 0 {
			if nodeContainsParam(c.Nodes[0]) || nodeContainsParam(c.Nodes[1]) {
				r.fail(ErrArgsInDDL, "DDL PARTITION BY HASH cannot take bound parameters")
				return
			}
			if leadingSpace {
				r.wb(' ')
			}
			r.w("PARTITION BY HASH (")
			prevBare, prevLit := r.bareCols, r.inLitCtx
			r.bareCols, r.inLitCtx = true, true
			r.renderNode(c.Nodes[0])
			r.w(") PARTITIONS ")
			r.renderNode(c.Nodes[1])
			r.bareCols, r.inLitCtx = prevBare, prevLit
			return
		}
		if leadingSpace {
			r.wb(' ')
		}
		r.w(c.Phrase)
		r.w(" (")
		r.renderBareNodes(c.Nodes)
		r.wb(')')
		return
	case "PARTITION BY RANGE", "PARTITION BY LIST":
		if leadingSpace {
			r.wb(' ')
		}
		r.w(c.Phrase)
		r.w(" (")
		r.renderBareNodes(c.Nodes)
		r.wb(')')
		return
	}
	wroteHead := false
	if c.Phrase != "" {
		if leadingSpace {
			r.wb(' ')
		}
		r.w(c.Phrase)
		wroteHead = true
	}
	for _, obj := range c.Objs {
		if leadingSpace || wroteHead {
			r.wb(' ')
		}
		r.writeIdent(obj.Name)
		wroteHead = true
	}
	for _, rel := range c.Rels {
		if leadingSpace || wroteHead {
			r.wb(' ')
		}
		r.writeRelQualName(rel)
		wroteHead = true
	}
	for i, n := range c.Nodes {
		if i == 0 {
			if leadingSpace || wroteHead {
				r.wb(' ')
			}
		} else {
			r.w(", ")
		}
		prevBare, prevLit := r.bareCols, r.inLitCtx
		r.bareCols, r.inLitCtx = true, true
		r.renderNode(n)
		r.bareCols, r.inLitCtx = prevBare, prevLit
		wroteHead = true
	}
}

func (r *renderer) writeRawOrSimpleClause(c ir.Clause) {
	r.writeTableOrDDLOption(c, true)
}

// renderRawStmt renders a raw whole statement (deform.RawStmt / db.Raw), checking H-4 syntax and placement rules.
func (r *renderer) renderRawStmt(s *ir.Stmt) {
	if len(s.Clauses) == 0 {
		r.fail(ErrRawArgMismatch, "empty raw statement")
		return
	}
	c := s.Clauses[0]
	tpl := c.Phrase
	trailingComment := s.Attr != nil && s.Attr.Comment != ""
	if err := forms.ValidateRawStmtSyntax(r.db, tpl, trailingComment); err != nil {
		r.fail(ErrRawArgMismatch, "%v", err)
		return
	}
	rc := forms.ClassifyRaw(r.db, tpl)
	if rc.Kind == forms.RawXA || rc.Kind == forms.RawTxControl {
		r.fail(ErrWrongPlace, "%s", rc.RejectReason)
		return
	}
	r.writes = rc.Writes
	r.commits = rc.Commits
	places := rc.Places
	if s.Attr != nil && s.Attr.Place != 0 && rc.AllowInTxFlag {
		places |= s.Attr.Place
	}
	r.places &= places

	parts := forms.SplitRawPlaceholders(r.db, tpl)
	if len(parts)-1 != len(c.Nodes) {
		r.fail(ErrRawArgMismatch, "raw SQL has %d placeholders but got %d arguments", len(parts)-1, len(c.Nodes))
		return
	}
	prevLit := r.inLitCtx
	if !rc.BindParams {
		r.inLitCtx = true
	}
	for i, part := range parts {
		r.w(part)
		if i < len(c.Nodes) {
			r.renderRawArg(c.Nodes[i])
		}
	}
	r.inLitCtx = prevLit
}

// buildCreateAllStatements orders CREATE statements for CreateAll in dependency order (SD-M5, SD-M6, 22j).
func buildCreateAllStatements(c *Client, s *ir.Stmt) ([]Statement, error) {
	cc, ok := firstClause(s, "CREATE")
	if !ok || len(cc.Rels) == 0 {
		return nil, nil
	}
	ifNotExists := hasClause(s, "IF NOT EXISTS")
	seenNames := map[string]bool{}
	seenEnums := map[string]bool{}
	var enumStmts []Statement
	var tableRels []*ir.Rel
	var virtualRels []*ir.Rel
	var viewRels []*ir.Rel

	for _, rel := range cc.Rels {
		if rel == nil {
			return nil, &reason{text: "deform: CreateAll received an unbound relation", is: ErrDefinition}
		}
		key := rel.ID.Schema + "." + rel.ID.Name
		if seenNames[key] {
			return nil, &reason{text: fmt.Sprintf("deform: CreateAll lists relation %q more than once", rel.ID.Name), is: ErrDefinition}
		}
		seenNames[key] = true
		if rel.Table() == nil {
			return nil, &reason{text: fmt.Sprintf("deform: relation %q has no definition", rel.ID.Name), is: ErrDefinition}
		}
		switch rel.ID.Kind {
		case ir.RelView, ir.RelMaterializedView:
			viewRels = append(viewRels, rel)
		case ir.RelVirtualTable:
			virtualRels = append(virtualRels, rel)
		default:
			tableRels = append(tableRels, rel)
		}
	}

	// Topologically order tables by foreign-key dependencies; break cycles via OmitForeignKeys + AddConstraint.
	orderedTables, cyclicFKs := sortRelsByFK(tableRels, c.dialect.DB)

	var tableStmts []Statement
	var fkStmts []Statement
	var indexStmts []Statement
	var rlsStmts []Statement
	var triggerStmts []Statement
	var viewStmts []Statement

	collectTriggers := func(tbl *ir.Table) {
		for _, obj := range tbl.Objects {
			if obj == nil || obj.Kind != ir.ObjectTrigger {
				continue
			}
			def := obj.Definition(c.dialect.DB)
			if def == nil {
				continue
			}
			isTemp := false
			for _, cl := range def.Clauses {
				if cl.Phrase == "TEMP" {
					isTemp = true
					break
				}
			}
			if isTemp {
				continue
			}
			tr := c.CreateTrigger(Trigger{o: obj})
			if ifNotExists && c.dialect.DB != ir.PostgreSQL {
				tr = tr.IfNotExists()
			}
			triggerStmts = append(triggerStmts, tr)
		}
	}

	for _, rel := range orderedTables {
		tbl := rel.Table()
		// Enum types (PG)
		if c.dialect.DB == ir.PostgreSQL {
			for _, col := range tbl.Columns {
				if col.Type != nil && len(col.Type.Labels) > 0 && col.Type.Names[0] != "" {
					enumName := col.Type.Names[0]
					if !seenEnums[enumName] {
						seenEnums[enumName] = true
						enumStmts = append(enumStmts, c.rawEnumCreate(enumName, col.Type.Labels))
					}
				}
			}
		}
		ct := c.CreateTable(tableRef{rel})
		if ifNotExists {
			ct = ct.IfNotExists()
		}
		if cyclicFKs[rel] {
			ct = ct.OmitForeignKeys()
			for _, obj := range tbl.Objects {
				if obj != nil && obj.Kind == ir.ObjectForeignKey && obj.Definition(c.dialect.DB) != nil {
					fkStmts = append(fkStmts, c.AlterTable(tableRef{rel}).AddConstraint(ForeignKey{o: obj}))
				}
			}
		}
		tableStmts = append(tableStmts, ct)

		// Indexes (skip MySQL FULLTEXT/SPATIAL indexes already emitted inline inside CREATE TABLE).
		for _, obj := range tbl.Objects {
			if obj == nil || obj.Kind != ir.ObjectIndex {
				continue
			}
			def := obj.Definition(c.dialect.DB)
			if def == nil {
				continue
			}
			if c.dialect.DB == ir.MySQL && hasMySQLSpecialIndexKind(def) {
				continue
			}
			ci := c.CreateIndex(indexRef{obj})
			if ifNotExists && c.dialect.DB != ir.MySQL {
				ci = ci.IfNotExists()
			}
			indexStmts = append(indexStmts, ci)
		}

		// Triggers (non-temp)
		collectTriggers(tbl)

		// PostgreSQL RLS: ENABLE ROW LEVEL SECURITY, optional FORCE ROW LEVEL SECURITY, and CREATE POLICY.
		if c.dialect.DB == ir.PostgreSQL {
			var policies []*ir.Object
			seenPol := map[*ir.Object]bool{}
			for _, obj := range tbl.Objects {
				if obj != nil && obj.Kind == ir.ObjectPolicy && obj.Definition(ir.PostgreSQL) != nil && !seenPol[obj] {
					seenPol[obj] = true
					policies = append(policies, obj)
				}
			}
			hasForce := false
			for _, opt := range tbl.Options {
				if opt.Phrase == "FORCE ROW LEVEL SECURITY" {
					hasForce = true
				}
				if opt.Phrase == "POLICY" {
					for _, obj := range opt.Objs {
						if obj != nil && obj.Definition(ir.PostgreSQL) != nil && !seenPol[obj] {
							seenPol[obj] = true
							policies = append(policies, obj)
						}
					}
				}
			}
			if len(policies) > 0 || hasForce {
				rlsStmts = append(rlsStmts, c.AlterTable(tableRef{rel}).EnableRowLevelSecurity())
			}
			if hasForce {
				rlsStmts = append(rlsStmts, c.AlterTable(tableRef{rel}).ForceRowLevelSecurity())
			}
			for _, pol := range policies {
				rlsStmts = append(rlsStmts, &CreateStmt{c.ddl("CREATE POLICY", objClause("POLICY", pol))})
			}
		}
	}

	for _, rel := range virtualRels {
		vt := &CreateStmt{c.ddl("CREATE VIRTUAL TABLE", ir.Clause{Phrase: "VIRTUAL TABLE", DBs: ir.SQLite, Rels: []*ir.Rel{rel}})}
		if ifNotExists {
			vt = vt.IfNotExists()
		}
		tableStmts = append(tableStmts, vt)
	}

	for _, rel := range viewRels {
		tbl := rel.Table()
		if rel.ID.Kind == ir.RelMaterializedView {
			mv := &CreateStmt{c.ddl("CREATE MATERIALIZED VIEW", objClause("MATERIALIZED VIEW", &ir.Object{Kind: ir.ObjectView, Name: rel.ID.Name, Owner: rel}))}
			if ifNotExists {
				mv = mv.IfNotExists()
			}
			viewStmts = append(viewStmts, mv)
			for _, obj := range tbl.Objects {
				if obj != nil && obj.Kind == ir.ObjectIndex && obj.Definition(c.dialect.DB) != nil {
					ci := c.CreateIndex(indexRef{obj})
					if ifNotExists && c.dialect.DB != ir.MySQL {
						ci = ci.IfNotExists()
					}
					viewStmts = append(viewStmts, ci)
				}
			}
		} else {
			vs := c.CreateView(viewRef{&ir.Object{Kind: ir.ObjectView, Name: rel.ID.Name, Owner: rel}})
			if ifNotExists && c.dialect.DB == ir.SQLite {
				vs = vs.IfNotExists()
			}
			viewStmts = append(viewStmts, vs)
		}
		collectTriggers(tbl)
	}

	out := make([]Statement, 0, len(enumStmts)+len(tableStmts)+len(fkStmts)+len(indexStmts)+len(rlsStmts)+len(viewStmts)+len(triggerStmts))
	out = append(out, enumStmts...)
	out = append(out, tableStmts...)
	out = append(out, fkStmts...)
	out = append(out, indexStmts...)
	out = append(out, rlsStmts...)
	out = append(out, viewStmts...)
	out = append(out, triggerStmts...)
	return out, nil
}

// sortRelsByFK stably orders tables so FK parents precede children. Tables stuck in a dependency cycle
// are returned in original order and marked in cyclic so callers can defer their foreign keys via ALTER TABLE.
func sortRelsByFK(rels []*ir.Rel, db ir.Databases) (ordered []*ir.Rel, cyclic map[*ir.Rel]bool) {
	if len(rels) <= 1 {
		return rels, nil
	}
	idxByKey := make(map[string]int, len(rels))
	for i, r := range rels {
		idxByKey[r.ID.Schema+"."+r.ID.Name] = i
	}
	inDeg := make([]int, len(rels))
	children := make([][]int, len(rels))
	for i, r := range rels {
		tbl := r.Table()
		if tbl == nil {
			continue
		}
		seenParent := map[int]bool{}
		for _, obj := range tbl.Objects {
			if obj == nil || obj.Kind != ir.ObjectForeignKey {
				continue
			}
			def := obj.Definition(db)
			if def == nil {
				continue
			}
			for _, ref := range def.Refs {
				if ref == nil || ref.Rel() == nil {
					continue
				}
				pKey := ref.Rel().ID.Schema + "." + ref.Rel().ID.Name
				if pIdx, ok := idxByKey[pKey]; ok && pIdx != i && !seenParent[pIdx] {
					seenParent[pIdx] = true
					children[pIdx] = append(children[pIdx], i)
					inDeg[i]++
				}
			}
		}
	}
	var ready []int
	for i, deg := range inDeg {
		if deg == 0 {
			ready = append(ready, i)
		}
	}
	ordered = make([]*ir.Rel, 0, len(rels))
	placed := make([]bool, len(rels))
	for len(ready) > 0 {
		u := ready[0]
		ready = ready[1:]
		placed[u] = true
		ordered = append(ordered, rels[u])
		for _, v := range children[u] {
			inDeg[v]--
			if inDeg[v] == 0 {
				ready = append(ready, v)
			}
		}
	}
	if len(ordered) < len(rels) {
		cyclic = map[*ir.Rel]bool{}
		for i, r := range rels {
			if !placed[i] {
				ordered = append(ordered, r)
				cyclic[r] = true
			}
		}
	}
	return ordered, cyclic
}

func (c *Client) rawEnumCreate(name string, labels []string) Statement {
	var sb strings.Builder
	sb.WriteString(`CREATE TYPE "`)
	sb.WriteString(strings.ReplaceAll(name, `"`, `""`))
	sb.WriteString(`" AS ENUM (`)
	for i, l := range labels {
		if i > 0 {
			sb.WriteString(", ")
		}
		sb.WriteByte('\'')
		sb.WriteString(strings.ReplaceAll(l, "'", "''"))
		sb.WriteByte('\'')
	}
	sb.WriteByte(')')
	return &RawStatement{s: &ir.Stmt{Form: "RAW", Client: c, Clauses: []ir.Clause{{Phrase: sb.String(), DBs: ir.PostgreSQL}}}}
}

// Local adapters implementing Table / ViewRef / IndexDef inside package deform for CreateAll.
type tableRef struct{ r *ir.Rel }

func (t tableRef) IRRel() ir.OpaqueRel { return ir.SealRel(t.r) }
func (tableRef) nameQueriesWithAs()    {}
func (tableRef) target()               {}
func (tableRef) table()                {}
func (t tableRef) IRTableRef() ir.OpaqueObject {
	return ir.SealObject(&ir.Object{Kind: ir.ObjectTable, Name: t.r.ID.Name, Owner: t.r})
}
func (t tableRef) IRGrantObject() ir.OpaqueObject { return t.IRTableRef() }

type viewRef struct{ o *ir.Object }

func (v viewRef) IRViewRef() ir.OpaqueObject { return ir.SealObject(v.o) }

type indexRef struct{ o *ir.Object }

func (i indexRef) IRIndexDef() ir.OpaqueObject { return ir.SealObject(i.o) }
func (i indexRef) IRIndexRef() ir.OpaqueObject { return ir.SealObject(i.o) }
