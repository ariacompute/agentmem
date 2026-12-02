package service

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentmem/internal/backup"
	"agentmem/internal/config"
	"agentmem/internal/graph"
	"agentmem/internal/meta"
	"agentmem/internal/okf"
	"agentmem/internal/vcs"
)

func newBackupService(t *testing.T) *KnowledgeService {
	t.Helper()
	return newBackupServiceIn(t, filepath.Join(t.TempDir(), "backups"))
}

func newBackupServiceIn(t *testing.T, dir string) *KnowledgeService {
	t.Helper()
	svc := assembleOffline(t)
	svc.Config.Backup.Dir = dir
	svc.Config.Backup.Keep = 2
	return svc
}

func seedConcept(t *testing.T, svc *KnowledgeService, id, body string) {
	t.Helper()
	if _, err := svc.Store.Put(context.Background(), id, &okf.Document{Type: "Concept", Body: body}); err != nil {
		t.Fatalf("seed %s: %v", id, err)
	}
}

func createArchive(t *testing.T, svc *KnowledgeService) backup.Record {
	t.Helper()
	rec, err := svc.CreateBackup(context.Background(), backup.CreateOptions{})
	if err != nil {
		t.Fatalf("create backup: %v", err)
	}
	return rec
}

func TestBackupCreateListAndStatus(t *testing.T) {
	svc := newBackupService(t)
	seedConcept(t, svc, "a/b", "# B\n")
	seedConcept(t, svc, "c/d", "# D\n")

	first := createArchive(t, svc)
	if !backup.ValidName(first.Name) || first.Counts.Bodies != 2 || first.Counts.Concepts != 2 || first.GitHead == "" {
		t.Fatalf("record = %+v", first)
	}
	status := svc.BackupStatus()
	if status.Scheduled || status.IntervalMS != 21600000 || status.Keep != 2 ||
		status.Running || status.MaxUploadBytes != backup.MaxUploadBytes ||
		status.Last == nil || status.Last.Status != "ok" || status.Last.Bytes <= 0 {
		t.Fatalf("status = %+v", status)
	}
	list, err := svc.ListBackups(context.Background())
	if err != nil || len(list) != 1 || list[0].Name != first.Name {
		t.Fatalf("list = %+v (%v)", list, err)
	}
	if list[0].Counts != first.Counts || list[0].GitHead != first.GitHead {
		t.Fatalf("listed record = %+v, created = %+v", list[0], first)
	}

	time.Sleep(3 * time.Millisecond)
	second := createArchive(t, svc)
	time.Sleep(3 * time.Millisecond)
	third := createArchive(t, svc)
	list, err = svc.ListBackups(context.Background())
	if err != nil || len(list) != 2 || list[0].Name != third.Name || list[1].Name != second.Name {
		t.Fatalf("pruned list = %+v (%v)", list, err)
	}
	if _, err := os.Stat(filepath.Join(svc.Config.Backup.Dir, first.Name)); !os.IsNotExist(err) {
		t.Fatalf("oldest archive survived prune: %v", err)
	}
}

func TestBackupCreateFailures(t *testing.T) {
	svc := newBackupService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.CreateBackup(ctx, backup.CreateOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}
	if status := svc.BackupStatus(); status.Last == nil || status.Last.Status != "failed" {
		t.Fatalf("failed run not recorded: %+v", status.Last)
	}

	svc.backup.busy = true
	if _, err := svc.CreateBackup(context.Background(), backup.CreateOptions{}); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("busy = %v", err)
	}
	if !svc.BackupStatus().Running {
		t.Fatal("busy status not reported")
	}
	svc.backup.busy = false

	valid := backup.ArchiveName(time.Now())
	if got, err := svc.ArchiveFile(valid); err != nil || got != filepath.Join(svc.Config.Backup.Dir, valid) {
		t.Fatalf("archive file = %q (%v)", got, err)
	}
	if _, err := svc.ArchiveFile("../escape"); !errors.Is(err, backup.ErrInvalidArchive) {
		t.Fatalf("invalid archive name = %v", err)
	}

	svc.Store.Meta = plainMeta{svc.Store.Meta}
	plain := svc
	if _, err := plain.CreateBackup(context.Background(), backup.CreateOptions{}); !errors.Is(err, ErrBackupUnavailable) {
		t.Fatalf("unavailable = %v", err)
	}
	if _, err := plain.ListBackups(context.Background()); !errors.Is(err, ErrBackupUnavailable) {
		t.Fatalf("list unavailable = %v", err)
	}
	if _, err := plain.ImportArchive(context.Background(), "", bytes.NewReader(nil)); !errors.Is(err, ErrBackupUnavailable) {
		t.Fatalf("import unavailable = %v", err)
	}
	if _, err := plain.RestoreBackup(context.Background(), "x", backup.RestoreOptions{}); !errors.Is(err, ErrBackupUnavailable) {
		t.Fatalf("restore unavailable = %v", err)
	}
	if _, err := plain.ArchiveFile(valid); !errors.Is(err, ErrBackupUnavailable) {
		t.Fatalf("archive file unavailable = %v", err)
	}
}

