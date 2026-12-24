package deform

import (
	"fmt"
	"reflect"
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
	case fid == "DROP TABLE", fid == "DROP VIEW", fid == "DROP TRIGGER":
		r.inDDL, r.writes = true, true
		r.renderDropGeneric(s, form, fid)
	case fid == "DROP SCHEMA", fid == "DROP DATABASE":
		r.inDDL, r.writes = true, true
		r.renderDropNamed(s, form, fid)
	case fid == "CREATE SCHEMA", fid == "CREATE DATABASE":
		r.inDDL, r.writes = true, true
		r.renderCreateNamed(s, fid)
	case fid == "CREATE TRIGGER":
		r.inDDL, r.writes = true, true
		r.renderCreateTrigger(s)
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
	case fid == "VACUUM", fid == "VACUUM INTO", fid == "ANALYZE", fid == "REINDEX TABLE", fid == "CHECKPOINT":
		r.renderMaintenance(s, fid)
	case fid == "SET SESSION":
		r.inDDL = true
		r.renderSetSession(s, false)
	case fid == "SET LOCAL":
		r.inDDL = true
		r.renderSetSession(s, true)
	case fid == "SET CONSTRAINTS", fid == "SET TRANSACTION":
		r.inDDL = true
		r.renderSimpleClauseStmt(s, fid)
	case fid == "LISTEN", fid == "UNLISTEN", fid == "NOTIFY", fid == "LOCK TABLE", fid == "KILL", fid == "RESET":
		r.inDDL = true
		r.renderSimpleClauseStmt(s, fid)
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
	for _, col := range tbl.Columns {
		if wrote > 0 {
			r.w(", ")
		}
		r.writeColumnDef(rel, col)
		if r.err != nil {
			return
		}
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
		case ir.ObjectIndex:
			if withIdx && r.db == ir.MySQL {
				if wrote > 0 {
					r.w(", ")
				}
				r.w("INDEX ")
				r.writeIdent(obj.Name)
				r.w(" (")
				r.renderBareNodes(def.Keys)
				r.wb(')')
				wrote++
			}
		}
	}
	r.wb(')')
	// PostgreSQL temp table ON COMMIT DROP (rewrite 22d)
	if isTemp && r.db == ir.PostgreSQL {
		r.w(" ON COMMIT DROP")
	}
	// Table options from DefineTable + Ext
	for _, opt := range tbl.Options {
		if opt.DBs != 0 && opt.DBs&r.db == 0 {
			continue
		}
		if opt.Phrase == "FORCE ROW LEVEL SECURITY" || opt.Phrase == "ENABLE ROW LEVEL SECURITY" {
			continue
		}
		r.writeRawOrSimpleClause(opt)
	}
	for _, c := range s.Clauses {
		if c.Phrase == "TABLE" || c.Phrase == "IF NOT EXISTS" || c.Phrase == "WITH INDEXES" || c.Phrase == "OMIT FOREIGN KEYS" {
			continue
		}
		r.writeRawOrSimpleClause(c)
	}
}

