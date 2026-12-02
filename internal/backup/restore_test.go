package backup

import (
	"archive/tar"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"agentmem/internal/meta"
)

func testArchive(t *testing.T) *Archive {
	t.Helper()
	metaBytes := []byte(`{"format_version":1}`)
	bundleBytes := makeTar(t, []tarEntry{
		{name: "a/b.md", typ: tar.TypeReg, data: []byte("body")},
	})
	path := buildArchive(t, t.TempDir(), testManifest(metaBytes, bundleBytes),
		map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
		[]string{memberMetadata, memberBundle})
	a, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = a.Close() })
	return a
}

func TestPlanMerge(t *testing.T) {
	archived := []meta.ConceptMeta{
		{ConceptID: "new", ContentHash: "h1"},
		{ConceptID: "same", ContentHash: "h2"},
		{ConceptID: "diff", ContentHash: "h3"},
	}
	target := map[string]string{"same": "h2", "diff": "old"}

	decisions, err := PlanMerge(archived, target, ConflictArchive)
	if err != nil {
		t.Fatal(err)
	}
	if len(decisions) != 3 || !decisions[0].Apply || decisions[1].Apply || !decisions[2].Apply || !decisions[2].Conflict {
		t.Fatalf("decisions = %+v", decisions)
	}

	decisions, err = PlanMerge(archived, target, ConflictSkip)
	if err != nil || decisions[2].Apply || !decisions[2].Conflict {
		t.Fatalf("skip = %+v (%v)", decisions, err)
	}

	if _, err := PlanMerge(archived, target, ConflictFail); !errors.Is(err, ErrConflict) {
		t.Fatalf("fail = %v", err)
	}
	if _, err := PlanMerge(archived, target, "x"); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("unknown = %v", err)
	}
}

func TestAutoMode(t *testing.T) {
	if AutoMode(0, 0) != ModeExact {
		t.Fatal("empty target should be exact")
	}
	if AutoMode(1, 0) != ModeMerge || AutoMode(0, 1) != ModeMerge {
		t.Fatal("non-empty target should merge")
	}
}

func TestInstallExact(t *testing.T) {
	archive := testArchive(t)

	absent := filepath.Join(t.TempDir(), "target")
	if err := InstallExact(archive, absent, false); err != nil {
		t.Fatalf("absent: %v", err)
	}
	if _, err := os.Stat(filepath.Join(absent, "a", "b.md")); err != nil {
		t.Fatal(err)
	}

	empty := filepath.Join(t.TempDir(), "empty")
	if err := os.MkdirAll(empty, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := InstallExact(archive, empty, false); err != nil {
		t.Fatalf("empty: %v", err)
	}

	full := filepath.Join(t.TempDir(), "full")
	if err := os.MkdirAll(full, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(full, "old.md"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InstallExact(archive, full, false); !errors.Is(err, ErrTargetNotEmpty) {
		t.Fatalf("non-empty = %v", err)
	}
	if err := InstallExact(archive, full, true); err != nil {
		t.Fatalf("force: %v", err)
	}
	if _, err := os.Stat(filepath.Join(full, "old.md")); !os.IsNotExist(err) {
		t.Fatalf("old file survived: %v", err)
	}
	if _, err := os.Stat(filepath.Join(full, "a", "b.md")); err != nil {
		t.Fatal(err)
	}

	repo := filepath.Join(t.TempDir(), "repo")
	if err := os.MkdirAll(filepath.Join(repo, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".git", "HEAD"), []byte("ref: refs/heads/main\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InstallExact(archive, repo, false); err != nil {
		t.Fatalf("repository without bodies must be replaceable: %v", err)
	}
	if _, err := os.Stat(filepath.Join(repo, "a", "b.md")); err != nil {
		t.Fatal(err)
	}

	file := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := InstallExact(archive, file, true); err == nil {
		t.Fatal("file target accepted")
	}
}

func TestInstallExactFailures(t *testing.T) {
	archive := testArchive(t)
	boom := errors.New("boom")

	setSeam(t, &mkdirAll, func(string, os.FileMode) error { return boom })
	if err := InstallExact(archive, filepath.Join(t.TempDir(), "x"), false); err == nil {
		t.Fatal("mkdir failure ignored")
	}
	setSeam(t, &mkdirAll, os.MkdirAll)

	setSeam(t, &mkdirTemp, func(string, string) (string, error) { return "", boom })
	if err := InstallExact(archive, filepath.Join(t.TempDir(), "x"), false); err == nil {
		t.Fatal("temp failure ignored")
	}
	setSeam(t, &mkdirTemp, os.MkdirTemp)

	broken := &Archive{bundlePath: filepath.Join(t.TempDir(), "missing")}
	if err := InstallExact(broken, filepath.Join(t.TempDir(), "x"), false); err == nil {
		t.Fatal("extract failure ignored")
	}

	target := filepath.Join(t.TempDir(), "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	setSeam(t, &statPath, func(string) (os.FileInfo, error) { return nil, boom })
	if err := InstallExact(archive, target, false); err == nil {
		t.Fatal("stat failure ignored")
	}
	setSeam(t, &statPath, os.Stat)

	setSeam(t, &readDirPath, func(string) ([]os.DirEntry, error) { return nil, boom })
	if err := InstallExact(archive, target, false); err == nil {
		t.Fatal("readdir failure ignored")
	}
	setSeam(t, &readDirPath, os.ReadDir)

	if err := os.WriteFile(filepath.Join(target, "x"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	setSeam(t, &renamePath, func(a, b string) error { return boom })
	if err := InstallExact(archive, target, true); err == nil {
		t.Fatal("rename-away failure ignored")
	}
	setSeam(t, &renamePath, func(a, b string) error { return os.Rename(a, b) })
	setSeam(t, &removeAll, func(string) error { return boom })
	if err := InstallExact(archive, target, true); err != nil {
		t.Fatalf("old removal should only warn: %v", err)
	}
	setSeam(t, &removeAll, os.RemoveAll)

	emptyTarget := filepath.Join(t.TempDir(), "empty")
	if err := os.MkdirAll(emptyTarget, 0o755); err != nil {
		t.Fatal(err)
	}
	setSeam(t, &removeAll, func(string) error { return boom })
	if err := InstallExact(archive, emptyTarget, false); err == nil {
		t.Fatal("empty-target removal failure ignored")
	}
}

func TestInstallExactRollback(t *testing.T) {
	archive := testArchive(t)
	target := filepath.Join(t.TempDir(), "target")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "old.md"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	setSeam(t, &renamePath, func(a, b string) error {
		calls++
		if calls == 2 {
			return errors.New("boom")
		}
		return os.Rename(a, b)
	})
	if err := InstallExact(archive, target, true); err == nil {
		t.Fatal("install failure ignored")
	}
	if _, err := os.Stat(filepath.Join(target, "old.md")); err != nil {
		t.Fatalf("rollback failed: %v", err)
	}
}

func TestInstallExactInstallRenameFails(t *testing.T) {
	archive := testArchive(t)
	target := filepath.Join(t.TempDir(), "target")
	calls := 0
	setSeam(t, &renamePath, func(a, b string) error {
		calls++
		return errors.New("boom")
	})
	if err := InstallExact(archive, target, false); err == nil {
		t.Fatal("install failure ignored")
	}
	if calls == 0 {
		t.Fatal("rename seam was never used")
	}
}
