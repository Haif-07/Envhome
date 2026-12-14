package core

import (
	"os"
	"testing"
	"time"
)

func TestGitHubDemoIsIndependentAndNeverWritesStars(t *testing.T) {
	s := GitHubDemo(time.Now())
	if !s.Demo || s.Connected || len(s.Days) != 364 || len(s.PRs) != 3 || len(s.Issues) != 2 || len(s.Actions) != 3 || len(s.Repos) != 3 {
		t.Fatal("incomplete demo")
	}
	store := NewStore(t.TempDir())
	s.Connected = true
	if err := store.RecordStars(&s); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(store.Root()); !os.IsNotExist(err) {
		t.Fatal("demo wrote real history")
	}
}
