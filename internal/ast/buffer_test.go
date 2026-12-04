package ast

import (
	"io"
	"testing"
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
