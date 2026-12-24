package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestDeformvetBuildsAndReportsFlags(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "deformvet")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build deformvet failed: %v\n%s", err, out)
	}
	vOut, err := exec.Command(bin, "-V=full").CombinedOutput()
	if err != nil || !strings.Contains(string(vOut), "deformvet version devel buildID=") {
		t.Fatalf("-V=full = %q, %v", vOut, err)
	}
	fOut, err := exec.Command(bin, "-flags").CombinedOutput()
	if err != nil || strings.TrimSpace(string(fOut)) != "[]" {
		t.Fatalf("-flags = %q, %v", fOut, err)
	}
}
