package core

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestConfigPreviewApplyUndoPreservesExistingShell(t *testing.T) {
	home := t.TempDir()
	store := NewStore(home)
	rc := filepath.Join(home, ".zshrc")
	original := []byte("# My configuration\nexport EXISTING='unchanged'\n")
	if err := os.WriteFile(rc, original, 0644); err != nil {
		t.Fatal(err)
	}
	cfg := ManagedConfig{Variables: map[string]string{"JAVA_HOME": "/test/jdk"}, Paths: []string{filepath.Join(home, "bin")}}
	change, err := store.PlanConfig(cfg, "", "设置变量 JAVA_HOME")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Root()); !os.IsNotExist(err) {
		t.Fatal("preview created a configuration directory")
	}
	if data, _ := os.ReadFile(rc); !bytes.Equal(data, original) {
		t.Fatal("preview changed the shell file")
	}
	if err := store.Apply(change); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(rc)
	if !bytes.HasPrefix(data, original) {
		t.Fatal("original shell contents were rewritten")
	}
	loaded, err := store.LoadConfig()
	if err != nil || loaded.Variables["JAVA_HOME"] != "/test/jdk" {
		t.Fatalf("load: %#v, %v", loaded, err)
	}
	history := store.History()
	if len(history) != 1 || history[0].Status != "已应用" {
		t.Fatalf("history: %#v", history)
	}
	if err := store.Undo(history[0]); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(rc)
	if !bytes.Equal(data, original) {
		t.Fatal("undo did not restore the original bytes")
	}
	if _, err := os.Stat(store.ConfigPath()); !os.IsNotExist(err) {
		t.Fatal("undo did not remove the newly created config")
	}
	if st, _ := os.Stat(rc); st.Mode().Perm() != 0644 {
		t.Fatal("file mode was changed")
	}
}

func TestApplyRejectsExternalModificationBeforeAnyWrite(t *testing.T) {
	home := t.TempDir()
	store := NewStore(home)
	rc := filepath.Join(home, ".zshrc")
	_ = os.WriteFile(rc, []byte("before\n"), 0600)
	change, err := store.PlanConfig(ManagedConfig{Variables: map[string]string{"TEST": "value"}}, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(rc, []byte("external edit\n"), 0600)
	if err := store.Apply(change); err == nil {
		t.Fatal("applied a stale preview")
	}
	if _, err := os.Stat(store.ConfigPath()); !os.IsNotExist(err) {
		t.Fatal("wrote one file before validating all files")
	}
}

func TestUndoRejectsExternalModification(t *testing.T) {
	home := t.TempDir()
	store := NewStore(home)
	c, err := store.PlanConfig(ManagedConfig{Variables: map[string]string{"TEST": "value"}}, "", "test")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Apply(c); err != nil {
		t.Fatal(err)
	}
	rc := filepath.Join(home, ".zshrc")
	_ = os.WriteFile(rc, []byte("later change\n"), 0600)
	if err := store.Undo(store.History()[0]); err == nil {
		t.Fatal("overwrote a later user edit")
	}
	data, _ := os.ReadFile(rc)
	if string(data) != "later change\n" {
		t.Fatal("changed the externally edited file")
	}
}

func TestRenderedZshQuotesValuesAndDoesNotExecuteThem(t *testing.T) {
	home := t.TempDir()
	marker := filepath.Join(home, "must-not-exist")
	value := "space ' quote $(touch " + marker + ") `touch " + marker + "`\nsecond line"
	script := RenderScript(ManagedConfig{Variables: map[string]string{"ENVHOME_TEST": value}, Paths: []string{filepath.Join(home, "one"), filepath.Join(home, "two")}})
	p := filepath.Join(home, "env.zsh")
	_ = os.WriteFile(p, []byte(script), 0600)
	command := "source \"$1\"; source \"$1\"; printf '%s\\0' \"$ENVHOME_TEST\"; printf '%s\\0' \"${path[@]}\""
	out, err := Run(context.Background(), "/bin/zsh", "-f", "-c", command, "envhome-test", p)
	if err != nil {
		t.Fatalf("zsh: %v, %s", err, out)
	}
	parts := bytes.Split(out, []byte{0})
	if string(parts[0]) != value {
		t.Fatalf("quoted value was not preserved: %q", parts[0])
	}
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("a literal value was evaluated as a command")
	}
	if string(parts[1]) != filepath.Join(home, "one") || string(parts[2]) != filepath.Join(home, "two") {
		t.Fatalf("PATH order: %q", parts[1:3])
	}
	for _, p := range []string{filepath.Join(home, "one"), filepath.Join(home, "two")} {
		count := 0
		for _, part := range parts[1:] {
			if string(part) == p {
				count++
			}
		}
		if count != 1 {
			t.Fatalf("path %s appeared %d times", p, count)
		}
	}
}

func TestHookIsSingleAndMalformedHookRejected(t *testing.T) {
	first, err := replaceHook("# user's setup\n", "/test/env.zsh")
	if err != nil {
		t.Fatal(err)
	}
	second, err := replaceHook(first, "/test/env.zsh")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(second, hookStart) != 1 || !strings.Contains(second, "# user's setup") {
		t.Fatal("hook duplicated or erased user configuration")
	}
	if first != second {
		t.Fatal("saving identical config changed the hook")
	}
	if _, err := replaceHook(hookStart+"\nbroken", "/test/env.zsh"); err == nil {
		t.Fatal("accepted a malformed managed block")
	}
}

func TestValidationRejectsInvalidVariableAndPath(t *testing.T) {
	for _, cfg := range []ManagedConfig{{Variables: map[string]string{"BAD;NAME": "value"}}, {Paths: []string{"relative/path"}}, {Paths: []string{"/tmp/a:b"}}} {
		if ValidateConfig(cfg) == nil {
			t.Fatalf("accepted invalid config: %#v", cfg)
		}
	}
}

func TestStartupOperationRejectsGlobalItem(t *testing.T) {
	err := NewStore(t.TempDir()).ToggleStartup(context.Background(), Startup{Editable: true, Path: "/Library/LaunchDaemons/test.plist", Label: "test"}, false)
	if err == nil {
		t.Fatal("allowed a global operation")
	}
}
