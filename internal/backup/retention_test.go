package backup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestListSortsAndSkips(t *testing.T) {
	dir := t.TempDir()
	old := ArchiveName(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC))
	neo := ArchiveName(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC))
	for _, name := range []string{old, neo} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, "notes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "stray.txt"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	records, err := List(dir)
	if err != nil || len(records) != 2 || records[0].Name != neo || records[1].Name != old {
		t.Fatalf("records = %+v (%v)", records, err)
	}
	// Neither file is an archive: listing must still succeed, at zero counts,
	// but the record says the counts are unknown rather than zero.
	if records[0].GitHead != "" || records[0].Counts != (Counts{}) || !records[0].ManifestUnreadable {
		t.Fatalf("unreadable archive = %+v", records[0])
	}

	missing, err := List(filepath.Join(dir, "absent"))
	if err != nil || len(missing) != 0 {
		t.Fatalf("missing = %+v (%v)", missing, err)
	}
}

func TestListReadsManifest(t *testing.T) {
	dir := t.TempDir()
	manifest := testManifest([]byte("meta"), []byte("bundle"))
	manifest.GitHead = "deadbeef"
	manifest.Counts = Counts{Concepts: 2, ACL: 1, Fingerprints: 3, Cursors: 4, Bodies: 2}
	buildArchive(t, dir, manifest, map[string][]byte{
		memberMetadata: []byte("meta"),
		memberBundle:   []byte("bundle"),
	}, []string{memberMetadata, memberBundle})

	records, err := List(dir)
	if err != nil || len(records) != 1 {
		t.Fatalf("records = %+v (%v)", records, err)
	}
	if records[0].GitHead != manifest.GitHead || records[0].Counts != manifest.Counts {
		t.Fatalf("record = %+v, manifest = %+v", records[0], manifest)
	}
	if records[0].ManifestUnreadable {
		t.Fatalf("readable archive marked unreadable: %+v", records[0])
	}
}

func TestListerCachesManifests(t *testing.T) {
	dir := t.TempDir()
	manifest := testManifest([]byte("meta"), []byte("bundle"))
	manifest.GitHead = "deadbeef"
	manifest.Counts = Counts{Concepts: 2, Bodies: 2}
	buildArchive(t, dir, manifest, map[string][]byte{
		memberMetadata: []byte("meta"),
		memberBundle:   []byte("bundle"),
	}, []string{memberMetadata, memberBundle})

	lister := &Lister{}
	first, err := lister.List(dir)
	if err != nil || len(first) != 1 || first[0].Counts != manifest.Counts || first[0].ManifestUnreadable {
		t.Fatalf("first list = %+v (%v)", first, err)
	}

	// Rewrite the archive with the same byte length and restore the mtime: a
	// cached listing must not reopen it, even though it is now garbage.
	path := filepath.Join(dir, first[0].Name)
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte("x"), len(raw)), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(path, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	cached, err := lister.List(dir)
	if err != nil || len(cached) != 1 || cached[0].Counts != manifest.Counts || cached[0].ManifestUnreadable {
		t.Fatalf("cached list = %+v (%v)", cached, err)
	}

	// A changed mtime invalidates the entry and the damaged manifest surfaces.
	touched := info.ModTime().Add(time.Second)
	if err := os.Chtimes(path, touched, touched); err != nil {
		t.Fatal(err)
	}
	fresh, err := lister.List(dir)
	if err != nil || len(fresh) != 1 || !fresh[0].ManifestUnreadable || fresh[0].Counts != (Counts{}) {
		t.Fatalf("fresh list = %+v (%v)", fresh, err)
	}

	// A removed archive disappears and its cache entry is evicted.
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	gone, err := lister.List(dir)
	if err != nil || len(gone) != 0 {
		t.Fatalf("after remove = %+v (%v)", gone, err)
	}
}

func TestListErrors(t *testing.T) {
	boom := errors.New("boom")
	setSeam(t, &readDirPath, func(string) ([]os.DirEntry, error) { return nil, boom })
	if _, err := List(t.TempDir()); err == nil {
		t.Fatal("readdir error ignored")
	}

	name := ArchiveName(time.Now())
	setSeam(t, &readDirPath, func(string) ([]os.DirEntry, error) {
		return []os.DirEntry{fakeEntry{name: name, infoErr: boom}}, nil
	})
	if _, err := List(t.TempDir()); err == nil {
		t.Fatal("info error ignored")
	}
}

func TestListerListErrors(t *testing.T) {
	setSeam(t, &readDirPath, func(string) ([]os.DirEntry, error) { return nil, errors.New("boom") })
	if _, err := (&Lister{}).List(t.TempDir()); err == nil {
		t.Fatal("readdir error ignored")
	}
}

func TestPrune(t *testing.T) {
	dir := t.TempDir()
	names := []string{
		ArchiveName(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)),
		ArchiveName(time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC)),
		ArchiveName(time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)),
	}
	for _, name := range names {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if removed, err := Prune(dir, 0); removed != 0 || err != nil {
		t.Fatalf("disabled = %d (%v)", removed, err)
	}
	removed, err := Prune(dir, 2)
	if err != nil || removed != 1 {
		t.Fatalf("prune = %d (%v)", removed, err)
	}
	if records, _ := List(dir); len(records) != 2 {
		t.Fatalf("kept = %+v", records)
	}
}

func TestPruneErrors(t *testing.T) {
	boom := errors.New("boom")
	setSeam(t, &readDirPath, func(string) ([]os.DirEntry, error) { return nil, boom })
	if _, err := Prune(t.TempDir(), 1); err == nil {
		t.Fatal("list error ignored")
	}

	dir := t.TempDir()
	for _, at := range []time.Time{
		time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC),
		time.Date(2026, 2, 1, 0, 0, 0, 0, time.UTC),
	} {
		if err := os.WriteFile(filepath.Join(dir, ArchiveName(at)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	setSeam(t, &removePath, func(string) error { return boom })
	if _, err := Prune(dir, 1); err == nil {
		t.Fatal("remove error ignored")
	}
}
