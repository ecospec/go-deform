package deform_test

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// documentedPackages maps each public package to the directory that documents it.
var documentedPackages = map[string]string{
	".":                "docs",
	"dialect":          "docs",
	"dialect/mysql":    "docs",
	"dialect/postgres": "docs",
	"dialect/sqlite":   "docs",
	"deformtest":       "docs",
	"driver/pgx":       "docs",
	"otel":             "docs",
	"fn":               "docs/fn",
	"pg":               "docs/pg",
	"my":               "docs/my",
	"lite":             "docs/lite",
}

// TestDocsCoverPublicAPI fails when an exported declaration is missing from the
// documentation or is documented with an outdated signature.
func TestDocsCoverPublicAPI(t *testing.T) {
	for pkg, dir := range documentedPackages {
		docs := readMarkdown(t, dir)
		for _, sig := range exportedAPI(t, pkg) {
			if !strings.Contains(docs, sig+"\n") {
				t.Errorf("package %s: %s/*.md is missing this signature:\n%s", pkg, dir, sig)
			}
		}
	}
}

func readMarkdown(t *testing.T, dir string) string {
	t.Helper()
	var text strings.Builder
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || entry.IsDir() || filepath.Ext(path) != ".md" {
			return err
		}
		data, err := os.ReadFile(path)
		text.Write(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return text.String()
}

// exportedAPI returns one normalized line per exported declaration in dir.
func exportedAPI(t *testing.T, dir string) []string {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	var api []string
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			switch decl := decl.(type) {
			case *ast.FuncDecl:
				if sig := funcSignature(fset, decl); sig != "" {
					api = append(api, sig)
				}
			case *ast.GenDecl:
				api = append(api, declSignatures(fset, decl)...)
			}
		}
	}
	return api
}

func isIRBridge(name string) bool {
	return strings.HasPrefix(name, "IR")
}

func funcSignature(fset *token.FileSet, decl *ast.FuncDecl) string {
	if !decl.Name.IsExported() || isIRBridge(decl.Name.Name) {
		return ""
	}
	if decl.Recv != nil {
		recv := receiverName(decl.Recv.List[0].Type)
		if !ast.IsExported(recv) {
			return ""
		}
	}
	return normalize(fset, &ast.FuncDecl{Recv: decl.Recv, Name: decl.Name, Type: decl.Type})
}

func receiverName(expr ast.Expr) string {
	switch expr := expr.(type) {
	case *ast.StarExpr:
		return receiverName(expr.X)
	case *ast.IndexExpr:
		return receiverName(expr.X)
	case *ast.IndexListExpr:
		return receiverName(expr.X)
	case *ast.Ident:
		return expr.Name
	}
	return ""
}

func declSignatures(fset *token.FileSet, decl *ast.GenDecl) []string {
	var out []string
	for _, spec := range decl.Specs {
		switch spec := spec.(type) {
		case *ast.TypeSpec:
			if spec.Name.IsExported() && !isIRBridge(spec.Name.Name) {
				out = append(out, typeSignature(fset, spec))
			}
		case *ast.ValueSpec:
			for i, name := range spec.Names {
				if !name.IsExported() || isIRBridge(name.Name) {
					continue
				}
				sig := decl.Tok.String() + " " + name.Name
				if i < len(spec.Values) {
					if value, ok := spec.Values[i].(*ast.BasicLit); ok {
						sig += " = " + value.Value
					}
				}
				out = append(out, sig)
			}
		}
	}
	return out
}

// typeSignature lists exported fields and non-bridge methods only.
func typeSignature(fset *token.FileSet, spec *ast.TypeSpec) string {
	short := *spec
	short.Doc, short.Comment = nil, nil
	var members *ast.FieldList
	switch typ := spec.Type.(type) {
	case *ast.StructType:
		members = typ.Fields
		short.Type = &ast.Ident{Name: "struct"}
	case *ast.InterfaceType:
		members = typ.Methods
		short.Type = &ast.Ident{Name: "interface"}
	default:
		return "type " + normalize(fset, &short)
	}
	var visible []string
	for _, field := range members.List {
		typ := normalize(fset, field.Type)
		if len(field.Names) == 0 {
			if ast.IsExported(receiverName(field.Type)) {
				visible = append(visible, typ)
			}
			continue
		}
		for _, name := range field.Names {
			if name.IsExported() && !isIRBridge(name.Name) {
				if _, method := field.Type.(*ast.FuncType); method {
					visible = append(visible, name.Name+strings.TrimPrefix(typ, "func"))
				} else {
					visible = append(visible, name.Name+" "+typ)
				}
			}
		}
	}
	sig := "type " + normalize(fset, &short)
	if len(visible) > 0 {
		sig += " { " + strings.Join(visible, "; ") + " }"
	}
	return sig
}

func normalize(fset *token.FileSet, node any) string {
	var buf bytes.Buffer
	if err := printer.Fprint(&buf, fset, node); err != nil {
		return err.Error()
	}
	text := strings.Join(strings.Fields(buf.String()), " ")
	return strings.NewReplacer("deform.", "", "( ", "(", ", )", ")").Replace(text)
}
