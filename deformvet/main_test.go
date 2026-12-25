package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func buildVetBin(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "deformvet")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build deformvet failed: %v\n%s", err, out)
	}
	return bin
}

func TestDeformvetBuildsAndReportsFlags(t *testing.T) {
	bin := buildVetBin(t)
	vOut, err := exec.Command(bin, "-V=full").CombinedOutput()
	if err != nil || !strings.Contains(string(vOut), "deformvet version devel buildID=") {
		t.Fatalf("-V=full = %q, %v", vOut, err)
	}
	fOut, err := exec.Command(bin, "-flags").CombinedOutput()
	if err != nil || strings.TrimSpace(string(fOut)) != "[]" {
		t.Fatalf("-flags = %q, %v", fOut, err)
	}
}

func TestDeformvetAnalyzers(t *testing.T) {
	bin := buildVetBin(t)
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	repoRoot := filepath.Dir(wd)

	tmp := t.TempDir()
	goMod := "module example.com/vetfixture\n\ngo 1.27\n\nrequire github.com/ecospec/go-deform v0.0.0\n\nreplace github.com/ecospec/go-deform => " + filepath.ToSlash(repoRoot) + "\n"
	if err := os.WriteFile(filepath.Join(tmp, "go.mod"), []byte(goMod), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Clean code (including Row.Nullable, Row.SetErr in an if, and WithExecutor(WrapSQLTx(...)) inside WithinTx) MUST pass 0 errors.
	cleanDir := filepath.Join(tmp, "cleanpkg")
	if err := os.MkdirAll(cleanDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cleanSrc := `package cleanpkg

import (
	"context"
	"database/sql"
	"errors"

	"github.com/ecospec/go-deform"
)

type UsersTable struct {
	deform.Meta ` + "`table:\"users\"`" + `
	ID          deform.Col[int64]      ` + "`db:\"id,pk,auto\"`" + `
	Amount      deform.Col[string]     ` + "`db:\"amount,pg:numeric(12,2),mysql:decimal(12,2)\"`" + `
	Note        deform.NullCol[string] ` + "`db:\"note\"`" + `
	EmailUq     deform.Unique          ` + "`name:\"uq_users_amount\"`" + `
}

func (t UsersTable) DefineTable(d *deform.TableDef) {
	d.Unique(t.EmailUq, t.Amount)
}

var Users = deform.NewTable(UsersTable{})

func ReadValid(r *deform.Row) string {
	id := r.Get(Users.ID)
	amt := r.Get(Users.Amount)
	_ = r.Nullable(Users.ID, func(inner *deform.Row) *string {
		return inner.Get(Users.Note)
	})
	if id < 0 {
		r.SetErr(errors.New("negative id"))
	}
	return amt
}

func RunValidTx(outerCtx context.Context, db *deform.Client, rawTx *sql.Tx) error {
	return db.WithinTx(outerCtx, func(txCtx context.Context) error {
		txBound := db.WithExecutor(deform.WrapSQLTx(rawTx))
		_, err := txBound.Select(ReadValid).From(Users).All(outerCtx)
		if err != nil {
			return err
		}
		_, err = db.Select(ReadValid).From(Users).All(txCtx)
		return err
	})
}
`
	if err := os.WriteFile(filepath.Join(cleanDir, "clean.go"), []byte(cleanSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	buildClean := exec.Command("go", "build", "./cleanpkg")
	buildClean.Dir = tmp
	if out, err := buildClean.CombinedOutput(); err != nil {
		t.Fatalf("cleanpkg build failed: %v\n%s", err, out)
	}
	vetClean := exec.Command("go", "vet", "-vettool="+bin, "./cleanpkg")
	vetClean.Dir = tmp
	if out, err := vetClean.CombinedOutput(); err != nil {
		t.Fatalf("expected cleanpkg to pass deformvet with 0 diagnostics, got: %v\n%s", err, out)
	}

	// 2. Bad package exercising rowbranch (if, early return, &&), modeltag (missing name:, postgres: typo), outerctx, definetable.
	badDir := filepath.Join(tmp, "badpkg")
	if err := os.MkdirAll(badDir, 0o755); err != nil {
		t.Fatal(err)
	}
	badSrc := `package badpkg

import (
	"context"

	"github.com/ecospec/go-deform"
)

type BadModel struct {
	deform.Meta ` + "`table:\"bad_items\"`" + `
	ID          deform.Col[int64]  ` + "`db:\"id,pk\"`" + `
	Price       deform.Col[string] ` + "`db:\"price,postgres:numeric(10,2)\"`" + `
	MissingName deform.Index
}

func (t BadModel) DefineTables(d *deform.TableDef) {}

var Bad = deform.NewTable(BadModel{})

func ReadEarlyReturn(r *deform.Row) string {
	id := r.Get(Bad.ID)
	if id == 0 {
		return ""
	}
	return r.Get(Bad.Price)
}

func RunBad(outerCtx context.Context, db *deform.Client) error {
	_ = db.Select(func(r *deform.Row) string {
		if r.Get(Bad.ID) > 0 {
			return r.Get(Bad.Price)
		}
		return ""
	}).From(Bad)

	_ = db.Select(func(r *deform.Row) bool {
		return r.Get(Bad.ID) > 0 && r.Get(Bad.Price) != ""
	}).From(Bad)

	return db.WithinTx(outerCtx, func(txCtx context.Context) error {
		_, err := db.SelectCol(Bad.ID).From(Bad).All(outerCtx)
		return err
	})
}
`
	if err := os.WriteFile(filepath.Join(badDir, "bad.go"), []byte(badSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	buildBad := exec.Command("go", "build", "./badpkg")
	buildBad.Dir = tmp
	if out, err := buildBad.CombinedOutput(); err != nil {
		t.Fatalf("badpkg build failed: %v\n%s", err, out)
	}
	vetBad := exec.Command("go", "vet", "-vettool="+bin, "./badpkg")
	vetBad.Dir = tmp
	outBytes, err := vetBad.CombinedOutput()
	if err == nil {
		t.Fatalf("expected deformvet to report errors on badpkg, but it succeeded")
	}
	out := string(outBytes)
	for _, want := range []string{
		`modeltag: unknown db tag option "postgres:numeric(10,2)" on field Price`,
		`modeltag: handle field MissingName (Index) is missing a name:"..." struct tag`,
		`definetable: nobody calls DefineTables`,
		`rowbranch: Row.Get must not run conditionally`,
		`outerctx: this context does not come from the function given to WithinTx`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("deformvet output missing %q:\n%s", want, out)
		}
	}
}
