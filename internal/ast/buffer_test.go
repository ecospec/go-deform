package ast

import (
	"io"
	"strings"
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

func TestWriter_RejectsNilAndNUL(t *testing.T) {
	var w Writer
	w.Append(nil)
	if w.err == nil || !strings.Contains(w.err.Error(), "nil") {
		t.Fatalf("expected nil AST node error, got %v", w.err)
	}

	var w2 Writer
	w2.quoteChar = '"'
	w2.WriteQuoted('"', "bad\x00ident")
	if w2.err == nil || !strings.Contains(w2.err.Error(), "NUL") {
		t.Fatalf("expected NUL byte error, got %v", w2.err)
	}
}

func TestWriter_ValidatedFastPathsAndJSONPathInto(t *testing.T) {
	w := &Writer{quoteChar: '"', identityQualifier: true}
	w.WriteValidatedQuoted('"', `users"v2`)
	w.WriteString(" | ")
	w.WriteValidatedIdent("orders")
	w.WriteString(" | ")
	w.WritePreQuoted("raw", `"raw_q"`, "`raw_b`")
	if w.err != nil || string(w.buf) != `"users""v2" | "orders" | "raw_q"` {
		t.Fatalf("validated double-quote writer = %q err=%v", string(w.buf), w.err)
	}

	wFast := &Writer{quoteChar: '"', identityQualifier: true, SchemaOverride: "tenant"}
	wFast.WriteTableIdentFast(TableIdent{Schema: "auth", Name: "users", Alias: "u"}, `"auth"`, "`auth`", `"users"`, "`users`", `"u"`, "`u`")
	wFast.WriteString(" | ")
	wFast.WriteTableIdentFast(TableIdent{Schema: "auth", Name: "users", SchemaExplicit: true}, `"auth"`, "`auth`", `"users"`, "`users`", "", "")
	if wFast.err != nil || string(wFast.buf) != `"tenant"."users" AS "u" | "auth"."users"` {
		t.Fatalf("WriteTableIdentFast = %q err=%v", string(wFast.buf), wFast.err)
	}

	var buf [8]string
	parts, err := JSONPathPartsInto("$.a.b.c.d.e.f.g.h", JSONText, &buf)
	if err != nil || len(parts) != 8 || parts[0] != "a" || parts[7] != "h" {
		t.Fatalf("JSONPathPartsInto(8) = %v err=%v", parts, err)
	}
	deepParts, err := JSONPathPartsInto("$.p1.p2.p3.p4.p5.p6.p7.p8.p9", JSONInt, &buf)
	if err != nil || len(deepParts) != 9 || deepParts[8] != "p9" {
		t.Fatalf("JSONPathPartsInto(9) = %v err=%v", deepParts, err)
	}
	if err := ValidateJSONPath("$.bad'seg", JSONText); err == nil {
		t.Fatal("ValidateJSONPath accepted quote in segment")
	}

	allocs := testing.AllocsPerRun(50, func() {
		var stack [8]string
		p, err := JSONPathPartsInto("$.user.profile.tier", JSONText, &stack)
		if err != nil || len(p) != 3 || p[0] != "user" {
			t.Fatal("unexpected JSONPathPartsInto result")
		}
		if err := ValidateJSONPath("$.user.profile.tier", JSONText); err != nil {
			t.Fatal("unexpected ValidateJSONPath error")
		}
	})
	if allocs != 0 {
		t.Fatalf("JSONPathPartsInto/ValidateJSONPath allocs = %v, want 0", allocs)
	}
}