func (r *renderer) writeColumnDef(rel *ir.Rel, col ir.Column) {
	r.writeIdent(col.Name)
	r.wb(' ')
	sqlType := r.columnSQLType(rel, col)
	if r.err != nil {
		return
	}
	r.w(sqlType)
	if col.PrimaryKey && col.Auto {
		switch r.db {
		case ir.PostgreSQL:
			r.w(" GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY")
		case ir.MySQL:
			r.w(" AUTO_INCREMENT PRIMARY KEY")
		case ir.SQLite:
			r.w(" PRIMARY KEY AUTOINCREMENT")
		}
		return
	}
	if col.PrimaryKey {
		r.w(" PRIMARY KEY")
	} else if !col.Nullable {
		r.w(" NOT NULL")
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

func (r *renderer) renderCreateTableAs(s *ir.Stmt) {
	tblClause, ok := firstClause(s, "TABLE")
	if !ok || len(tblClause.Rels) == 0 {
		r.fail(ErrDefinition, "CREATE TABLE AS missing target table")
		return
	}
	r.w("CREATE TABLE ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	r.writeRelQualName(tblClause.Rels[0])
	r.w(" AS ")
	if asClause, ok := firstClause(s, "AS"); ok && len(asClause.Stmts) > 0 {
		r.renderStmt(asClause.Stmts[0])
	}
	r.plan = nil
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
	isUnique := false
	for _, cl := range def.Clauses {
		if cl.Phrase == "UNIQUE" {
			isUnique = true
		}
	}
	if isUnique {
		r.w("UNIQUE ")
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
	r.w(" (")
	r.renderBareNodes(def.Keys)
	r.wb(')')
	if def.Cond != nil {
		r.w(" WHERE ")
		prevBare, prevLit := r.bareCols, r.inLitCtx
		r.bareCols, r.inLitCtx = true, true
		r.renderNode(def.Cond)
		r.bareCols, r.inLitCtx = prevBare, prevLit
	}
	for _, c := range s.Clauses {
		if c.Phrase == "INDEX" || c.Phrase == "IF NOT EXISTS" || c.Phrase == "CONCURRENTLY" {
			continue
		}
		r.writeRawOrSimpleClause(c)
	}
}

func (r *renderer) renderDropIndex(s *ir.Stmt, form *ir.Form) {
	idxClause, ok := firstClause(s, "INDEX")
	if !ok || len(idxClause.Objs) == 0 {
		r.fail(ErrDefinition, "DROP INDEX missing index handle")
		return
	}
	obj := idxClause.Objs[0]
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
	r.w("CREATE ")
	if hasClause(s, "OR REPLACE") {
		r.w("OR REPLACE ")
	}
	if materialized {
		r.w("MATERIALIZED ")
	}
	r.w("VIEW ")
	if hasClause(s, "IF NOT EXISTS") {
		r.w("IF NOT EXISTS ")
	}
	r.writeRelQualName(rel)
	r.w(" AS ")
	prevLit := r.inLitCtx
	r.inLitCtx = true
	r.renderStmt(tbl.Query)
	r.inLitCtx = prevLit
	if materialized && hasClause(s, "WITH NO DATA") {
		r.w(" WITH NO DATA")
	}
	r.plan = nil
}

func (r *renderer) renderDropGeneric(s *ir.Stmt, form *ir.Form, fid string) {
	if len(s.Clauses) == 0 || len(s.Clauses[0].Objs) == 0 {
		r.fail(ErrDefinition, "%s missing target", fid)
		return
	}
	r.w(fid)
	r.wb(' ')
	if hasClause(s, "IF EXISTS") {
		r.w("IF EXISTS ")
	}
	objs := s.Clauses[0].Objs
	for i, o := range objs {
		if i > 0 {
			r.w(", ")
		}
		if o.Owner != nil && (fid == "DROP TABLE" || fid == "DROP VIEW") {
			r.writeRelQualName(o.Owner)
		} else {
			r.writeIdent(o.Name)
			if fid == "DROP TRIGGER" && r.db == ir.PostgreSQL && o.Owner != nil {
				// Rewrite 20b: PostgreSQL DROP TRIGGER requires ON table.
				r.w(" ON ")
				r.writeRelQualName(o.Owner)
			}
		}
	}
	if hasClause(s, "CASCADE") {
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

func (r *renderer) renderCreateTrigger(s *ir.Stmt) {
	tc, ok := firstClause(s, "TRIGGER")
	if !ok || len(tc.Objs) == 0 {
		r.fail(ErrDefinition, "CREATE TRIGGER missing trigger")
		return
	}
	obj := tc.Objs[0]
	def := obj.Definition(r.db)
	if def == nil {
		r.fail(ErrDefinition, "trigger %q has no definition", obj.Name)
		return
	}
	r.w("CREATE TRIGGER ")
	r.writeIdent(obj.Name)
	for _, cl := range def.Clauses {
		if cl.Phrase != "" {
			r.wb(' ')
			r.w(cl.Phrase)
		}
	}
	r.w(" ON ")
	r.writeRelQualName(obj.Owner)
	if r.db != ir.SQLite {
		hasStmt := false
		for _, cl := range def.Clauses {
			if cl.Phrase == "FOR EACH STATEMENT" {
				hasStmt = true
			}
		}
		if !hasStmt {
			r.w(" FOR EACH ROW")
		}
	}
	if def.Cond != nil {
		r.w(" WHEN (")
		r.inLitCtx = true
		r.renderNode(def.Cond)
		r.inLitCtx = false
		r.wb(')')
	}
	if len(def.Body) > 0 {
		if r.db == ir.MySQL || r.db == ir.SQLite {
			r.w(" BEGIN ")
			for _, bs := range def.Body {
				r.inLitCtx = true
				r.renderStmt(bs)
				r.inLitCtx = false
				r.w("; ")
			}
			r.w("END")
		} else {
			r.wb(' ')
			r.renderStmt(def.Body[0])
		}
	}
}

func (r *renderer) renderAlterTable(s *ir.Stmt) {
	tc, ok := firstClause(s, "TABLE")
	if !ok || len(tc.Rels) == 0 {
		r.fail(ErrDefinition, "ALTER TABLE missing table")
		return
	}
	rel := tc.Rels[0]
	r.recordTarget(rel)
	// Rewrite 20a: PostgreSQL RENAME INDEX is a standalone ALTER INDEX statement.
	if r.db == ir.PostgreSQL {
		if ri, ok := firstClause(s, "RENAME INDEX"); ok && len(ri.Objs) >= 2 && len(s.Clauses) == 2 {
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
	for _, c := range s.Clauses {
		if c.Phrase == "TABLE" {
			continue
		}
		if wrote > 0 {
			r.w(", ")
		} else {
			r.wb(' ')
		}
		switch c.Phrase {
		case "ADD COLUMN":
			if len(c.Nodes) > 0 {
				col := columnSpecForNode(rel, c.Nodes[0])
				r.w("ADD COLUMN ")
				r.writeColumnDef(rel, col)
			}
		case "DROP COLUMN":
			r.w("DROP COLUMN ")
			if len(c.Nodes) > 0 {
				r.renderNode(c.Nodes[0])
			}
		case "RENAME COLUMN":
			r.w("RENAME COLUMN ")
			if len(c.Nodes) > 0 {
				r.renderNode(c.Nodes[0])
			}
		case "TO":
			r.w("TO ")
			if len(c.Nodes) > 0 {
				r.writeIdent(c.Nodes[0].Name())
			}
		case "SET DEFAULT":
			r.w("ALTER COLUMN ")
			r.writeIdent(c.Nodes[0].Name())
			r.w(" SET DEFAULT ")
		case "DROP DEFAULT":
			r.w("ALTER COLUMN ")
			r.writeIdent(c.Nodes[0].Name())
			r.w(" DROP DEFAULT")
		case "SET NOT NULL":
			r.w("ALTER COLUMN ")
			r.writeIdent(c.Nodes[0].Name())
			r.w(" SET NOT NULL")
		case "DROP NOT NULL":
			r.w("ALTER COLUMN ")
			r.writeIdent(c.Nodes[0].Name())
			r.w(" DROP NOT NULL")
		case "ADD CONSTRAINT":
			if len(c.Objs) > 0 {
				obj := c.Objs[0]
				def := obj.Definition(r.db)
				r.w("ADD ")
				if def != nil && obj.Kind == ir.ObjectForeignKey {
					r.writeForeignKeyDef(obj, def)
				} else if def != nil && obj.Kind == ir.ObjectUnique {
					r.w("CONSTRAINT ")
					r.writeIdent(obj.Name)
					r.w(" UNIQUE (")
					r.renderBareNodes(def.Keys)
					r.wb(')')
				} else if def != nil && obj.Kind == ir.ObjectCheck {
					r.w("CONSTRAINT ")
					r.writeIdent(obj.Name)
					r.w(" CHECK (")
					r.bareCols, r.inLitCtx = true, true
					r.renderNode(def.Cond)
					r.bareCols, r.inLitCtx = false, false
					r.wb(')')
				}
			}
		case "DROP CONSTRAINT":
			if len(c.Objs) > 0 {
				r.w("DROP CONSTRAINT ")
				r.writeIdent(c.Objs[0].Name)
			}
		case "RENAME INDEX":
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
		default:
			r.writeRawOrSimpleClause(c)
		}
		wrote++
	}
}

func columnSpecForNode(rel *ir.Rel, n *ir.Node) ir.Column {
	if rel != nil && rel.Of != nil {
		for _, c := range rel.Of.Columns {
			if c.Name == n.Name() {
				return c
			}
		}
	}
	return ir.Column{Name: n.Name(), Type: n.Type(), Nullable: n.Null() != ir.NullNever}
}

func (r *renderer) renderRenameTable(s *ir.Stmt) {
	if r.db == ir.MySQL {
		r.w("RENAME TABLE ")
		wrote := 0
		for i := 0; i+1 < len(s.Clauses); i += 2 {
			if wrote > 0 {
				r.w(", ")
			}
			r.writeRelQualName(s.Clauses[i].Objs[0].Owner)
			r.w(" TO ")
			r.writeIdent(fmt.Sprint(s.Clauses[i+1].Nodes[0].Val()))
			wrote++
		}
		return
	}
	r.w("ALTER TABLE ")
	r.writeRelQualName(s.Clauses[0].Objs[0].Owner)
	r.w(" RENAME TO ")
	r.writeIdent(fmt.Sprint(s.Clauses[1].Nodes[0].Val()))
}

func (r *renderer) renderRenameView(s *ir.Stmt) {
	if r.db == ir.SQLite {
		r.fail(ErrUnsupportedByDialect, "RENAME VIEW is not supported on SQLite; drop and recreate the view")
		return
	}
	obj := s.Clauses[0].Objs[0]
	to := fmt.Sprint(s.Clauses[1].Nodes[0].Val())
	if r.db == ir.MySQL {
		r.w("RENAME TABLE ")
		r.writeRelQualName(obj.Owner)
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
	r.writeRelQualName(obj.Owner)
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
	r.w(fid)
	r.wb(' ')
	for i, n := range s.Clauses[0].Nodes {
		if i > 0 {
			r.w(", ")
		}
		r.w(n.Name())
	}
	for _, c := range s.Clauses[1:] {
		r.wb(' ')
		switch c.Phrase {
		case "ON":
			r.w("ON ")
			if len(c.Objs) > 0 && c.Objs[0].Owner != nil {
				r.writeRelQualName(c.Objs[0].Owner)
			}
		case "ON SCHEMA":
			r.w("ON SCHEMA ")
			if len(c.Nodes) > 0 {
				r.renderNode(c.Nodes[0])
			}
		case "TO", "FROM":
			r.w(c.Phrase)
			r.wb(' ')
			for i, n := range c.Nodes {
				if i > 0 {
					r.w(", ")
				}
				r.renderNode(n)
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
			r.writeRelQualName(vc.Objs[0].Owner)
		} else if len(vc.Rels) > 0 && vc.Rels[0] != nil {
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
			r.inLitCtx = true
			r.renderNode(s.Clauses[0].Nodes[1])
			r.inLitCtx = false
		}
	}
}

func (r *renderer) renderMaintenance(s *ir.Stmt, fid string) {
	r.w(fid)
	for _, c := range s.Clauses {
		for _, rel := range c.Rels {
			r.wb(' ')
			r.writeRelQualName(rel)
		}
		for _, n := range c.Nodes {
			r.wb(' ')
			r.inLitCtx = true
			r.renderNode(n)
			r.inLitCtx = false
		}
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
		r.renderSimpleClauseStmt(s, phrase)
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
	prevLit := r.inLitCtx
	r.inLitCtx = true
	for i, v := range vals {
		if i > 0 {
			r.w(", ")
		}
		r.renderNode(v)
	}
	r.inLitCtx = prevLit
}

func (r *renderer) renderSimpleClauseStmt(s *ir.Stmt, fid string) {
	r.w(fid)
	for _, c := range s.Clauses {
		if c.Phrase != "" && c.Phrase != fid {
			r.wb(' ')
			r.w(c.Phrase)
		}
		for _, rel := range c.Rels {
			r.wb(' ')
			r.writeRelQualName(rel)
		}
		for i, n := range c.Nodes {
			if i > 0 {
				r.w(", ")
			} else {
				r.wb(' ')
			}
			r.inLitCtx = true
			r.renderNode(n)
			r.inLitCtx = false
		}
	}
}

func (r *renderer) renderGenericDDL(s *ir.Stmt, fid string) {
	r.w(fid)
	for _, c := range s.Clauses {
		r.writeRawOrSimpleClause(c)
	}
}

func (r *renderer) writeRawOrSimpleClause(c ir.Clause) {
	if c.DBs != 0 && c.DBs&r.db == 0 {
		return
	}
	if c.Phrase != "" {
		r.wb(' ')
		r.w(c.Phrase)
	}
	for _, obj := range c.Objs {
		r.wb(' ')
		r.writeIdent(obj.Name)
	}
	for _, rel := range c.Rels {
		r.wb(' ')
		r.writeRelQualName(rel)
	}
	for i, n := range c.Nodes {
		if i == 0 {
			r.wb(' ')
		} else {
			r.w(", ")
		}
		prev := r.inLitCtx
		r.inLitCtx = true
		r.renderNode(n)
		r.inLitCtx = prev
	}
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
	if err := forms.ValidateRawSyntax(r.db, tpl, trailingComment); err != nil {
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
			arg := c.Nodes[i]
			if arg == nil {
				r.w("NULL")
			} else {
				r.renderNode(arg)
			}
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
	var tableStmts []Statement
	var indexStmts []Statement
	var rlsStmts []Statement
	var viewStmts []Statement

	for _, rel := range cc.Rels {
		if rel == nil {
			return nil, &reason{text: "deform: CreateAll received an unbound relation", is: ErrDefinition}
		}
		if seenNames[rel.ID.Name] {
			return nil, &reason{text: fmt.Sprintf("deform: CreateAll lists relation %q more than once", rel.ID.Name), is: ErrDefinition}
		}
		seenNames[rel.ID.Name] = true
		tbl := rel.Table()
		if tbl == nil {
			return nil, &reason{text: fmt.Sprintf("deform: relation %q has no definition", rel.ID.Name), is: ErrDefinition}
		}
		if rel.ID.Kind == ir.RelView || rel.ID.Kind == ir.RelMaterializedView {
			vs := c.CreateView(viewRef{&ir.Object{Kind: ir.ObjectView, Name: rel.ID.Name, Owner: rel}})
			if ifNotExists && c.dialect.DB != ir.MySQL {
				vs = vs.IfNotExists()
			}
			viewStmts = append(viewStmts, vs)
			continue
		}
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
		tableStmts = append(tableStmts, ct)
		// Indexes
		for _, obj := range tbl.Objects {
			if obj != nil && obj.Kind == ir.ObjectIndex && obj.Definition(c.dialect.DB) != nil {
				ci := c.CreateIndex(indexRef{obj})
				if ifNotExists && c.dialect.DB != ir.MySQL {
					ci = ci.IfNotExists()
				}
				indexStmts = append(indexStmts, ci)
			}
		}
		// Rewrite 22j: ENABLE ROW LEVEL SECURITY before policies / FORCE RLS (PG).
		if c.dialect.DB == ir.PostgreSQL {
			hasPolicy, hasForce := false, false
			for _, obj := range tbl.Objects {
				if obj != nil && obj.Kind == ir.ObjectPolicy {
					hasPolicy = true
				}
			}
			for _, opt := range tbl.Options {
				if opt.Phrase == "FORCE ROW LEVEL SECURITY" {
					hasForce = true
				}
			}
			if hasPolicy {
				rlsStmts = append(rlsStmts, c.AlterTable(tableRef{rel}).EnableRowLevelSecurity())
			}
			if hasForce {
				rlsStmts = append(rlsStmts, c.AlterTable(tableRef{rel}).ForceRowLevelSecurity())
			}
		}
	}

	out := make([]Statement, 0, len(enumStmts)+len(tableStmts)+len(indexStmts)+len(rlsStmts)+len(viewStmts))
	out = append(out, enumStmts...)
	out = append(out, tableStmts...)
	out = append(out, indexStmts...)
	out = append(out, rlsStmts...)
	out = append(out, viewStmts...)
	return out, nil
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