func TestBackupListErrors(t *testing.T) {
	svc := newBackupService(t)
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc.Config.Backup.Dir = file
	if _, err := svc.ListBackups(context.Background()); err == nil {
		t.Fatal("list on a file must error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.ListBackups(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled list = %v", err)
	}
}

func TestImportArchiveRoundTrip(t *testing.T) {
	src := newBackupService(t)
	seedConcept(t, src, "a/b", "# B\n")
	rec := createArchive(t, src)
	raw, err := os.ReadFile(filepath.Join(src.Config.Backup.Dir, rec.Name))
	if err != nil {
		t.Fatal(err)
	}

	dst := newBackupService(t)
	got, err := dst.ImportArchive(context.Background(), rec.Name, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if got.Name != rec.Name || got.SizeBytes != int64(len(raw)) || got.Counts.Concepts != 1 {
		t.Fatalf("record = %+v", got)
	}
	if _, err := dst.ImportArchive(context.Background(), rec.Name, bytes.NewReader(raw)); !errors.Is(err, backup.ErrArchiveExists) {
		t.Fatalf("duplicate = %v", err)
	}
	if _, err := dst.ImportArchive(context.Background(), "../x.tar.gz", bytes.NewReader(raw)); !errors.Is(err, backup.ErrInvalidArchive) {
		t.Fatalf("bad name = %v", err)
	}
	if _, err := dst.ImportArchive(context.Background(), "agentmem-backup-20261202T101500000Z.tar.gz", bytes.NewReader([]byte("junk"))); !errors.Is(err, backup.ErrInvalidArchive) {
		t.Fatalf("bad archive = %v", err)
	}
	if _, err := dst.ImportArchive(context.Background(), "agentmem-backup-20261202T101500001Z.tar.gz", failingReader{}); err == nil {
		t.Fatal("reader failure ignored")
	}

	old := backup.MaxUploadBytes
	backup.MaxUploadBytes = 8
	t.Cleanup(func() { backup.MaxUploadBytes = old })
	if _, err := dst.ImportArchive(context.Background(), "agentmem-backup-20261202T101500002Z.tar.gz", bytes.NewReader(raw)); !errors.Is(err, backup.ErrTooLarge) {
		t.Fatalf("size = %v", err)
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

func TestRestoreExact(t *testing.T) {
	src := newBackupService(t)
	seedConcept(t, src, "a/b", "# B\n")
	seedConcept(t, src, "c/d", "# D\n")
	rec := createArchive(t, src)
	dir := src.Config.Backup.Dir

	dst := newBackupServiceIn(t, dir)
	rep, err := dst.RestoreBackup(context.Background(), rec.Name, backup.RestoreOptions{Mode: backup.ModeExact})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if rep.Mode != backup.ModeExact || rep.Applied != 2 || rep.Mismatched != 0 ||
		rep.Metadata.Concepts != 2 || len(rep.Actions) != 2 {
		t.Fatalf("report = %+v", rep)
	}
	for _, id := range []string{"a/b", "c/d"} {
		data, err := os.ReadFile(filepath.Join(dst.Config.Git.Root, id+".md"))
		if err != nil || !strings.Contains(string(data), "type: Concept") {
			t.Fatalf("%s body = %q (%v)", id, data, err)
		}
	}
	history, err := dst.Store.History(context.Background(), 10)
	if err != nil || len(history) == 0 {
		t.Fatalf("history preserved = %+v (%v)", history, err)
	}

	// Auto mode with an empty target chooses exact, and a dry run writes nothing.
	fresh := newBackupServiceIn(t, dir)
	dry, err := fresh.RestoreBackup(context.Background(), rec.Name, backup.RestoreOptions{DryRun: true})
	if err != nil || dry.Mode != backup.ModeExact || dry.Applied != 2 || !dry.DryRun {
		t.Fatalf("dry run = %+v (%v)", dry, err)
	}
	if _, err := os.Stat(filepath.Join(fresh.Config.Git.Root, "a", "b.md")); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote a body: %v", err)
	}

	// A non-empty target needs Force; an absolute path is accepted.
	seedConcept(t, fresh, "own/x", "# X\n")
	if _, err := fresh.RestoreBackup(context.Background(), rec.Name, backup.RestoreOptions{Mode: backup.ModeExact}); !errors.Is(err, backup.ErrTargetNotEmpty) {
		t.Fatalf("non-empty = %v", err)
	}
	rep, err = fresh.RestoreBackup(context.Background(), filepath.Join(dir, rec.Name), backup.RestoreOptions{Mode: backup.ModeExact, Force: true})
	if err != nil || rep.Applied != 2 {
		t.Fatalf("forced = %+v (%v)", rep, err)
	}
	if _, err := os.Stat(filepath.Join(fresh.Config.Git.Root, "own", "x.md")); !os.IsNotExist(err) {
		t.Fatalf("exact restore kept the old body: %v", err)
	}
}

func TestRestoreReportMismatches(t *testing.T) {
	src := newBackupService(t)
	seedConcept(t, src, "a/b", "# B\n")
	ctx := context.Background()
	if err := src.Store.Meta.UpsertConcept(ctx, meta.ConceptMeta{
		ConceptID: "a/b", ContentHash: "deadbeef", Visibility: "public", Status: "stable",
	}); err != nil {
		t.Fatal(err)
	}
	if err := src.Store.Meta.UpsertConcept(ctx, meta.ConceptMeta{
		ConceptID: "ghost", ContentHash: "deadbeef", Visibility: "public", Status: "stable",
	}); err != nil {
		t.Fatal(err)
	}
	rec := createArchive(t, src)
	dst := newBackupServiceIn(t, src.Config.Backup.Dir)
	rep, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeExact})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if rep.Mismatched != 2 {
		t.Fatalf("mismatched = %d (%+v)", rep.Mismatched, rep)
	}
	if got := dst.hashMismatches([]meta.ConceptMeta{{ConceptID: "index", ContentHash: "x"}}); got != 1 {
		t.Fatalf("invalid id mismatch = %d", got)
	}
}

