package store

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"agentmem/internal/vcs"
)

func TestApplyResourceWritesAndCommits(t *testing.T) {
	s, root := newStore(t, "public")
	sha, err := s.ApplyResource(context.Background(), "references/orders.sql", []byte("select 1;\n"))
	if err != nil || sha == "" {
		t.Fatalf("apply = %q (%v)", sha, err)
	}
	p := filepath.Join(root, "references", "orders.sql")
	data, err := os.ReadFile(p)
	if err != nil || string(data) != "select 1;\n" {
		t.Fatalf("file = %q (%v)", data, err)
	}
	info, err := os.Stat(p)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v (%v)", info, err)
	}
	history, err := s.History(context.Background(), 10)
	if err != nil || len(history) != 1 || !strings.Contains(history[0].Message, "references/orders.sql") {
		t.Fatalf("history = %+v (%v)", history, err)
	}
}

func TestApplyResourceRejectsBadPaths(t *testing.T) {
	s, _ := newStore(t, "public")
	for _, rel := range []string{"../x.sql", "/x.sql", "notes.md", ".git/HEAD", "a/.git/config", ""} {
		if _, err := s.ApplyResource(context.Background(), rel, []byte("x")); err == nil {
			t.Fatalf("%q accepted", rel)
		}
	}
}

func TestApplyResourceRejectsContextAndEscapes(t *testing.T) {
	s, root := newStore(t, "public")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := s.ApplyResource(ctx, "x.sql", []byte("x")); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}

	outside := t.TempDir()
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := s.ApplyResource(context.Background(), "link/x.sql", []byte("x")); err == nil {
		t.Fatal("symlink escape accepted")
	}
}

type failingTemp struct {
	name string
	fail string
}

func (f *failingTemp) Name() string { return f.name }
func (f *failingTemp) Chmod(os.FileMode) error {
	if f.fail == "chmod" {
		return errors.New("boom")
	}
	return nil
}
func (f *failingTemp) Write(p []byte) (int, error) {
	if f.fail == "write" {
		return 0, errors.New("boom")
	}
	return len(p), nil
}
func (f *failingTemp) Sync() error {
	if f.fail == "sync" {
		return errors.New("boom")
	}
	return nil
}
func (f *failingTemp) Close() error {
	if f.fail == "close" {
		return errors.New("boom")
	}
	return nil
}

type failingRepo struct{ vcs.Repository }

func (failingRepo) Commit(context.Context, string, map[string][]byte) (string, error) {
	return "", errors.New("boom")
}

func TestApplyResourceFailureBranches(t *testing.T) {
	s, root := newStore(t, "public")
	realTemp := createResourceTemp
	realRename := renameResource
	realMkdir := makeResourceDir
	t.Cleanup(func() {
		createResourceTemp = realTemp
		renameResource = realRename
		makeResourceDir = realMkdir
	})

	makeResourceDir = func(string, os.FileMode) error { return errors.New("boom") }
	if _, err := s.ApplyResource(context.Background(), "blocked/x.sql", []byte("x")); err == nil {
		t.Fatal("mkdir failure ignored")
	}
	makeResourceDir = realMkdir

	_ = root

	createResourceTemp = func(string) (resourceTemp, error) { return nil, errors.New("boom") }
	if _, err := s.ApplyResource(context.Background(), "a.sql", []byte("x")); err == nil {
		t.Fatal("temp failure ignored")
	}

	for _, mode := range []string{"chmod", "write", "sync", "close"} {
		createResourceTemp = func(string) (resourceTemp, error) {
			return &failingTemp{name: filepath.Join(root, "tmp-"+mode), fail: mode}, nil
		}
		if _, err := s.ApplyResource(context.Background(), "a.sql", []byte("x")); err == nil {
			t.Fatalf("%s failure ignored", mode)
		}
		createResourceTemp = realTemp
	}

	createResourceTemp = realTemp
	renameResource = func(string, string) error { return errors.New("boom") }
	if _, err := s.ApplyResource(context.Background(), "b.sql", []byte("x")); err == nil {
		t.Fatal("rename failure ignored")
	}

	renameResource = realRename
	broken := *s
	broken.Repo = failingRepo{s.Repo}
	if _, err := broken.ApplyResource(context.Background(), "c.sql", []byte("x")); err == nil {
		t.Fatal("commit failure ignored")
	}
}
