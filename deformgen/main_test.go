package main

import (
	"database/sql"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "modernc.org/sqlite"
)

func TestDeformgenSQLiteAndNoOverwrite(t *testing.T) {
	dir := t.TempDir()
	dbPath := filepath.Join(dir, "sample.db")
	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.Exec(`
		CREATE TABLE orders (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			code TEXT NOT NULL UNIQUE,
			amount INTEGER NOT NULL CHECK (amount >= 0),
			note TEXT,
			created_at TEXT NOT NULL DEFAULT (CURRENT_TIMESTAMP)
		);
		CREATE INDEX idx_orders_created ON orders (created_at);
	`)
	if err != nil {
		t.Fatal(err)
	}

	outPath := filepath.Join(dir, "models.go")
	if err := run("sqlite", "", outPath, "models", dbPath); err != nil {
		t.Fatalf("run sqlite: %v", err)
	}
	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{
		"type OrdersRow struct",
		"type OrdersTable struct",
		`table:"orders"`,
		`db:"id,pk,auto"`,
		"NullCol[string]",
		"d.Check(",
		"TODO: review",
		"var Orders = deform.NewTable(OrdersTable{})",
		"func ReadOrders(r *deform.Row) OrdersRow",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("generated code missing %q:\n%s", want, text)
		}
	}

	// Refuse overwriting existing file.
	if err := run("sqlite", "", outPath, "models", dbPath); err == nil {
		t.Fatal("expected error when output file already exists")
	}
}