func TestRestoreSourcesAndModes(t *testing.T) {
	svc := newBackupService(t)
	seedConcept(t, svc, "a/b", "# B\n")
	rec := createArchive(t, svc)
	ctx := context.Background()

	for name, source := range map[string]string{
		"empty":       "  ",
		"invalid":     "not-a-backup.tar.gz",
		"missing":     "agentmem-backup-20261202T101500000Z.tar.gz",
		"missing abs": filepath.Join(t.TempDir(), "nope.tar.gz"),
	} {
		if _, err := svc.RestoreBackup(ctx, source, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatalf("%s must error", name)
		}
	}
	if _, err := svc.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: "bogus"}); !errors.Is(err, backup.ErrInvalidArchive) {
		t.Fatalf("mode = %v", err)
	}
	if _, err := svc.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeMerge, Conflict: "bogus"}); !errors.Is(err, backup.ErrInvalidArchive) {
		t.Fatalf("conflict = %v", err)
	}

	svc.backup.busy = true
	if _, err := svc.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{}); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("busy = %v", err)
	}
	svc.backup.busy = false

	realAbs := absPath
	t.Cleanup(func() { absPath = realAbs })
	absPath = func(string) (string, error) { return "", errors.New("boom") }
	if _, err := svc.RestoreBackup(ctx, filepath.Join("/tmp", rec.Name), backup.RestoreOptions{}); err == nil {
		t.Fatal("abs failure ignored")
	}
	absPath = realAbs
}

func failingBackup(t *testing.T, svc *KnowledgeService) *KnowledgeService {
	t.Helper()
	bs, ok := svc.Store.Meta.(meta.BackupStore)
	if !ok {
		t.Fatal("service must have a backup store")
	}
	svc.Store.Meta = failingImport{MetaStore: svc.Store.Meta, bs: bs}
	return svc
}

