package deform

// Set writes c = v with a bound value.
func (a *Assignments) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *Assignments {
	return a.add(setValue(c, v))
}

// SetExpr writes c = e.
func (a *Assignments) SetExpr[T any](c WritableCol[T], e Expr[T]) *Assignments {
	return a.add(setExpr(c, e))
}

// SetNull writes c = NULL.
func (a *Assignments) SetNull(c NullableCol) *Assignments { return a.add(setNull(c)) }

// SetPtr writes c = *p, or c = NULL when p is nil.
func (a *Assignments) SetPtr[T any](c NullableTypedCol[T], p *T) *Assignments {
	return a.add(setPtr(c, p))
}

// SetOpt writes c = *p, or nothing when p is nil.
func (a *Assignments) SetOpt[T any](c WritableCol[T], p *T) *Assignments { return a.add(setOpt(c, p)) }

// SetDefault writes c = DEFAULT.
func (a *Assignments) SetDefault(c Column) *Assignments { return a.add(setDefault(c)) }

// SetExcluded writes c = excluded.c for every column.
func (a *Assignments) SetExcluded(cs ...Column) *Assignments { return a.add(setExcluded(cs)...) }

// SetAll writes every assignment of as.
func (a *Assignments) SetAll(as *Assignments) *Assignments { return a.add(as.list()...) }

// Set writes c = v with a bound value.
func (q *InsertQuery) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *InsertQuery {
	return &InsertQuery{assign(q.s, setValue(c, v))}
}

// SetExpr writes c = e.
func (q *InsertQuery) SetExpr[T any](c WritableCol[T], e Expr[T]) *InsertQuery {
	return &InsertQuery{assign(q.s, setExpr(c, e))}
}

// SetNull writes c = NULL.
func (q *InsertQuery) SetNull(c NullableCol) *InsertQuery {
	return &InsertQuery{assign(q.s, setNull(c))}
}

// SetPtr writes c = *p, or c = NULL when p is nil.
func (q *InsertQuery) SetPtr[T any](c NullableTypedCol[T], p *T) *InsertQuery {
	return &InsertQuery{assign(q.s, setPtr(c, p))}
}

// SetOpt writes c = *p, or nothing when p is nil.
func (q *InsertQuery) SetOpt[T any](c WritableCol[T], p *T) *InsertQuery {
	return &InsertQuery{assign(q.s, setOpt(c, p))}
}

// SetDefault writes c = DEFAULT.
func (q *InsertQuery) SetDefault(c Column) *InsertQuery {
	return &InsertQuery{assign(q.s, setDefault(c))}
}

// SetAll writes every assignment of as.
func (q *InsertQuery) SetAll(as *Assignments) *InsertQuery {
	return &InsertQuery{assign(q.s, as.list()...)}
}

// Set writes c = v with a bound value.
func (q *UpdateQuery) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *UpdateQuery {
	return &UpdateQuery{assign(q.s, setValue(c, v))}
}

// SetExpr writes c = e.
func (q *UpdateQuery) SetExpr[T any](c WritableCol[T], e Expr[T]) *UpdateQuery {
	return &UpdateQuery{assign(q.s, setExpr(c, e))}
}

// SetNull writes c = NULL.
func (q *UpdateQuery) SetNull(c NullableCol) *UpdateQuery {
	return &UpdateQuery{assign(q.s, setNull(c))}
}

// SetPtr writes c = *p, or c = NULL when p is nil.
func (q *UpdateQuery) SetPtr[T any](c NullableTypedCol[T], p *T) *UpdateQuery {
	return &UpdateQuery{assign(q.s, setPtr(c, p))}
}

// SetOpt writes c = *p, or nothing when p is nil.
func (q *UpdateQuery) SetOpt[T any](c WritableCol[T], p *T) *UpdateQuery {
	return &UpdateQuery{assign(q.s, setOpt(c, p))}
}

// SetDefault writes c = DEFAULT.
func (q *UpdateQuery) SetDefault(c Column) *UpdateQuery {
	return &UpdateQuery{assign(q.s, setDefault(c))}
}

// SetAll writes every assignment of as.
func (q *UpdateQuery) SetAll(as *Assignments) *UpdateQuery {
	return &UpdateQuery{assign(q.s, as.list()...)}
}

// Set writes c = v with a bound value.
func (u *ConflictUpdate) Set[GoValue_orSetExpr_orSetPtr any](c WritableCol[GoValue_orSetExpr_orSetPtr], v GoValue_orSetExpr_orSetPtr) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, setValue(c, v))}
}

// SetExpr writes c = e.
func (u *ConflictUpdate) SetExpr[T any](c WritableCol[T], e Expr[T]) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, setExpr(c, e))}
}

// SetNull writes c = NULL.
func (u *ConflictUpdate) SetNull(c NullableCol) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, setNull(c))}
}

// SetPtr writes c = *p, or c = NULL when p is nil.
func (u *ConflictUpdate) SetPtr[T any](c NullableTypedCol[T], p *T) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, setPtr(c, p))}
}

// SetOpt writes c = *p, or nothing when p is nil.
func (u *ConflictUpdate) SetOpt[T any](c WritableCol[T], p *T) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, setOpt(c, p))}
}

// SetDefault writes c = DEFAULT.
func (u *ConflictUpdate) SetDefault(c Column) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, setDefault(c))}
}

// SetExcluded writes c = excluded.c for every column. The INSERT must give each of them a value every time:
// SetOpt and SetOrDefault do not count, because the row would carry the column default.
func (u *ConflictUpdate) SetExcluded(cs ...Column) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, setExcluded(cs)...)}
}

// SetAll writes every assignment of as.
func (u *ConflictUpdate) SetAll(as *Assignments) *ConflictUpdate {
	return &ConflictUpdate{conflictSet(u.s, as.list()...)}
}
