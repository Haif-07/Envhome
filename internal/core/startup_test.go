package core

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func startupFixture(t *testing.T) (*Store, Startup, []byte) {
	t.Helper()
	s := NewStore(t.TempDir())
	root := filepath.Join(s.Home, "Library/LaunchAgents")
	if err := os.MkdirAll(root, 0700); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(root, "dev.envhome.test.plist")
	data := []byte("test fixture configuration\n")
	if err := os.WriteFile(p, data, 0644); err != nil {
		t.Fatal(err)
	}
	item := Startup{ID: p, Name: "Envhome test", Label: "dev.envhome.test", Path: p, Domain: fmt.Sprintf("gui/%d", os.Getuid()), Status: "运行中", Enabled: true, EnabledKnown: true, Editable: true}
	return s, item, data
}

func TestStartupRemovalBackupAndRestoreWithoutSystemChanges(t *testing.T) {
	s, item, original := startupFixture(t)
	var commands []string
	s.command = func(_ context.Context, name string, args ...string) ([]byte, error) {
		if strings.HasSuffix(name, "plutil") {
			return []byte(item.Label), nil
		}
		commands = append(commands, strings.Join(args, " "))
		return nil, nil
	}
	if err := s.RemoveStartup(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(item.Path); !os.IsNotExist(err) {
		t.Fatal("startup file not removed")
	}
	h := s.History()
	if len(h) != 1 || h[0].Status != "已应用" || !bytes.Equal(h[0].Files[0].Before, original) {
		t.Fatalf("backup: %#v", h)
	}
	if err := s.Undo(h[0]); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(item.Path)
	if !bytes.Equal(data, original) {
		t.Fatal("restore changed original bytes")
	}
	if len(commands) != 4 || !strings.HasPrefix(commands[0], "disable ") || !strings.HasPrefix(commands[1], "bootout ") || !strings.HasPrefix(commands[2], "enable ") || !strings.HasPrefix(commands[3], "bootstrap ") {
		t.Fatalf("lifecycle: %q", commands)
	}
}

func TestStartupRemovalDoesNotDeleteIfStopFails(t *testing.T) {
	s, item, original := startupFixture(t)
	s.command = func(_ context.Context, name string, args ...string) ([]byte, error) {
		if strings.HasSuffix(name, "plutil") {
			return []byte(item.Label), nil
		}
		if args[0] == "bootout" {
			return nil, errors.New("stop failed")
		}
		return nil, nil
	}
	if s.RemoveStartup(context.Background(), item) == nil {
		t.Fatal("stop failure not reported")
	}
	data, _ := os.ReadFile(item.Path)
	if !bytes.Equal(data, original) {
		t.Fatal("removed configuration despite stop failure")
	}
	h := s.History()
	if len(h) != 1 || h[0].Status != "需要检查" {
		t.Fatalf("missing partial-failure record: %#v", h)
	}
}

func TestStartupRestoreRejectsReplacementFile(t *testing.T) {
	s, item, _ := startupFixture(t)
	s.command = func(_ context.Context, name string, args ...string) ([]byte, error) {
		if strings.HasSuffix(name, "plutil") {
			return []byte(item.Label), nil
		}
		return nil, nil
	}
	if err := s.RemoveStartup(context.Background(), item); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(item.Path, []byte("replacement"), 0600)
	if s.Undo(s.History()[0]) == nil {
		t.Fatal("overwrote a replacement startup file")
	}
	data, _ := os.ReadFile(item.Path)
	if string(data) != "replacement" {
		t.Fatal("replacement changed")
	}
}
