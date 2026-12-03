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
		if cap(w.buf) > 65536 || len(w.buf) != 0 || w.args != nil || w.SchemaOverride != "" {
			t.Fatalf("writer retained query state at capacity %d: %+v", capacity, w)
		}
		if capacity <= 65536 && cap(w.buf) != capacity {
			t.Fatalf("discarded reusable buffer of capacity %d", capacity)
		}
	}
}
