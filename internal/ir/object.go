package ir

// OpaqueObject wraps *Object with zero exported fields or methods so external modules cannot inspect or mutate objects.
type OpaqueObject struct{ o *Object }

// SealObject wraps an *Object into an OpaqueObject.
func SealObject(o *Object) OpaqueObject { return OpaqueObject{o: o} }

// OpenObject unwraps an OpaqueObject back into its *Object.
func OpenObject(o OpaqueObject) *Object { return o.o }

// Object names a thing that is not a relation: constraint, index, trigger, policy, function, type.
// A handle field of a model holds one pointer to it; nothing writes to it after the model is bound.
type Object struct {
	Kind  ObjectKind
	Name  string
	Owner *Rel
	Gone  bool // only a name: fits DROP and RENAME, nothing else

	// Own is a definition made together with the object: NewCheck, NewIndex, pg.NotNull, pg.NewTriggerFunc,
	// and every object a TableDef collects. A handle has none; its definition belongs to its relation.
	Own *Def
}

// Definition finds what the object is defined as on one database: its own definition, or the one its
// relation collected under the same kind and name. It is nil when there is none.
func (o *Object) Definition(db Databases) *Def {
	if o.Own != nil {
		return o.Own.on(db)
	}
	if o.Owner == nil || o.Owner.Table() == nil {
		return nil
	}
	for _, x := range o.Owner.Table().Objects {
		if x.Kind == o.Kind && x.Name == o.Name && x.Own.on(db) != nil {
			return x.Own
		}
	}
	return nil
}

// ObjectKind is the kind of an object.
type ObjectKind uint8

const (
	ObjectUnknown ObjectKind = iota
	ObjectPrimaryKey
	ObjectUnique
	ObjectCheck
	ObjectForeignKey
	ObjectNotNull
	ObjectExclude
	ObjectIndex
	ObjectTrigger
	ObjectPolicy
	ObjectFunction
	ObjectSequence
	ObjectType
	ObjectTable
	ObjectView
	ObjectSchema
	ObjectRole
)

// Def is the definition of an object on some databases.
type Def struct {
	DBs     Databases
	Keys    []*Node // columns or expressions
	Refs    []*Node // referenced columns of a foreign key
	Cond    *Node   // CHECK, partial index, trigger WHEN
	Clauses []Clause
	Body    []*Stmt
}

func (d *Def) on(db Databases) *Def {
	if d.DBs&db == 0 {
		return nil
	}
	return d
}
