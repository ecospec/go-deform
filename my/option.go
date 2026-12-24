package my

import (
	"github.com/ecospec/go-deform"
	"github.com/ecospec/go-deform/internal/build"
	"github.com/ecospec/go-deform/internal/ir"
)

func tableOption(phrase string, args ...any) deform.TableOption {
	return ir.TableOption(db.Clause(phrase, args...))
}

// Engine writes ENGINE = name.
func Engine(name string) deform.TableOption { return tableOption("ENGINE", db.Name(name)) }

// DefaultCharset writes DEFAULT CHARACTER SET = name.
func DefaultCharset(name string) deform.TableOption {
	return tableOption("DEFAULT CHARACTER SET", db.Name(name))
}

// DefaultCollate writes DEFAULT COLLATE = name.
func DefaultCollate(name string) deform.TableOption {
	return tableOption("DEFAULT COLLATE", db.Name(name))
}

// AutoIncrement writes AUTO_INCREMENT = n, the first number to hand out.
func AutoIncrement(n int64) deform.TableOption { return tableOption("AUTO_INCREMENT", ir.Literal(n)) }

func columnOption(phrase string, args ...any) deform.ColumnOption {
	return ir.ColumnOption(db.Clause(phrase, args...))
}

// CharacterSet writes CHARACTER SET name in a column definition.
func CharacterSet(name string) deform.ColumnOption {
	return columnOption("CHARACTER SET", db.Name(name))
}

// ColumnCollate writes COLLATE name in a column definition.
func ColumnCollate(name string) deform.ColumnOption { return columnOption("COLLATE", db.Name(name)) }

// OnUpdateCurrentTimestamp writes ON UPDATE CURRENT_TIMESTAMP with the precision of the column.
func OnUpdateCurrentTimestamp() deform.ColumnOption {
	return columnOption("ON UPDATE CURRENT_TIMESTAMP")
}

// Invisible writes INVISIBLE: SELECT * leaves the column out.
func Invisible() deform.ColumnOption { return columnOption("INVISIBLE") }

// Prefix writes c(n) in an index definition: only the first n characters are indexed.
func Prefix(c deform.Column, n int) deform.Node { return db.Postfix("PREFIX", c, ir.Literal(n)) }

func indexOption(phrase string, args ...any) deform.IndexOption {
	return ir.IndexOption(db.Clause(phrase, args...))
}

// FullText writes CREATE FULLTEXT INDEX.
func FullText() deform.IndexOption { return indexOption("FULLTEXT") }

// Spatial writes CREATE SPATIAL INDEX.
func Spatial() deform.IndexOption { return indexOption("SPATIAL") }

// WithParser writes WITH PARSER name on a full-text index, such as ngram.
func WithParser(name string) deform.IndexOption { return indexOption("WITH PARSER", db.Name(name)) }

// Algorithm writes ALGORITHM = value: INSTANT, INPLACE or COPY.
func Algorithm(value string) deform.DDLClause {
	return ir.DDLClause(db.Clause("ALGORITHM", db.Keyword(value)))
}

// Lock writes LOCK = value: NONE, SHARED or EXCLUSIVE.
func Lock(value string) deform.DDLClause { return ir.DDLClause(db.Clause("LOCK", db.Keyword(value))) }

// SQLSecurityInvoker writes SQL SECURITY INVOKER on a view.
func SQLSecurityInvoker() deform.ViewOption { return ir.ViewOption(db.Clause("SQL SECURITY INVOKER")) }

// SQLSecurityDefiner writes SQL SECURITY DEFINER on a view.
func SQLSecurityDefiner() deform.ViewOption { return ir.ViewOption(db.Clause("SQL SECURITY DEFINER")) }

// Definer writes DEFINER = a on a view.
func Definer(a deform.Role) deform.ViewOption { return ir.ViewOption(db.Clause("DEFINER", account(a))) }

// RangePartitions is PARTITION BY RANGE COLUMNS with its partitions; it goes into TableDef.Add.
type RangePartitions struct{ c ir.Clause }

// PartitionByRangeColumns writes PARTITION BY RANGE COLUMNS (cols); LessThan adds each partition.
func PartitionByRangeColumns(cols ...deform.Column) *RangePartitions {
	return &RangePartitions{db.Clause("PARTITION BY RANGE COLUMNS", build.List(cols))}
}

// IRTableOption is the bridge to the internal clause.
func (p *RangePartitions) IRTableOption() ir.OpaqueClause { return ir.SealClause(p.c) }

// LessThan writes PARTITION name VALUES LESS THAN (bound); the partitions must be in ascending order.
// deform.Raw[any]("MAXVALUE") is a bound above every value.
func (p *RangePartitions) LessThan(name string, bound ...any) *RangePartitions {
	return &RangePartitions{withPartition(p.c, lessThan(name, bound))}
}

func withPartition(c ir.Clause, def *ir.Node) ir.Clause {
	c.Nodes = append(c.Nodes[:len(c.Nodes):len(c.Nodes)], def)
	return c
}

func lessThan(name string, bound []any) *ir.Node {
	return db.Syntax("PARTITION", db.Name(name), db.Keyword("VALUES LESS THAN"), build.Literals(bound))
}

