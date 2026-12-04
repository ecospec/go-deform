package ast

import (
	"io"
	"testing"
	"unique"
)

var _ io.ByteWriter = (*Writer)(nil)

func TestWriter_BufferRetention(t *testing.T) {
	for _, capacity := range []int{256, 65536, 65537} {
		w := &Writer{buf: make([]byte, 1, capacity), args: []any{"release"}, SchemaOverride: "tenant"}
		w.release()
		if cap(w.buf) > 65536 || len(w.buf) != 0 || len(w.args) != 0 || w.SchemaOverride != "" {
			t.Fatalf("writer retained query state at capacity %d: %+v", capacity, w)
		}
		if capacity <= 65536 && cap(w.buf) != capacity {
			t.Fatalf("discarded reusable buffer of capacity %d", capacity)
		}
	}
}

// Arguments are pooled scratch space, so callers must receive an unaliased copy.
func TestCompile_ArgsAreNotSharedWithPool(t *testing.T) {
	node := func(v any) Node { return NodeFunc(func(w *Writer) error { w.args = append(w.args, v); return nil }) }
	_, first, _ := Compile(nil, node("a"))
	_, second, _ := Compile(nil, node("b"))
	if len(first) != 1 || first[0] != "a" || len(second) != 1 || second[0] != "b" {
		t.Fatalf("argument slices alias pooled storage: %v %v", first, second)
	}
	if _, none, _ := Compile(nil, NodeFunc(func(*Writer) error { return nil })); none != nil {
		t.Fatalf("no-argument compile returned %v, want nil", none)
	}
}

func TestQuoteIdentAndDollarPlaceholder(t *testing.T) {
	if got := QuoteIdent('"', "users"); got != `"users"` {
		t.Fatalf("QuoteIdent plain = %q", got)
	}
	if got := QuoteIdent('"', `a"b"c`); got != `"a""b""c"` {
		t.Fatalf("QuoteIdent escaped double = %q", got)
	}
	if got := QuoteIdent('`', "a`b"); got != "`a``b`" {
		t.Fatalf("QuoteIdent escaped backtick = %q", got)
	}
	var w Writer
	for _, tc := range []struct {
		idx  int
		want string
	}{{0, "$0"}, {1, "$1"}, {64, "$64"}, {65, "$65"}, {120, "$120"}} {
		w.buf = w.buf[:0]
		WriteDollarPlaceholder(&w, tc.idx)
		if string(w.buf) != tc.want {
			t.Fatalf("WriteDollarPlaceholder(%d) = %q, want %q", tc.idx, string(w.buf), tc.want)
		}
	}
}

func TestWriteColumnRefFast_ScopeCollisionRestored(t *testing.T) {
	w := &Writer{quoteChar: '"', identityQualifier: true}
	auth := TableIdent{Schema: "auth", Name: "users"}
	audit := TableIdent{Schema: "audit", Name: "users"}
	authH := unique.Make(auth)
	auditH := unique.Make(audit)

	outer := w.PushScope()
	w.RegisterTable(auth)
	w.WriteColumnRefFast(auth, authH, "id", `"id"`, "`id`")
	w.WriteString(" | ")

	inner := w.PushScope()
	w.RegisterTable(audit)
	w.WriteColumnRefFast(auth, authH, "id", `"id"`, "`id`")
	w.WriteString(", ")
	w.WriteColumnRefFast(audit, auditH, "id", `"id"`, "`id`")
	w.PopScope(inner)

	w.WriteString(" | ")
	w.WriteColumnRefFast(auth, authH, "name", `"name"`, "`name`")
	w.PopScope(outer)

	want := `"users"."id" | "auth"."users"."id", "audit"."users"."id" | "users"."name"`
	if string(w.buf) != want {
		t.Fatalf("got %q, want %q", string(w.buf), want)
	}
}
