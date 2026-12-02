package backup

import (
	"archive/tar"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// fakeEntry drives walk callbacks that must observe a stat failure.
type fakeEntry struct {
	name    string
	dir     bool
	infoErr error
	info    os.FileInfo
}

func (f fakeEntry) Name() string               { return f.name }
func (f fakeEntry) IsDir() bool                { return f.dir }
func (f fakeEntry) Type() fs.FileMode          { return 0 }
func (f fakeEntry) Info() (os.FileInfo, error) { return f.info, f.infoErr }

// fakeTarWriter lets a test fail the header, payload or close step of an
// otherwise valid archive.
type fakeTarWriter struct {
	headerErr error
	writeErr  error
	closeErr  error
}

func (f *fakeTarWriter) WriteHeader(*tar.Header) error { return f.headerErr }
func (f *fakeTarWriter) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(p), nil
}
func (f *fakeTarWriter) Close() error { return f.closeErr }

type fakeGzipWriter struct {
	writeErr error
	closeErr error
}

func (f *fakeGzipWriter) Write(p []byte) (int, error) {
	if f.writeErr != nil {
		return 0, f.writeErr
	}
	return len(p), nil
}
func (f *fakeGzipWriter) Close() error { return f.closeErr }

// failingByteWriter accepts limit bytes and fails afterwards, which is how a
// tar writer surfaces an I/O error from the middle of a member.
type failingByteWriter struct {
	limit int
	seen  int
}

func (f *failingByteWriter) Write(p []byte) (int, error) {
	if f.seen+len(p) > f.limit {
		room := f.limit - f.seen
		f.seen = f.limit
		return room, errors.New("boom")
	}
	f.seen += len(p)
	return len(p), nil
}

// cloneManifest copies the member slice so table-driven cases cannot mutate
// each other through the shared backing array.
func cloneManifest(m Manifest) Manifest {
	m.Members = append([]Member(nil), m.Members...)
	return m
}

// buildRawArchive writes a canonical outer tar whose manifest bytes are given
// verbatim, so the manifest decoder can be exercised on its own.
func buildRawArchive(t *testing.T, manifestBytes []byte, members map[string][]byte, order []string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "raw.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := newGzipWriter(f)
	tw := newTarWriter(gz)
	if err := writeTarBytes(tw, memberManifest, manifestBytes, time.Now()); err != nil {
		t.Fatal(err)
	}
	for _, name := range order {
		if err := writeTarBytes(tw, name, members[name], time.Now()); err != nil {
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
	return path
}
