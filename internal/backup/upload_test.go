package backup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func validArchiveBytes(t *testing.T) ([]byte, string) {
	t.Helper()
	metaBytes := []byte(`{"format_version":1}`)
	bundleBytes := makeTar(t, []tarEntry{{name: "a/b.md", typ: 0, data: []byte("body")}})
	created := time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC)
	manifest := testManifest(metaBytes, bundleBytes)
	manifest.CreatedAt = created
	path := buildArchive(t, t.TempDir(), manifest,
		map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
		[]string{memberMetadata, memberBundle})
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return raw, ArchiveName(created)
}

func TestImportPublishesVerifiedArchive(t *testing.T) {
	raw, name := validArchiveBytes(t)
	dir := filepath.Join(t.TempDir(), "backups")
	rec, err := Import(dir, name, bytes.NewReader(raw))
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if rec.Name != name || rec.SizeBytes != int64(len(raw)) || rec.Counts.Concepts != 1 {
		t.Fatalf("record = %+v", rec)
	}
	info, err := os.Stat(filepath.Join(dir, name))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("archive = %v (%v)", info, err)
	}
	if _, err := Import(dir, name, bytes.NewReader(raw)); !errors.Is(err, ErrArchiveExists) {
		t.Fatalf("duplicate = %v", err)
	}
	if _, err := Import(dir, "../escape.tar.gz", bytes.NewReader(raw)); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("bad name = %v", err)
	}
}

func TestImportFailures(t *testing.T) {
	raw, name := validArchiveBytes(t)
	boom := errors.New("boom")

	t.Run("mkdir", func(t *testing.T) {
		setSeam(t, &mkdirAll, func(string, os.FileMode) error { return boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("mkdir failure ignored")
		}
	})

	t.Run("stat", func(t *testing.T) {
		setSeam(t, &statPath, func(string) (os.FileInfo, error) { return nil, boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("stat failure ignored")
		}
	})

	t.Run("temp", func(t *testing.T) {
		setSeam(t, &createTemp, func(string, string) (*os.File, error) { return nil, boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("temp failure ignored")
		}
	})

	t.Run("copy", func(t *testing.T) {
		if _, err := Import(t.TempDir(), name, failingReader{}); err == nil {
			t.Fatal("copy failure ignored")
		}
	})

	t.Run("too large", func(t *testing.T) {
		setSeam(t, &MaxUploadBytes, int64(8))
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); !errors.Is(err, ErrTooLarge) {
			t.Fatalf("size = %v", err)
		}
	})

	t.Run("sync", func(t *testing.T) {
		setSeam(t, &syncFile, func(*os.File) error { return boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("sync failure ignored")
		}
	})

	t.Run("close", func(t *testing.T) {
		setSeam(t, &closeFile, func(*os.File) error { return boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("close failure ignored")
		}
	})

	t.Run("chmod", func(t *testing.T) {
		setSeam(t, &chmodPath, func(string, os.FileMode) error { return boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("chmod failure ignored")
		}
	})

	t.Run("verify", func(t *testing.T) {
		if _, err := Import(t.TempDir(), name, bytes.NewReader([]byte("not an archive"))); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("verify = %v", err)
		}
	})

	t.Run("archive close", func(t *testing.T) {
		setSeam(t, &removePath, func(string) error { return boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("archive close failure ignored")
		}
	})

	t.Run("publish", func(t *testing.T) {
		// Rename is only reached when hard links are unavailable; both failing
		// keeps the publish error observable.
		setSeam(t, &linkPath, func(string, string) error { return boom })
		setSeam(t, &renamePath, func(string, string) error { return boom })
		if _, err := Import(t.TempDir(), name, bytes.NewReader(raw)); err == nil {
			t.Fatal("publish failure ignored")
		}
	})
}
