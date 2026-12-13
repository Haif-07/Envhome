package core

import (
	"os"
	"path/filepath"
	"testing"
)

func TestPathDiagnostics(t *testing.T) {
	d := t.TempDir()
	entries := CheckPaths(d + ":" + d + ":" + filepath.Join(d, "missing") + ":")
	if len(entries) != 4 || !entries[0].Exists || entries[0].Duplicate || !entries[1].Duplicate || entries[2].Exists || !entries[3].Empty {
		t.Fatalf("diagnostics: %#v", entries)
	}
}

func TestShellAssignmentsRemainStatic(t *testing.T) {
	marker := filepath.Join(t.TempDir(), "not-created")
	vars := ParseAssignments("# comment\nexport JAVA_HOME='/test/jdk'\nTOKEN=\"literal\"\nDYNAMIC=$(touch "+marker+")\n", "/test/.zshrc")
	if len(vars) != 3 || vars[0].Value != "/test/jdk" || vars[1].Value != "literal" || vars[0].Source != "/test/.zshrc:2" {
		t.Fatalf("assignments: %#v", vars)
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("executed shell configuration")
	}
}

func TestLaunchdDisabledState(t *testing.T) {
	got := parseDisabled(`disabled services = { "com.test.disabled" => true "com.test.enabled" => false }`)
	if !got["com.test.disabled"] || got["com.test.enabled"] || len(got) != 2 {
		t.Fatalf("disabled: %#v", got)
	}
}