type failingImport struct {
	meta.MetaStore
	bs meta.BackupStore
}

func (f failingImport) ExportBackup(ctx context.Context) (meta.BackupState, error) {
	return f.bs.ExportBackup(ctx)
}

func (f failingImport) ImportBackup(context.Context, meta.BackupState, meta.ImportOptions) (meta.ImportCounts, error) {
	return meta.ImportCounts{}, errors.New("boom")
}

func TestRestoreExactFailureBranches(t *testing.T) {
	src := newBackupService(t)
	seedConcept(t, src, "a/b", "# B\n")
	rec := createArchive(t, src)
	ctx := context.Background()

	t.Run("reopen bundle", func(t *testing.T) {
		dst := newBackupServiceIn(t, src.Config.Backup.Dir)
		real := openBundle
		t.Cleanup(func() { openBundle = real })
		openBundle = func(string) (*okf.Bundle, error) { return nil, errors.New("boom") }
		if _, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeExact}); err == nil {
			t.Fatal("bundle reopen failure ignored")
		}
	})

	t.Run("reopen repository", func(t *testing.T) {
		dst := newBackupServiceIn(t, src.Config.Backup.Dir)
		real := newGitRepo
		t.Cleanup(func() { newGitRepo = real })
		newGitRepo = func(string, string, string) (*vcs.GitRepository, error) { return nil, errors.New("boom") }
		if _, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeExact}); err == nil {
			t.Fatal("repository reopen failure ignored")
		}
	})

	t.Run("metadata import", func(t *testing.T) {
		dst := failingBackup(t, newBackupServiceIn(t, src.Config.Backup.Dir))
		if _, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeExact}); err == nil {
			t.Fatal("metadata import failure ignored")
		}
	})

	t.Run("install", func(t *testing.T) {
		dst := newBackupServiceIn(t, src.Config.Backup.Dir)
		// Replacing the root with a file makes InstallExact refuse the target.
		root := dst.Config.Git.Root
		if err := os.RemoveAll(root); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(root, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeExact, Force: true}); err == nil {
			t.Fatal("install failure ignored")
		}
	})
}

func TestRestoreMerge(t *testing.T) {
	src := newBackupService(t)
	ctx := context.Background()
	seedConcept(t, src, "a/keep", "# Keep\n")
	seedConcept(t, src, "a/change", "# From archive\n")
	seedConcept(t, src, "a/same", "# Same\n")
	if _, err := src.Store.ApplyResource(ctx, "res/x.sql", []byte("select 1;\n")); err != nil {
		t.Fatal(err)
	}
	if err := src.Store.Meta.PutACL(ctx, meta.ACLEntry{Subject: "alice", ConceptID: "a/keep", Allow: true}); err != nil {
		t.Fatal(err)
	}
	rec := createArchive(t, src)
	dir := src.Config.Backup.Dir

	dst := newBackupServiceIn(t, dir)
	seedConcept(t, dst, "a/change", "# From target\n")
	seedConcept(t, dst, "a/same", "# Same\n")
	ownHistory, _ := dst.Store.History(ctx, 10)

	rep, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeMerge})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if rep.Applied != 2 || rep.Skipped != 1 || rep.Conflicts != 1 || rep.Metadata.ACL != 1 {
		t.Fatalf("report = %+v", rep)
	}
	body, err := os.ReadFile(filepath.Join(dst.Config.Git.Root, "a", "change.md"))
	if err != nil || !strings.Contains(string(body), "From archive") {
		t.Fatalf("archive must win: %q (%v)", body, err)
	}
	if _, err := os.Stat(filepath.Join(dst.Config.Git.Root, "res", "x.sql")); err != nil {
		t.Fatalf("resource missing: %v", err)
	}
	if ok, err := dst.Store.Meta.CheckACL(ctx, "alice", "a/keep"); err != nil || !ok {
		t.Fatalf("ACL not imported: %v (%v)", ok, err)
	}
	history, _ := dst.Store.History(ctx, 10)
	// Two applied concepts and one resource are new commits; the archive's own
	// history is deliberately not merged.
	if len(history) != len(ownHistory)+3 {
		t.Fatalf("history after merge = %d (own %d)", len(history), len(ownHistory))
	}

	// Auto mode with a non-empty target picks merge.
	auto := newBackupServiceIn(t, dir)
	seedConcept(t, auto, "a/change", "# From target\n")
	if _, err := auto.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{DryRun: true}); err != nil {
		t.Fatalf("auto: %v", err)
	}
	if got := auto.BackupStatus(); got.Running {
		t.Fatal("dry run left the service busy")
	}

	// Skip keeps the target body; fail stops with a stable error.
	skip := newBackupServiceIn(t, dir)
	seedConcept(t, skip, "a/change", "# From target\n")
	rep, err = skip.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeMerge, Conflict: backup.ConflictSkip})
	if err != nil || rep.Skipped != 1 || rep.Applied != 2 || rep.Conflicts != 1 {
		t.Fatalf("skip = %+v (%v)", rep, err)
	}
	body, _ = os.ReadFile(filepath.Join(skip.Config.Git.Root, "a", "change.md"))
	if !strings.Contains(string(body), "From target") {
		t.Fatalf("skip overwrote the body: %q", body)
	}

	strict := newBackupServiceIn(t, dir)
	seedConcept(t, strict, "a/change", "# From target\n")
	if _, err := strict.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeMerge, Conflict: backup.ConflictFail}); !errors.Is(err, backup.ErrConflict) {
		t.Fatalf("fail = %v", err)
	}
}