func valuesIn(name string, values []any) *ir.Node {
	return db.Syntax("PARTITION", db.Name(name), db.Keyword("VALUES IN"), build.Literals(values))
}

// ListPartitions is PARTITION BY LIST COLUMNS with its partitions; it goes into TableDef.Add.
type ListPartitions struct{ c ir.Clause }

// PartitionByListColumns writes PARTITION BY LIST COLUMNS (cols); In adds each partition.
func PartitionByListColumns(cols ...deform.Column) *ListPartitions {
	return &ListPartitions{db.Clause("PARTITION BY LIST COLUMNS", build.List(cols))}
}

// IRTableOption is the bridge to the internal clause.
func (p *ListPartitions) IRTableOption() ir.OpaqueClause { return ir.SealClause(p.c) }

// In writes PARTITION name VALUES IN (values).
func (p *ListPartitions) In(name string, values ...any) *ListPartitions {
	return &ListPartitions{withPartition(p.c, valuesIn(name, values))}
}

// PartitionByHash writes PARTITION BY HASH (e) PARTITIONS n.
// DDL cannot take bound parameters: passing deform.Val or a compiled parameter fails with ErrArgsInDDL in ToSQL.
func PartitionByHash(e deform.Node, n int) deform.TableOption {
	return tableOption("PARTITION BY HASH", e, ir.Literal(n))
}

// PartitionBy writes the partition definition of the model, for AlterTable(t).Ext on a table that exists.
// Passing it to CreateTable.Ext or CreateIndex.Ext fails with ErrShape in ToSQL.
func PartitionBy() deform.DDLClause { return ir.DDLClause(db.Clause("PARTITION BY")) }

// AddPartitionStmt is ALTER TABLE t ADD PARTITION.
type AddPartitionStmt struct {
	s    *ir.Stmt
	name string
}

// AddPartition writes ALTER TABLE t ADD PARTITION (PARTITION name ...); LessThan or In must follow.
func AddPartition(t deform.Table, name string) *AddPartitionStmt {
	return &AddPartitionStmt{db.Stmt("ALTER TABLE ADD PARTITION", db.Clause("ALTER TABLE", t)), name}
}

// IRStmt is the bridge to the internal statement.
func (s *AddPartitionStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes AddPartitionStmt satisfy deform.TriggerBody via Statement.
func (s *AddPartitionStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// LessThan writes VALUES LESS THAN (bound).
func (s *AddPartitionStmt) LessThan(bound ...any) *AddPartitionStmt {
	return &AddPartitionStmt{s.s.With(db.Clause("ADD PARTITION", lessThan(s.name, bound))), s.name}
}

// In writes VALUES IN (values).
func (s *AddPartitionStmt) In(values ...any) *AddPartitionStmt {
	return &AddPartitionStmt{s.s.With(db.Clause("ADD PARTITION", valuesIn(s.name, values))), s.name}
}

func partitionStmt(verb string, t deform.Table, names []string) *ir.Stmt {
	return db.Stmt("ALTER TABLE "+verb, db.Clause("ALTER TABLE", t), db.Clause(verb, nameList(names)))
}

// DropPartition writes ALTER TABLE t DROP PARTITION names and deletes their rows.
func DropPartition(t deform.Table, names ...string) deform.Statement {
	return partitionStmt("DROP PARTITION", t, names)
}

// TruncatePartition writes ALTER TABLE t TRUNCATE PARTITION names.
func TruncatePartition(t deform.Table, names ...string) deform.Statement {
	return partitionStmt("TRUNCATE PARTITION", t, names)
}

// ReorganizePartitionStmt is ALTER TABLE t REORGANIZE PARTITION.
type ReorganizePartitionStmt struct{ s *ir.Stmt }

// ReorganizePartition writes ALTER TABLE t REORGANIZE PARTITION names INTO (...); LessThan or In adds each new partition.
// An empty INTO clause or mixing LessThan and In in one statement fails with ErrShape in ToSQL.
func ReorganizePartition(t deform.Table, names ...string) *ReorganizePartitionStmt {
	return &ReorganizePartitionStmt{partitionStmt("REORGANIZE PARTITION", t, names)}
}

// IRStmt is the bridge to the internal statement.
func (s *ReorganizePartitionStmt) IRStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// IRTriggerStmt makes ReorganizePartitionStmt satisfy deform.TriggerBody via Statement.
func (s *ReorganizePartitionStmt) IRTriggerStmt() ir.OpaqueStmt { return ir.SealStmt(s.s) }

// LessThan writes PARTITION name VALUES LESS THAN (bound) inside INTO.
func (s *ReorganizePartitionStmt) LessThan(name string, bound ...any) *ReorganizePartitionStmt {
	return &ReorganizePartitionStmt{s.s.With(db.Clause("INTO", lessThan(name, bound)))}
}

// In writes PARTITION name VALUES IN (values) inside INTO.
func (s *ReorganizePartitionStmt) In(name string, values ...any) *ReorganizePartitionStmt {
	return &ReorganizePartitionStmt{s.s.With(db.Clause("INTO", valuesIn(name, values)))}
}
