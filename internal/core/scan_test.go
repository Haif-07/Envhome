package core

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPathDiagnostics(t *testing.T) {
	d := t.TempDir()
	entries := CheckPaths(d + ":" + d + ":" + filepath.Join(d, "missing") + ":")
	if len(entries) != 4 || !entries[0].Exists || entries[0].Duplicate || !entries[1].Duplicate || entries[2].Exists || !entries[3].Empty {
		t.Fatalf("diagnostics: %#v", entries)
	}
}

func TestEnvironmentScanReadsConfigurationWithoutProcessEnvironment(t *testing.T) {
	home := t.TempDir()
	rc := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(rc, []byte("export JAVA_HOME='/old/jdk'\nexport API_TOKEN='test-secret'\nexport NODE_HOME=\"$HOME/node\"\n"), 0600); err != nil {
		t.Fatal(err)
	}
	store := NewStore(home)
	if err := os.MkdirAll(store.Root(), 0700); err != nil {
		t.Fatal(err)
	}
	cfg := ManagedConfig{Variables: map[string]string{"JAVA_HOME": "/new/jdk"}, Paths: []string{filepath.Join(home, "bin")}}
	data, err := json.Marshal(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.ConfigPath(), data, 0600); err != nil {
		t.Fatal(err)
	}
	scanner := &Scanner{Home: home, Env: []string{"DIAGNOSTIC_ONLY=ignore-me", "PATH=/runtime/only"}}
	vars, paths, _ := scanner.scanEnvironment()
	if len(vars) != 3 || len(paths) != 1 || paths[0].Path != cfg.Paths[0] {
		t.Fatalf("scan: %#v, %#v", vars, paths)
	}
	for _, v := range vars {
		if strings.HasPrefix(v.ID, "process:") || v.Name == "DIAGNOSTIC_ONLY" {
			t.Fatal("process environment still scanned")
		}
		if v.Name == "JAVA_HOME" && (v.Value != "/new/jdk" || v.Source != store.ScriptPath() || !v.Managed) {
			t.Fatal("saved setting duplicated or lost")
		}
		if v.Name == "NODE_HOME" && v.Literal {
			t.Fatal("expression marked literal")
		}
	}
}

func TestLiteralAssignmentsDoNotAcceptShellExpressions(t *testing.T) {
	vars := ParseAssignments("A='/path with spaces'\nB=\"/plain/path\"\nC=/plain/path\nD=\"$HOME/bin\"\nE='a' 'b'\nF=$(echo value)\nG=''\n", "/test/.zshrc")
	want := []bool{true, true, true, false, false, false, true}
	if len(vars) != len(want) {
		t.Fatal("assignments missing")
	}
	for i, v := range vars {
		if v.Literal != want[i] {
			t.Fatalf("assignment %s literal=%v", v.Name, v.Literal)
		}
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