func TestRestoreMergeFailureBranches(t *testing.T) {
	ctx := context.Background()
	src := newBackupService(t)
	seedConcept(t, src, "a/b", "# B\n")
	rec := createArchive(t, src)
	dir := src.Config.Backup.Dir

	t.Run("temp dir", func(t *testing.T) {
		dst := newBackupServiceIn(t, dir)
		real := tempDir
		t.Cleanup(func() { tempDir = real })
		tempDir = func(string, string) (string, error) { return "", errors.New("boom") }
		if _, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatal("temp dir failure ignored")
		}
	})

	t.Run("metadata import", func(t *testing.T) {
		dst := failingBackup(t, newBackupServiceIn(t, dir))
		if _, err := dst.RestoreBackup(ctx, rec.Name, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatal("metadata import failure ignored")
		}
	})

	t.Run("parse", func(t *testing.T) {
		dst := newBackupServiceIn(t, t.TempDir())
		name := writeCraftedArchive(t, dst.Config.Backup.Dir, meta.BackupState{
			FormatVersion: meta.BackupStateVersion,
			Concepts:      []meta.ConceptMeta{{ConceptID: "a/bad", ContentHash: "x", Visibility: "public", Status: "stable"}},
		}, []bundleEntry{{name: "a/bad.md", data: []byte("not a document")}})
		if _, err := dst.RestoreBackup(ctx, name, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatal("parse failure ignored")
		}
	})

	t.Run("put", func(t *testing.T) {
		dst := newBackupServiceIn(t, t.TempDir())
		name := writeCraftedArchive(t, dst.Config.Backup.Dir, meta.BackupState{
			FormatVersion: meta.BackupStateVersion,
			Concepts:      []meta.ConceptMeta{{ConceptID: "a/notype", ContentHash: "x", Visibility: "public", Status: "stable"}},
		}, []bundleEntry{{name: "a/notype.md", data: []byte("---\ntitle: X\n---\nbody\n")}})
		if _, err := dst.RestoreBackup(ctx, name, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatal("put failure ignored")
		}
	})

	t.Run("resource", func(t *testing.T) {
		dst := newBackupServiceIn(t, t.TempDir())
		name := writeCraftedArchive(t, dst.Config.Backup.Dir, meta.BackupState{
			FormatVersion: meta.BackupStateVersion,
		}, []bundleEntry{{name: "con.txt", data: []byte("x")}})
		if _, err := dst.RestoreBackup(ctx, name, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatal("resource failure ignored")
		}
	})

	t.Run("extract", func(t *testing.T) {
		dst := newBackupServiceIn(t, t.TempDir())
		name := writeRawArchive(t, dst.Config.Backup.Dir, meta.BackupState{
			FormatVersion: meta.BackupStateVersion,
		}, []byte("not a tar"))
		if _, err := dst.RestoreBackup(ctx, name, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatal("extract failure ignored")
		}
	})

	t.Run("read bundle", func(t *testing.T) {
		dst := newBackupServiceIn(t, t.TempDir())
		// A dot-prefixed Markdown file extracts cleanly but is not a valid
		// concept id, so the read step rejects the bundle.
		name := writeCraftedArchive(t, dst.Config.Backup.Dir, meta.BackupState{
			FormatVersion: meta.BackupStateVersion,
		}, []bundleEntry{{name: ".md", data: []byte("x")}})
		if _, err := dst.RestoreBackup(ctx, name, backup.RestoreOptions{Mode: backup.ModeMerge}); err == nil {
			t.Fatal("read bundle failure ignored")
		}
	})
}

