package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentmem/internal/meta"
)

func setSeam[T any](t *testing.T, target *T, replacement T) {
	t.Helper()
	old := *target
	*target = replacement
	t.Cleanup(func() { *target = old })
}

func writeTestFile(t *testing.T, path string, data string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
}

// newBundle returns a bundle with one concept, the reserved files, one
// resource and a .git marker.
func newBundle(t *testing.T) string {
	t.Helper()
	root := filepath.Join(t.TempDir(), "bundle")
	writeTestFile(t, filepath.Join(root, "a", "b.md"), "---\ntype: Concept\n---\n# B\n")
	writeTestFile(t, filepath.Join(root, "a", "index.md"), "# index\n")
	writeTestFile(t, filepath.Join(root, "a", "log.md"), "# log\n")
	writeTestFile(t, filepath.Join(root, "references", "x.sql"), "select 1;\n")
	writeTestFile(t, filepath.Join(root, ".git", "HEAD"), "ref: refs/heads/main\n")
	return root
}

func seededMeta(t *testing.T) *meta.FakeStore {
	t.Helper()
	ctx := context.Background()
	m := meta.NewFakeStore()
	if err := m.UpsertConcept(ctx, meta.ConceptMeta{
		ConceptID: "a/b", ContentHash: "hash", CommitSHA: "sha",
		Visibility: "public", Owner: "alice", Status: "stable",
	}); err != nil {
		t.Fatal(err)
	}
	if err := m.PutACL(ctx, meta.ACLEntry{Subject: "alice", ConceptID: "a/b", Allow: true}); err != nil {
		t.Fatal(err)
	}
	if err := m.SetEngineFingerprint(ctx, "memory", "fp"); err != nil {
		t.Fatal(err)
	}
	if err := m.SaveMigrationCursor(ctx, "job", meta.Cursor{LastConceptID: "a/b", Done: true}); err != nil {
		t.Fatal(err)
	}
	return m
}

type failingMeta struct {
	state     meta.BackupState
	exportErr error
	importErr error
}

func (f failingMeta) ExportBackup(context.Context) (meta.BackupState, error) {
	return f.state, f.exportErr
}
func (f failingMeta) ImportBackup(context.Context, meta.BackupState, meta.ImportOptions) (meta.ImportCounts, error) {
	return meta.ImportCounts{}, f.importErr
}

func TestCreateOpenExtractRoundTrip(t *testing.T) {
	ctx := context.Background()
	bundle := newBundle(t)
	dir := filepath.Join(t.TempDir(), "backups")
	rec, err := Create(ctx, Deps{
		BundleRoot: bundle,
		Meta:       seededMeta(t),
		Head:       func() (string, error) { return "deadbeef", nil },
	}, CreateOptions{Dir: dir, Keep: 2})
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if !ValidName(rec.Name) || rec.SizeBytes <= 0 || rec.GitHead != "deadbeef" {
		t.Fatalf("record = %+v", rec)
	}
	if rec.Counts.Bodies != 1 || rec.Counts.Concepts != 1 || rec.Counts.ACL != 1 ||
		rec.Counts.Fingerprints != 1 || rec.Counts.Cursors != 1 {
		t.Fatalf("counts = %+v", rec.Counts)
	}

	archive, err := Open(filepath.Join(dir, rec.Name))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer archive.Close()
	if archive.Manifest.GitHead != "deadbeef" || len(archive.Metadata.Concepts) != 1 {
		t.Fatalf("archive = %+v", archive.Manifest)
	}

	extracted := filepath.Join(t.TempDir(), "extracted")
	if err := archive.ExtractBundle(extracted); err != nil {
		t.Fatalf("extract: %v", err)
	}
	body, err := os.ReadFile(filepath.Join(extracted, "a", "b.md"))
	if err != nil || string(body) != "---\ntype: Concept\n---\n# B\n" {
		t.Fatalf("body = %q (%v)", body, err)
	}
	files, err := ReadBundle(extracted)
	if err != nil {
		t.Fatalf("read bundle: %v", err)
	}
	var concepts, resources int
	for _, f := range files {
		if f.ConceptID != "" {
			concepts++
		} else {
			resources++
		}
	}
	if concepts != 1 || resources != 1 {
		t.Fatalf("files = %+v", files)
	}

	list, err := List(dir)
	if err != nil || len(list) != 1 || list[0].Name != rec.Name {
		t.Fatalf("list = %+v (%v)", list, err)
	}
	if list[0].Counts != rec.Counts || list[0].GitHead != rec.GitHead {
		t.Fatalf("listed record = %+v, created = %+v", list[0], rec)
	}
}

