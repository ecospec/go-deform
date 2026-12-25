package deform

import (
	"database/sql/driver"
	"reflect"

	"github.com/ecospec/go-deform/internal/ir"
)

// SQLType gives the type name of a Go type on each database.
type SQLType struct {
	PostgreSQL, MySQL, SQLite string

	enum *enumLabels
}

type enumLabels struct{ labels []string }

func init() {
	ir.Register(&ir.TypeRecord{
		Go:    reflect.TypeFor[SecretValue](),
		Names: [3]string{"text", "text", "TEXT"},
		Casts: [3]string{"text", "CHAR", "TEXT"},
		Kind:  ir.KindText,
		Encode: func(v any) (any, error) {
			if sv, ok := v.(SecretValue); ok && sv.n != nil {
				if sec, isSec := sv.n.Val().(ir.Secret); isSec {
					return sec, nil
				}
			}
			return ir.NewSecret(""), nil
		},
		Decode: func(src any) (any, error) {
			switch s := src.(type) {
			case string:
				return Secret(s), nil
			case []byte:
				return Secret(string(s)), nil
			}
			return Secret(""), nil
		},
	})
	ir.SetSQLTypeLookup(func(t reflect.Type) ([3]string, []string, bool) {
		if t == nil || !t.Implements(reflect.TypeFor[SQLTyper]()) {
			return [3]string{}, nil, false
		}
		var zero reflect.Value
		if t.Kind() == reflect.Pointer {
			zero = reflect.New(t.Elem())
		} else {
			zero = reflect.New(t).Elem()
		}
		st := zero.Interface().(SQLTyper).SQLType()
		var labels []string
		if st.enum != nil {
			labels = st.enum.labels
		}
		return [3]string{st.PostgreSQL, st.MySQL, st.SQLite}, labels, true
	})
}

func (t SQLType) record(goType reflect.Type) *ir.TypeRecord {
	r := &ir.TypeRecord{Go: goType, Names: [3]string{t.PostgreSQL, t.MySQL, t.SQLite}, Kind: ir.KindOf(goType), SlotKind: ir.SlotKindOf(goType)}
	if t.enum != nil {
		r.Labels = t.enum.labels
	}
	return r
}

// SQLTyper is implemented by application types that know their SQL type.
type SQLTyper interface{ SQLType() SQLType }

// Enum is CREATE TYPE name AS ENUM on PostgreSQL, ENUM(...) on MySQL, and TEXT with a check on SQLite.
func Enum[E ~string](name string, labels ...E) SQLType {
	ls := make([]string, len(labels))
	for i, l := range labels {
		ls[i] = string(l)
	}
	return SQLType{PostgreSQL: name, MySQL: "ENUM", SQLite: "TEXT", enum: &enumLabels{ls}}
}

// EnumValues lists the labels of an enum type in declaration order.
func EnumValues[E SQLTyper]() []E {
	var zero E
	t := zero.SQLType()
	if t.enum == nil {
		return nil
	}
	values := make([]E, len(t.enum.labels))
	for i, l := range t.enum.labels {
		reflect.ValueOf(&values[i]).Elem().SetString(l)
	}
	return values
}

// Codec converts between a Go type and what the driver takes and returns. Decode gets one form on every database: a
// decimal as its text, text as string, bytes as []byte. A Scan method of the type gets what the driver gave, unchanged:
// a decimal is string from PostgreSQL, []byte from MySQL, and int64, float64 or string on SQLite.
type Codec[T any] struct {
	Encode func(v T) (driver.Value, error)
	Decode func(src any) (T, error)
}

// RegisterType records the SQL type of a Go type that cannot have methods added to it. At most one codec may be
// passed; passing more panics with ErrDefinition. It panics when a statement has been rendered with this type, and
// only then: package variables with MustCompileSelect run before init, so register in the init of a package that the
// models import.
func RegisterType[T any](t SQLType, codec ...Codec[T]) {
	if len(codec) > 1 {
		panic(badDefinition("RegisterType", "%s accepts at most one codec, got %d", reflect.TypeFor[T](), len(codec)))
	}
	r := t.record(reflect.TypeFor[T]())
	if len(codec) == 1 {
		c := codec[0]
		r.Encode = func(v any) (any, error) { return c.Encode(v.(T)) }
		r.Decode = func(src any) (any, error) { return c.Decode(src) }
	}
	if !ir.Register(r) {
		panic(badDefinition("RegisterType", "%s was already used by a compiled query; register it in the init of a package that the models import", r.Go))
	}
}
