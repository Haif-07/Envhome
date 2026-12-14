package core

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectStatusNULRecords(t *testing.T) {
	var p Project
	parseProjectStatus(&p, []byte("# branch.head feature\x00# branch.upstream origin/feature\x00# branch.ab +3 -2\x002 R. N... 100644 100644 100644 abc def R100 new\x00? original\nname\x001 .M x\x00? untracked\nfile\x00u UU conflict\x00"))
	if p.Branch != "feature" || !p.HasUpstream || p.Ahead != 3 || p.Behind != 2 || p.Changes != 4 {
		t.Fatalf("incorrect state: %+v", p)
	}
	for _, test := range []struct{ data, branch string }{{"# branch.head (detached)\x00", "游离 HEAD"}, {"# branch.oid (initial)\x00# branch.head main\x00", "main"}, {"", "未初始化"}} {
		var p Project
		parseProjectStatus(&p, []byte(test.data))
		if p.Branch != test.branch || p.HasUpstream {
			t.Fatalf("unexpected branch: %+v", p)
		}
	}
}

func TestProjectDiscoveryBoundsAndDeduplication(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"one/.git", "group/worktree", "node_modules/ignored/.git", ".hidden/ignored/.git", "a/b/c/d/too-deep/.git"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "group/worktree/.git"), []byte("gitdir: elsewhere"), 0600); err != nil {
		t.Fatal(err)
	}
	scanner := &ProjectScanner{command: func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if name != "/usr/bin/git" || !strings.Contains(strings.Join(args, " "), "core.fsmonitor=false") {
			t.Errorf("unsafe command %s %q", name, args)
		}
		if args[len(args)-1] == "--format=%ct" {
			return []byte("1734000000\n"), nil
		}
		return []byte("# branch.head main\x00"), nil
	}}
	projects, warnings := scanner.Scan(context.Background(), []string{root, filepath.Join(root, "one")})
	if len(projects) != 2 || len(warnings) != 0 {
		t.Fatalf("discovery: %+v, %v", projects, warnings)
	}
	if projects[0].LastCommit.IsZero() {
		t.Fatal("commit missing")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	projects, _ = scanner.Scan(ctx, []string{root})
	if len(projects) != 0 {
		t.Fatal("canceled discovery scanned repositories")
	}
	_, warnings = scanner.Scan(context.Background(), []string{filepath.Join(root, "missing")})
	if len(warnings) == 0 {
		t.Fatal("inaccessible root must be explained")
	}
}

func TestProjectScannerReadsRealRepositoryWithoutWriting(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", root}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
	}
	run("init", "-b", "main")
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("first"), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "file.txt")
	run("-c", "user.name=Test", "-c", "user.email=test@example.invalid", "commit", "-m", "fixture")
	if err := os.WriteFile(filepath.Join(root, "file.txt"), []byte("changed"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "untracked\nfile.txt"), []byte("extra"), 0600); err != nil {
		t.Fatal(err)
	}
	index := filepath.Join(root, ".git/index")
	before, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	items, warnings := (&ProjectScanner{}).Scan(ctx, []string{root})
	if len(items) != 1 || items[0].Changes != 2 || items[0].Branch != "main" || items[0].HasUpstream || items[0].LastCommit.IsZero() || items[0].Error != "" || len(warnings) != 0 {
		t.Fatalf("real scan: %+v %v", items, warnings)
	}
	after, err := os.ReadFile(index)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("read changed Git index")
	}
}