func TestCreateWithoutHead(t *testing.T) {
	bundle := newBundle(t)
	rec, err := Create(context.Background(), Deps{BundleRoot: bundle, Meta: seededMeta(t)},
		CreateOptions{Dir: t.TempDir()})
	if err != nil || rec.GitHead != "" {
		t.Fatalf("create = %+v (%v)", rec, err)
	}
}

func TestCreateRejectsBadInput(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Create(ctx, Deps{Meta: seededMeta(t)}, CreateOptions{Dir: t.TempDir()}); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled = %v", err)
	}
	if _, err := Create(context.Background(), Deps{}, CreateOptions{Dir: t.TempDir()}); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("nil meta = %v", err)
	}
	if _, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{}); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("empty dir = %v", err)
	}
	if _, err := Create(context.Background(), Deps{Meta: seededMeta(t)}, CreateOptions{Dir: t.TempDir()}); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("empty root = %v", err)
	}
}

func TestCreateErrorBranches(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name string
		run  func(t *testing.T) error
	}{
		{
			name: "mkdir",
			run: func(t *testing.T) error {
				setSeam(t, &mkdirAll, func(string, os.FileMode) error { return boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "export",
			run: func(t *testing.T) error {
				_, err := Create(context.Background(), Deps{Meta: failingMeta{exportErr: boom}, BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "invalid state",
			run: func(t *testing.T) error {
				_, err := Create(context.Background(), Deps{
					Meta:       failingMeta{state: meta.BackupState{Concepts: []meta.ConceptMeta{{}}}},
					BundleRoot: newBundle(t),
				}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "head",
			run: func(t *testing.T) error {
				_, err := Create(context.Background(), Deps{
					Meta: seededMeta(t), BundleRoot: newBundle(t),
					Head: func() (string, error) { return "", boom },
				}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "count",
			run: func(t *testing.T) error {
				setSeam(t, &walkPath, func(string, walkFunc) error { return boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "metadata temp",
			run: func(t *testing.T) error {
				setSeam(t, &createTemp, func(string, string) (*os.File, error) { return nil, boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "marshal metadata",
			run: func(t *testing.T) error {
				setSeam(t, &marshalJSON, func(any) ([]byte, error) { return nil, boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "write metadata",
			run: func(t *testing.T) error {
				setSeam(t, &writeTo, func(*os.File, []byte) error { return boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "close metadata",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &closeFile, func(f *os.File) error {
					calls++
					if calls == 1 {
						return boom
					}
					return f.Close()
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "bundle temp",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &createTemp, func(dir, pattern string) (*os.File, error) {
					calls++
					if calls == 2 {
						return nil, boom
					}
					return os.CreateTemp(dir, pattern)
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "bundle symlink",
			run: func(t *testing.T) error {
				bundle := newBundle(t)
				if err := os.Symlink(filepath.Join(bundle, "a", "b.md"), filepath.Join(bundle, "link")); err != nil {
					t.Skipf("symlink unavailable: %v", err)
				}
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: bundle}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "close bundle",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &closeFile, func(f *os.File) error {
					calls++
					if calls == 2 {
						return boom
					}
					return f.Close()
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(t); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestCreateHashAndOutputErrors(t *testing.T) {
	emptyBundle := func(t *testing.T) string {
		root := filepath.Join(t.TempDir(), "bundle")
		if err := os.MkdirAll(root, 0o755); err != nil {
			t.Fatal(err)
		}
		return root
	}
	boom := errors.New("boom")
	cases := []struct {
		name string
		run  func(t *testing.T) error
	}{
		{
			name: "hash metadata",
			run: func(t *testing.T) error {
				setSeam(t, &openPath, func(string) (*os.File, error) { return nil, boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "hash bundle",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &openPath, func(path string) (*os.File, error) {
					calls++
					if calls == 2 {
						return nil, boom
					}
					return os.Open(path)
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "outer temp",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &createTemp, func(dir, pattern string) (*os.File, error) {
					calls++
					if calls == 3 {
						return nil, boom
					}
					return os.CreateTemp(dir, pattern)
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "manifest marshal",
			run: func(t *testing.T) error {
				setSeam(t, &marshalIndent, func(any) ([]byte, error) { return nil, boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "sync",
			run: func(t *testing.T) error {
				setSeam(t, &syncFile, func(*os.File) error { return boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "close archive",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &closeFile, func(f *os.File) error {
					calls++
					if calls == 3 {
						return boom
					}
					return f.Close()
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "chmod",
			run: func(t *testing.T) error {
				setSeam(t, &chmodPath, func(string, os.FileMode) error { return boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "publish",
			run: func(t *testing.T) error {
				// A filesystem without hard links falls back to rename; both
				// steps fail so the create reports the publish error.
				setSeam(t, &linkPath, func(string, string) error { return boom })
				setSeam(t, &renamePath, func(string, string) error { return boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "archive name",
			run: func(t *testing.T) error {
				setSeam(t, &statPath, func(string) (os.FileInfo, error) { return nil, boom })
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "stat",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &statPath, func(string) (os.FileInfo, error) {
					// The first call is the name probe and reports a free slot;
					// the call after publishing inspects the finished archive.
					calls++
					if calls == 1 {
						return nil, os.ErrNotExist
					}
					return nil, boom
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
		{
			name: "member open",
			run: func(t *testing.T) error {
				calls := 0
				setSeam(t, &openPath, func(path string) (*os.File, error) {
					calls++
					if calls == 3 {
						return nil, boom
					}
					return os.Open(path)
				})
				_, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: emptyBundle(t)}, CreateOptions{Dir: t.TempDir()})
				return err
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.run(t); err == nil {
				t.Fatal("expected error")
			}
		})
	}
}

func TestCreatePruneFailureDoesNotFailBackup(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "agentmem-backup-20200101T000000000Z.tar.gz"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	setSeam(t, &removePath, func(path string) error {
		if filepath.Base(path) == "agentmem-backup-20200101T000000000Z.tar.gz" {
			return errors.New("boom")
		}
		return os.Remove(path)
	})
	rec, err := Create(context.Background(), Deps{Meta: seededMeta(t), BundleRoot: newBundle(t)}, CreateOptions{Dir: dir, Keep: 1})
	if err != nil || rec.Name == "" {
		t.Fatalf("create = %+v (%v)", rec, err)
	}
}

func TestHashReaderFailure(t *testing.T) {
	if _, _, err := hashReader(io.MultiReader()); err != nil {
		t.Fatalf("empty = %v", err)
	}
	if _, _, err := hashReader(failingReader{}); err == nil {
		t.Fatal("expected error")
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("boom") }

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errors.New("boom") }

func TestWriteTarHelpers(t *testing.T) {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	if err := writeTarBytes(tw, "x", []byte("data"), now()); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(buf.Bytes(), []byte("data")) {
		t.Fatal("payload missing")
	}

	// A writer that fails immediately exercises the header error path.
	bad := tar.NewWriter(failingWriter{})
	if err := writeTarBytes(bad, "x", []byte("data"), now()); err == nil {
		t.Fatal("expected header error")
	}

	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	// Declared size larger than the file: the explicit short-copy guard fires.
	buf.Reset()
	tw = tar.NewWriter(&buf)
	if err := writeTarFile(tw, Member{Name: "f", Size: 10}, path, now()); err == nil {
		t.Fatal("expected short copy error")
	}
}

func TestCountBodiesCallbackError(t *testing.T) {
	setSeam(t, &walkPath, func(root string, fn walkFunc) error {
		return fn(filepath.Join(root, "bundle"), nil, errors.New("boom"))
	})
	if _, err := countBodies(t.TempDir()); err == nil {
		t.Fatal("walk callback error ignored")
	}
}

func TestWriteBundleTarFailures(t *testing.T) {
	boom := errors.New("boom")
	root := newBundle(t)
	ctx := context.Background()
	realTar := func(w io.Writer) tarWriter { return tar.NewWriter(w) }

	canceled, cancel := context.WithCancel(ctx)
	cancel()
	if err := writeBundleTar(canceled, root, io.Discard); err == nil {
		t.Fatal("canceled context ignored")
	}

	setSeam(t, &maxArchiveMembers, 1)
	if err := writeBundleTar(ctx, root, io.Discard); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("member limit = %v", err)
	}
	setSeam(t, &maxArchiveMembers, 200000)

	setSeam(t, &walkPath, func(root string, fn walkFunc) error {
		return fn(filepath.Join(root, "bundle"), nil, boom)
	})
	if err := writeBundleTar(ctx, root, io.Discard); err == nil {
		t.Fatal("walk callback error ignored")
	}
	setSeam(t, &walkPath, filepath.WalkDir)

	setSeam(t, &relPath, func(string, string) (string, error) { return "", boom })
	if err := writeBundleTar(ctx, root, io.Discard); err == nil {
		t.Fatal("rel error ignored")
	}
	setSeam(t, &relPath, filepath.Rel)

	setSeam(t, &walkPath, func(root string, fn walkFunc) error {
		return fn(filepath.Join(root, "x"), fakeEntry{name: "x", infoErr: boom}, nil)
	})
	if err := writeBundleTar(ctx, root, io.Discard); err == nil {
		t.Fatal("info error ignored")
	}
	setSeam(t, &walkPath, filepath.WalkDir)

	setSeam(t, &openPath, func(string) (*os.File, error) { return nil, boom })
	if err := writeBundleTar(ctx, root, io.Discard); err == nil {
		t.Fatal("open error ignored")
	}
	setSeam(t, &openPath, os.Open)

	setSeam(t, &newTarWriter, func(io.Writer) tarWriter { return &fakeTarWriter{headerErr: boom} })
	if err := writeBundleTar(ctx, root, io.Discard); err == nil {
		t.Fatal("header error ignored")
	}
	// A root that holds a single file reaches the regular-file header branch
	// before any directory header, so the same failure covers both writes.
	flat := t.TempDir()
	writeTestFile(t, filepath.Join(flat, "x.md"), "x")
	if err := writeBundleTar(ctx, flat, io.Discard); err == nil {
		t.Fatal("file header error ignored")
	}
	setSeam(t, &newTarWriter, func(io.Writer) tarWriter { return &fakeTarWriter{writeErr: boom} })
	if err := writeBundleTar(ctx, root, io.Discard); err == nil {
		t.Fatal("copy error ignored")
	}
	setSeam(t, &newTarWriter, realTar)
	if err := writeBundleTar(ctx, root, io.Discard); err != nil {
		t.Fatalf("round trip = %v", err)
	}
}

func TestWriteOuterFailures(t *testing.T) {
	boom := errors.New("boom")
	manifest := testManifest([]byte("meta"), []byte("bundle"))
	metaPath := filepath.Join(t.TempDir(), "metadata.json")
	if err := os.WriteFile(metaPath, []byte("meta"), 0o600); err != nil {
		t.Fatal(err)
	}
	bundlePath := filepath.Join(t.TempDir(), "bundle.tar")
	if err := os.WriteFile(bundlePath, []byte("bundle"), 0o600); err != nil {
		t.Fatal(err)
	}

	setSeam(t, &newTarWriter, func(io.Writer) tarWriter { return &fakeTarWriter{headerErr: boom} })
	if err := writeOuter(io.Discard, manifest, metaPath, bundlePath); err == nil {
		t.Fatal("manifest header error ignored")
	}

	setSeam(t, &newTarWriter, func(io.Writer) tarWriter { return &fakeTarWriter{closeErr: boom} })
	if err := writeOuter(io.Discard, manifest, metaPath, bundlePath); err == nil {
		t.Fatal("tar close error ignored")
	}

	setSeam(t, &newTarWriter, func(w io.Writer) tarWriter { return tar.NewWriter(w) })
	setSeam(t, &newGzipWriter, func(io.Writer) gzipWriter { return &fakeGzipWriter{closeErr: boom} })
	if err := writeOuter(io.Discard, manifest, metaPath, bundlePath); err == nil {
		t.Fatal("gzip close error ignored")
	}
}

func TestTarMemberWriterFailures(t *testing.T) {
	boom := errors.New("boom")
	if err := writeTarBytes(&fakeTarWriter{headerErr: boom}, "x", []byte("1"), now()); err == nil {
		t.Fatal("header error ignored")
	}
	if err := writeTarBytes(&fakeTarWriter{writeErr: boom}, "x", []byte("1"), now()); err == nil {
		t.Fatal("write error ignored")
	}

	path := filepath.Join(t.TempDir(), "f")
	if err := os.WriteFile(path, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeTarFile(&fakeTarWriter{headerErr: boom}, Member{Name: "f", Size: 3}, path, now()); err == nil {
		t.Fatal("file header error ignored")
	}
	if err := writeTarFile(&fakeTarWriter{writeErr: boom}, Member{Name: "f", Size: 3}, path, now()); err == nil {
		t.Fatal("file copy error ignored")
	}
	short := filepath.Join(t.TempDir(), "short")
	if err := os.WriteFile(short, []byte("a"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writeTarFile(&fakeTarWriter{}, Member{Name: "f", Size: 3}, short, now()); err == nil {
		t.Fatal("short member accepted")
	}
	setSeam(t, &openPath, func(string) (*os.File, error) { return nil, boom })
	if err := writeTarFile(&fakeTarWriter{}, Member{Name: "f", Size: 3}, path, now()); err == nil {
		t.Fatal("open error ignored")
	}
}

func TestCreateShiftsPastAnOccupiedMillisecond(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC)
	setSeam(t, &now, func() time.Time { return at })
	dir := t.TempDir()
	deps := Deps{
		BundleRoot: newBundle(t),
		Meta:       seededMeta(t),
		Head:       func() (string, error) { return "deadbeef", nil },
	}

	first, err := Create(context.Background(), deps, CreateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("first create: %v", err)
	}
	second, err := Create(context.Background(), deps, CreateOptions{Dir: dir})
	if err != nil {
		t.Fatalf("second create: %v", err)
	}
	want := at.Add(time.Millisecond)
	if second.Name != ArchiveName(want) || !second.CreatedAt.Equal(want) {
		t.Fatalf("second = %+v, want name %q at %v", second, ArchiveName(want), want)
	}

	// The occupied name must still hold the first archive, intact.
	archive, err := Open(filepath.Join(dir, first.Name))
	if err != nil {
		t.Fatalf("first archive was replaced: %v", err)
	}
	archive.Close()
}

func TestFreeArchiveNameErrors(t *testing.T) {
	boom := errors.New("boom")
	setSeam(t, &statPath, func(string) (os.FileInfo, error) { return nil, boom })
	if _, _, err := freeArchiveName(t.TempDir(), time.Now()); err == nil {
		t.Fatal("stat error ignored")
	}

	// A stat that keeps reporting an existing file exhausts the bounded search.
	setSeam(t, &statPath, func(string) (os.FileInfo, error) { return nil, nil })
	if _, _, err := freeArchiveName(t.TempDir(), time.Now()); !errors.Is(err, ErrNameExhausted) {
		t.Fatalf("occupied names = %v", err)
	}
}

func TestPublishArchiveNeverReplaces(t *testing.T) {
	dir := t.TempDir()
	final := filepath.Join(dir, "archive.tar.gz")
	first := filepath.Join(dir, "first.tmp")
	second := filepath.Join(dir, "second.tmp")
	if err := os.WriteFile(first, []byte("first"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(second, []byte("second"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := publishArchive(first, final); err != nil {
		t.Fatalf("publish: %v", err)
	}
	if _, err := os.Stat(first); !os.IsNotExist(err) {
		t.Fatalf("temporary name survived publish: %v", err)
	}
	if err := publishArchive(second, final); !errors.Is(err, ErrArchiveExists) {
		t.Fatalf("occupied name = %v", err)
	}
	if data, err := os.ReadFile(final); err != nil || string(data) != "first" {
		t.Fatalf("existing archive was replaced: %q (%v)", data, err)
	}
	if _, err := os.Stat(second); err != nil {
		t.Fatalf("temporary file must stay for the caller to clean up: %v", err)
	}
}

func TestPublishArchiveFallsBackWithoutHardLinks(t *testing.T) {
	boom := errors.New("boom")
	setSeam(t, &linkPath, func(string, string) error { return boom })
	dir := t.TempDir()
	final := filepath.Join(dir, "archive.tar.gz")
	tmp := filepath.Join(dir, "one.tmp")
	if err := os.WriteFile(tmp, []byte("one"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := publishArchive(tmp, final); err != nil {
		t.Fatalf("fallback publish: %v", err)
	}
	if data, err := os.ReadFile(final); err != nil || string(data) != "one" {
		t.Fatalf("fallback archive = %q (%v)", data, err)
	}

	// The fallback still refuses an occupied name instead of overwriting.
	other := filepath.Join(dir, "two.tmp")
	if err := os.WriteFile(other, []byte("two"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := publishArchive(other, final); !errors.Is(err, ErrArchiveExists) {
		t.Fatalf("occupied fallback = %v", err)
	}
	if data, err := os.ReadFile(final); err != nil || string(data) != "one" {
		t.Fatalf("fallback replaced the archive: %q (%v)", data, err)
	}

	// A name probe that fails for a reason other than "missing" is an error.
	setSeam(t, &statPath, func(string) (os.FileInfo, error) { return nil, boom })
	if err := publishArchive(other, filepath.Join(dir, "three.tar.gz")); err == nil {
		t.Fatal("stat failure ignored")
	}

	// A rename failure in the fallback is reported to the caller.
	setSeam(t, &statPath, os.Stat)
	setSeam(t, &renamePath, func(string, string) error { return boom })
	if err := publishArchive(other, filepath.Join(dir, "four.tar.gz")); err == nil {
		t.Fatal("rename failure ignored")
	}
}