func TestRestoreMergeActionCap(t *testing.T) {
	dst := newBackupServiceIn(t, t.TempDir())
	state := meta.BackupState{FormatVersion: meta.BackupStateVersion}
	var entries []bundleEntry
	for i := 0; i < maxReportActions+5; i++ {
		id := fmt.Sprintf("c/n%d", i)
		state.Concepts = append(state.Concepts, meta.ConceptMeta{
			ConceptID: id, ContentHash: "x", Visibility: "public", Status: "stable",
		})
		entries = append(entries, bundleEntry{
			name: id + ".md",
			data: []byte("---\ntype: Concept\n---\n# C\n"),
		})
	}
	name := writeCraftedArchive(t, dst.Config.Backup.Dir, state, entries)
	rep, err := dst.RestoreBackup(context.Background(), name, backup.RestoreOptions{Mode: backup.ModeMerge})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if rep.Applied != maxReportActions+5 || len(rep.Actions) != maxReportActions {
		t.Fatalf("applied=%d actions=%d", rep.Applied, len(rep.Actions))
	}
}

// bundleEntry is one file in a crafted bundle tar.
type bundleEntry struct {
	name string
	data []byte
}

func makeBundleTar(t *testing.T, entries []bundleEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Mode: 0o600, Size: int64(len(e.data)), Typeflag: tar.TypeReg}
		if strings.HasSuffix(e.name, "/") {
			h.Typeflag = tar.TypeDir
			h.Mode = 0o755
			h.Size = 0
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if h.Typeflag == tar.TypeReg {
			if _, err := tw.Write(e.data); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func hashHex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// writeCraftedArchive writes a verified archive around a crafted bundle tar.
func writeCraftedArchive(t *testing.T, dir string, state meta.BackupState, entries []bundleEntry) string {
	t.Helper()
	return writeRawArchive(t, dir, state, makeBundleTar(t, entries))
}

// writeRawArchive writes a verified archive whose bundle bytes are given as-is.
// The member names are the format's fixed names (manifest.json, metadata.json,
// bundle.tar); Open rejects anything else.
func writeRawArchive(t *testing.T, dir string, state meta.BackupState, bundle []byte) string {
	t.Helper()
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	metaBytes, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	created := time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC)
	manifest := backup.Manifest{
		Format:        "agentmem-backup",
		FormatVersion: 1,
		CreatedAt:     created,
		Counts:        backup.Counts{Concepts: len(state.Concepts)},
		Members: []backup.Member{
			{Name: "metadata.json", Size: int64(len(metaBytes)), SHA256: hashHex(metaBytes)},
			{Name: "bundle.tar", Size: int64(len(bundle)), SHA256: hashHex(bundle)},
		},
	}
	name := backup.ArchiveName(created.Add(time.Duration(len(state.Concepts)) * time.Millisecond))
	path := filepath.Join(dir, name)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	encoded, err := json.Marshal(manifest)
	if err != nil {
		t.Fatal(err)
	}
	files := []struct {
		name string
		data []byte
	}{
		{"manifest.json", encoded},
		{"metadata.json", metaBytes},
		{"bundle.tar", bundle},
	}
	for _, file := range files {
		h := &tar.Header{Name: file.name, Mode: 0o600, Size: int64(len(file.data)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write(file.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	return name
}

func TestImportArchiveContextAndBusy(t *testing.T) {
	svc := newBackupService(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := svc.ImportArchive(ctx, "agentmem-backup-20261202T101500000Z.tar.gz", bytes.NewReader(nil)); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}
	svc.backup.busy = true
	if _, err := svc.ImportArchive(context.Background(), "agentmem-backup-20261202T101500000Z.tar.gz", bytes.NewReader(nil)); !errors.Is(err, backup.ErrBusy) {
		t.Fatalf("busy = %v", err)
	}
}

func TestRestoreExactActionCap(t *testing.T) {
	dst := newBackupServiceIn(t, t.TempDir())
	state := meta.BackupState{FormatVersion: meta.BackupStateVersion}
	var entries []bundleEntry
	for i := 0; i < maxReportActions+3; i++ {
		id := fmt.Sprintf("c/e%d", i)
		state.Concepts = append(state.Concepts, meta.ConceptMeta{
			ConceptID: id, ContentHash: "x", Visibility: "public", Status: "stable",
		})
		entries = append(entries, bundleEntry{name: id + ".md", data: []byte("---\ntype: Concept\n---\n")})
	}
	name := writeCraftedArchive(t, dst.Config.Backup.Dir, state, entries)
	rep, err := dst.RestoreBackup(context.Background(), name, backup.RestoreOptions{Mode: backup.ModeExact, DryRun: true})
	if err != nil {
		t.Fatalf("restore: %v", err)
	}
	if len(rep.Actions) != maxReportActions {
		t.Fatalf("actions = %d", len(rep.Actions))
	}
}

func TestRestoreMergeWithoutRecordedMetadata(t *testing.T) {
	dst := newBackupServiceIn(t, t.TempDir())
	name := writeCraftedArchive(t, dst.Config.Backup.Dir, meta.BackupState{FormatVersion: meta.BackupStateVersion},
		[]bundleEntry{{name: "c/one.md", data: []byte("---\ntype: Concept\n---\n# One\n")}})
	rep, err := dst.RestoreBackup(context.Background(), name, backup.RestoreOptions{Mode: backup.ModeMerge})
	if err != nil || rep.Applied != 1 {
		t.Fatalf("merge = %+v (%v)", rep, err)
	}
	if _, err := os.Stat(filepath.Join(dst.Config.Git.Root, "c", "one.md")); err != nil {
		t.Fatalf("body missing: %v", err)
	}
}

func TestAssembleBackupRequiresPort(t *testing.T) {
	withOpenMetadata(t, plainMeta{MetaStore: meta.NewFakeStore()})
	cfg := config.Default()
	cfg.Git.Root = t.TempDir()
	cfg.Backup.Enabled = true
	if _, err := Assemble(context.Background(), cfg); err == nil {
		t.Fatal("enabled backup without a BackupStore must fail assembly")
	}
}

func TestRestoreExactWithoutGraph(t *testing.T) {
	src := newBackupService(t)
	seedConcept(t, src, "a/b", "# B\n")
	rec := createArchive(t, src)

	cfg := config.Default()
	cfg.Graph.Enabled = false
	cfg.Git.Root = t.TempDir()
	dst, err := Assemble(context.Background(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	dst.Config.Backup.Dir = src.Config.Backup.Dir
	rep, err := dst.RestoreBackup(context.Background(), rec.Name, backup.RestoreOptions{Mode: backup.ModeExact})
	if err != nil || rep.ReindexRequired {
		t.Fatalf("restore = %+v (%v)", rep, err)
	}
}

type brokenMeta struct{ meta.MetaStore }

func (brokenMeta) GetConcept(context.Context, string) (meta.ConceptMeta, error) {
	return meta.ConceptMeta{}, errors.New("boom")
}

func TestRestoreExactRebuildFailureIsReported(t *testing.T) {
	src := newBackupService(t)
	seedConcept(t, src, "a/b", "# B\n")
	rec := createArchive(t, src)

	dst := newBackupServiceIn(t, src.Config.Backup.Dir)
	idx, ok := dst.Store.Meta.(meta.GraphIndex)
	if !ok {
		t.Fatal("fake store must expose the graph index")
	}
	dst.GraphProjector = &graph.Projector{
		Bodies: dst.Store.Bundle,
		Meta:   brokenMeta{dst.Store.Meta},
		Index:  idx,
	}
	rep, err := dst.RestoreBackup(context.Background(), rec.Name, backup.RestoreOptions{Mode: backup.ModeExact})
	if err != nil || !rep.ReindexRequired {
		t.Fatalf("restore = %+v (%v)", rep, err)
	}
}
