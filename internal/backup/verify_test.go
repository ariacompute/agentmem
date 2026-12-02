package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"agentmem/internal/meta"
)

func hexDigest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func testState() meta.BackupState {
	return meta.BackupState{
		FormatVersion: meta.BackupStateVersion,
		Concepts: []meta.ConceptMeta{{
			ConceptID: "a/b", ContentHash: "hash", Visibility: "public", Status: "stable",
		}},
	}
}

func testManifest(metadata, bundle []byte) Manifest {
	return Manifest{
		Format:        FormatName,
		FormatVersion: FormatVersion,
		CreatedAt:     time.Date(2026, 12, 2, 10, 15, 0, 0, time.UTC),
		Counts:        Counts{Concepts: 1, Bodies: 1},
		Members: []Member{
			{Name: memberMetadata, Size: int64(len(metadata)), SHA256: hexDigest(metadata)},
			{Name: memberBundle, Size: int64(len(bundle)), SHA256: hexDigest(bundle)},
		},
	}
}

type tarEntry struct {
	name string
	typ  byte
	mode int64
	size int64
	data []byte
	link string
}

func makeTar(t *testing.T, entries []tarEntry) []byte {
	t.Helper()
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)
	for _, e := range entries {
		h := &tar.Header{Name: e.name, Typeflag: e.typ, Mode: e.mode, Size: e.size, Linkname: e.link}
		if e.typ == 0 {
			h.Typeflag = tar.TypeReg
		}
		if h.Typeflag == tar.TypeReg && e.size == 0 {
			h.Size = int64(len(e.data))
		}
		if err := tw.WriteHeader(h); err != nil {
			t.Fatalf("tar header %q: %v", e.name, err)
		}
		if e.typ == tar.TypeReg || e.typ == 0 {
			_, _ = tw.Write(e.data)
		}
	}
	_ = tw.Close()
	return buf.Bytes()
}

func buildArchive(t *testing.T, dir string, manifest Manifest, members map[string][]byte, order []string) string {
	t.Helper()
	path := filepath.Join(dir, ArchiveName(manifest.CreatedAt))
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	encoded, _ := json.Marshal(manifest)
	if err := writeTarBytes(tw, memberManifest, encoded, manifest.CreatedAt); err != nil {
		t.Fatal(err)
	}
	for _, name := range order {
		data := members[name]
		if err := writeTarBytes(tw, name, data, manifest.CreatedAt); err != nil {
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

func TestOpenRejectsMalformedArchives(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	bundleBytes := makeTar(t, []tarEntry{{name: "a/b.md", typ: tar.TypeReg, data: []byte("x")}})
	good := testManifest(metaBytes, bundleBytes)

	badFirst := filepath.Join(t.TempDir(), "bad.tar.gz")
	f, _ := os.Create(badFirst)
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	_ = writeTarBytes(tw, "x", []byte("x"), time.Now())
	_ = tw.Close()
	_ = gz.Close()
	_ = f.Close()

	notGzip := filepath.Join(t.TempDir(), "not.tar.gz")
	if err := os.WriteFile(notGzip, []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty.tar.gz")
	var emptyBuf bytes.Buffer
	gzEmpty := gzip.NewWriter(&emptyBuf)
	_ = gzEmpty.Close()
	if err := os.WriteFile(empty, emptyBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	cases := map[string]string{
		"missing":      filepath.Join(t.TempDir(), "missing.tar.gz"),
		"not gzip":     notGzip,
		"empty":        empty,
		"first member": badFirst,
	}
	for name, path := range cases {
		if _, err := Open(path); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}

	dir := t.TempDir()
	invalidManifestJSON := buildArchive(t, dir, Manifest{}, map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
		[]string{memberMetadata, memberBundle})
	if _, err := Open(invalidManifestJSON); err == nil {
		t.Fatal("invalid manifest accepted")
	}

	cases2 := map[string]struct {
		manifest Manifest
		members  map[string][]byte
		order    []string
	}{
		"metadata checksum": {
			manifest: func() Manifest { m := cloneManifest(good); m.Members[0].SHA256 = hexDigest([]byte("x")); return m }(),
			members:  map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
			order:    []string{memberMetadata, memberBundle},
		},
		"metadata json": {
			manifest: func() Manifest {
				m := cloneManifest(good)
				bad := []byte("{")
				m.Members[0].Size = int64(len(bad))
				m.Members[0].SHA256 = hexDigest(bad)
				return m
			}(),
			members: map[string][]byte{memberMetadata: []byte("{"), memberBundle: bundleBytes},
			order:   []string{memberMetadata, memberBundle},
		},
		"invalid state": {
			manifest: func() Manifest {
				m := cloneManifest(good)
				bad := []byte(`{"format_version":1,"concepts":[{"concept_id":"index","visibility":"public","status":"stable"}]}`)
				m.Members[0].Size = int64(len(bad))
				m.Members[0].SHA256 = hexDigest(bad)
				return m
			}(),
			members: map[string][]byte{memberMetadata: []byte(`{"format_version":1,"concepts":[{"concept_id":"index","visibility":"public","status":"stable"}]}`), memberBundle: bundleBytes},
			order:   []string{memberMetadata, memberBundle},
		},
		"bundle checksum": {
			manifest: func() Manifest { m := cloneManifest(good); m.Members[1].SHA256 = hexDigest([]byte("x")); return m }(),
			members:  map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
			order:    []string{memberMetadata, memberBundle},
		},
		"duplicate": {
			manifest: cloneManifest(good),
			members:  map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
			order:    []string{memberMetadata, memberMetadata, memberBundle},
		},
		"unknown": {
			manifest: cloneManifest(good),
			members:  map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes, "x": []byte("x")},
			order:    []string{memberMetadata, "x", memberBundle},
		},
		"missing member": {
			manifest: cloneManifest(good),
			members:  map[string][]byte{memberMetadata: metaBytes},
			order:    []string{memberMetadata},
		},
		"unknown after bundle": {
			manifest: cloneManifest(good),
			members:  map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes, "x": []byte("x")},
			order:    []string{memberBundle, "x"},
		},
	}
	for name, tc := range cases2 {
		path := buildArchive(t, t.TempDir(), tc.manifest, tc.members, tc.order)
		if _, err := Open(path); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}

	// A non-regular outer member.
	var buf bytes.Buffer
	gz2 := gzip.NewWriter(&buf)
	tw2 := tar.NewWriter(gz2)
	encoded, _ := json.Marshal(good)
	_ = writeTarBytes(tw2, memberManifest, encoded, good.CreatedAt)
	h := &tar.Header{Name: memberMetadata, Typeflag: tar.TypeDir, Mode: 0o755}
	_ = tw2.WriteHeader(h)
	_ = tw2.Close()
	_ = gz2.Close()
	nonRegular := filepath.Join(t.TempDir(), "dir-member.tar.gz")
	_ = os.WriteFile(nonRegular, buf.Bytes(), 0o600)
	if _, err := Open(nonRegular); err == nil {
		t.Fatal("directory member accepted")
	}
}

func TestOpenBounds(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	bundleBytes := makeTar(t, []tarEntry{{name: "a/b.md", typ: tar.TypeReg, data: []byte("x")}})
	good := testManifest(metaBytes, bundleBytes)
	path := buildArchive(t, t.TempDir(), good, map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
		[]string{memberMetadata, memberBundle})

	setSeam(t, &maxManifestBytes, int64(1))
	if _, err := Open(path); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("manifest bound = %v", err)
	}
	setSeam(t, &maxManifestBytes, int64(1<<20))
	setSeam(t, &maxMetadataBytes, int64(1))
	if _, err := Open(path); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("metadata bound = %v", err)
	}
	setSeam(t, &maxMetadataBytes, int64(256<<20))
	setSeam(t, &maxExtractBytes, int64(1))
	if _, err := Open(path); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("bundle bound = %v", err)
	}
	setSeam(t, &maxExtractBytes, int64(16<<30))
}

func TestOpenStagingFailures(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	bundleBytes := makeTar(t, []tarEntry{{name: "a/b.md", typ: tar.TypeReg, data: []byte("x")}})
	good := testManifest(metaBytes, bundleBytes)
	path := buildArchive(t, t.TempDir(), good, map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
		[]string{memberMetadata, memberBundle})

	setSeam(t, &createTemp, func(string, string) (*os.File, error) { return nil, errors.New("boom") })
	if _, err := Open(path); err == nil {
		t.Fatal("temp failure ignored")
	}
	setSeam(t, &createTemp, os.CreateTemp)
	setSeam(t, &closeFile, func(*os.File) error { return errors.New("boom") })
	if _, err := Open(path); err == nil {
		t.Fatal("close failure ignored")
	}
}

func TestOpenClose(t *testing.T) {
	var a *Archive
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a = &Archive{}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	a.bundlePath = filepath.Join(t.TempDir(), "missing")
	if err := a.Close(); err == nil {
		t.Fatal("expected remove error")
	}
}

func TestExtractBundleSafety(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	bundleBytes := makeTar(t, []tarEntry{
		{name: "a/", typ: tar.TypeDir, mode: 0o755},
		{name: "a/b.md", typ: tar.TypeReg, data: []byte("body")},
		{name: "a/zero", typ: tar.TypeReg, mode: 0},
	})
	good := testManifest(metaBytes, bundleBytes)
	path := buildArchive(t, t.TempDir(), good, map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
		[]string{memberMetadata, memberBundle})
	archive, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	dest := filepath.Join(t.TempDir(), "out")
	if err := archive.ExtractBundle(dest); err != nil {
		t.Fatalf("extract: %v", err)
	}
	if info, err := os.Stat(filepath.Join(dest, "a", "zero")); err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("zero-mode file = %v (%v)", info, err)
	}

	cases := []struct {
		name    string
		entries []tarEntry
		bounds  int64
	}{
		{name: "traversal", entries: []tarEntry{{name: "../x", typ: tar.TypeReg}}},
		{name: "absolute", entries: []tarEntry{{name: "/x", typ: tar.TypeReg}}},
		{name: "backslash", entries: []tarEntry{{name: `a\b`, typ: tar.TypeReg}}},
		{name: "double slash", entries: []tarEntry{{name: "a//b", typ: tar.TypeReg}}},
		{name: "dot", entries: []tarEntry{{name: ".", typ: tar.TypeReg}}},
		{name: "duplicate", entries: []tarEntry{
			{name: "a", typ: tar.TypeReg, data: []byte("1")},
			{name: "a", typ: tar.TypeReg, data: []byte("2")},
		}},
		{name: "symlink", entries: []tarEntry{{name: "a", typ: tar.TypeSymlink, link: "b"}}},
		{name: "too large", entries: []tarEntry{{name: "a", typ: tar.TypeReg, data: []byte("1234")}}, bounds: 3},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.bounds > 0 {
				setSeam(t, &maxExtractBytes, tc.bounds)
			}
			raw := makeTar(t, tc.entries)
			a := &Archive{bundlePath: filepath.Join(t.TempDir(), "bundle.tar")}
			if err := os.WriteFile(a.bundlePath, raw, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
				t.Fatal("expected error")
			}
		})
	}

	a := &Archive{bundlePath: filepath.Join(t.TempDir(), "bundle.tar")}
	if err := os.WriteFile(a.bundlePath, []byte("not tar"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("bad tar accepted")
	}
	a.bundlePath = filepath.Join(t.TempDir(), "missing")
	if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("missing bundle accepted")
	}
	setSeam(t, &mkdirAll, func(string, os.FileMode) error { return errors.New("boom") })
	if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("mkdir failure ignored")
	}
	setSeam(t, &mkdirAll, os.MkdirAll)
	setSeam(t, &openCreate, func(string, int, os.FileMode) (*os.File, error) { return nil, errors.New("boom") })
	raw := makeTar(t, []tarEntry{{name: "a", typ: tar.TypeReg, data: []byte("1")}})
	a.bundlePath = filepath.Join(t.TempDir(), "bundle.tar")
	_ = os.WriteFile(a.bundlePath, raw, 0o600)
	if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
		t.Fatal("create failure ignored")
	}
}

func TestExtractBundleMemberLimit(t *testing.T) {
	setSeam(t, &maxArchiveMembers, 1)
	a := &Archive{bundlePath: filepath.Join(t.TempDir(), "bundle.tar")}
	raw := makeTar(t, []tarEntry{
		{name: "a", typ: tar.TypeReg, data: []byte("1")},
		{name: "b", typ: tar.TypeReg, data: []byte("2")},
	})
	if err := os.WriteFile(a.bundlePath, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("limit = %v", err)
	}
}

func TestReadBundleErrorsAndSkipping(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.md"), "a")
	writeTestFile(t, filepath.Join(root, "index.md"), "i")
	writeTestFile(t, filepath.Join(root, "log.md"), "l")
	writeTestFile(t, filepath.Join(root, ".git", "HEAD"), "h")
	writeTestFile(t, filepath.Join(root, "res.sql"), "s")
	files, err := ReadBundle(root)
	if err != nil || len(files) != 2 {
		t.Fatalf("files = %+v (%v)", files, err)
	}

	setSeam(t, &walkPath, func(string, walkFunc) error { return errors.New("boom") })
	if _, err := ReadBundle(root); err == nil {
		t.Fatal("walk failure ignored")
	}
	setSeam(t, &walkPath, filepath.WalkDir)
	setSeam(t, &readPath, func(string) ([]byte, error) { return nil, errors.New("boom") })
	if _, err := ReadBundle(root); err == nil {
		t.Fatal("read failure ignored")
	}
	setSeam(t, &readPath, os.ReadFile)

	link := filepath.Join(t.TempDir(), "bundle")
	_ = os.MkdirAll(link, 0o755)
	if err := os.Symlink(filepath.Join(root, "a.md"), filepath.Join(link, "link.md")); err != nil {
		t.Skipf("symlink unavailable: %v", err)
	}
	if _, err := ReadBundle(link); err == nil {
		t.Fatal("symlink accepted")
	}

	badID := t.TempDir()
	writeTestFile(t, filepath.Join(badID, ".md"), "x")
	if _, err := ReadBundle(badID); err == nil {
		t.Fatal("empty concept id accepted")
	}

	big := t.TempDir()
	writeTestFile(t, filepath.Join(big, "a.md"), "1234")
	setSeam(t, &maxExtractBytes, int64(3))
	if _, err := ReadBundle(big); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("bound = %v", err)
	}
}

func TestReadLimitedAndDecodeStrict(t *testing.T) {
	if _, err := readLimited(bytes.NewReader([]byte("1234")), 3); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("limit = %v", err)
	}
	if _, err := readLimited(failingReader{}, 3); err == nil {
		t.Fatal("read error ignored")
	}
	var dst struct {
		A int `json:"a"`
	}
	if err := decodeStrict([]byte(`{"a":1}`), &dst); err != nil || dst.A != 1 {
		t.Fatalf("decode = %+v (%v)", dst, err)
	}
	if err := decodeStrict([]byte(`{"a":1,"b":2}`), &dst); err == nil {
		t.Fatal("unknown field accepted")
	}
	if err := decodeStrict([]byte(`{"a":1} trailing`), &dst); err == nil {
		t.Fatal("trailing data accepted")
	}
	if err := decodeStrict([]byte(`{`), &dst); err == nil {
		t.Fatal("invalid json accepted")
	}
}

func TestArchiveRel(t *testing.T) {
	for _, name := range []string{"", "a\\b", "a//b", "../a", "a/../b", "/a", ".", "a\x00b"} {
		if _, err := archiveRel(name); err == nil {
			t.Fatalf("%q accepted", name)
		}
	}
	if got, err := archiveRel("a/./b"); err != nil || got != "a/b" {
		t.Fatalf("clean = %q (%v)", got, err)
	}
}

func TestOpenManifestDecodeFailures(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	bundleBytes := makeTar(t, []tarEntry{{name: "a/b.md", typ: tar.TypeReg, data: []byte("x")}})
	for name, manifest := range map[string][]byte{
		"invalid json":  []byte("{"),
		"unknown field": []byte(`{"format":"agentmem-backup","extra":1}`),
	} {
		path := buildRawArchive(t, manifest, map[string][]byte{
			memberMetadata: metaBytes, memberBundle: bundleBytes,
		}, []string{memberMetadata, memberBundle})
		if _, err := Open(path); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("%s = %v", name, err)
		}
	}
}

func TestOpenCorruptTarAfterManifest(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	encoded, _ := json.Marshal(cloneManifest(testManifest(metaBytes, nil)))
	path := filepath.Join(t.TempDir(), "corrupt.tar.gz")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	if err := writeTarBytes(tw, memberManifest, encoded, time.Now()); err != nil {
		t.Fatal(err)
	}
	// Raw bytes inside the tar stream make the next header unreadable.
	if _, err := gz.Write(bytes.Repeat([]byte{0xff}, 600)); err != nil {
		t.Fatal(err)
	}
	_ = tw.Close()
	_ = gz.Close()
	_ = f.Close()
	if _, err := Open(path); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("corrupt = %v", err)
	}
}

func TestOpenBundleStagingWriteFailure(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	bundleBytes := makeTar(t, []tarEntry{{name: "a/b.md", typ: tar.TypeReg, data: []byte("x")}})
	path := buildArchive(t, t.TempDir(), testManifest(metaBytes, bundleBytes),
		map[string][]byte{memberMetadata: metaBytes, memberBundle: bundleBytes},
		[]string{memberMetadata, memberBundle})

	closed, err := os.CreateTemp(t.TempDir(), "closed-*")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	setSeam(t, &createTemp, func(string, string) (*os.File, error) { return closed, nil })
	if _, err := Open(path); err == nil {
		t.Fatal("write failure ignored")
	}
}

func TestExtractBundleDirectoryFailures(t *testing.T) {
	boom := errors.New("boom")
	cases := []struct {
		name    string
		entries []tarEntry
	}{
		{name: "dir", entries: []tarEntry{{name: "d/", typ: tar.TypeDir, mode: 0o755}}},
		{name: "parent", entries: []tarEntry{{name: "d/f", typ: tar.TypeReg, data: []byte("x")}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			a := &Archive{bundlePath: filepath.Join(t.TempDir(), "bundle.tar")}
			if err := os.WriteFile(a.bundlePath, makeTar(t, tc.entries), 0o600); err != nil {
				t.Fatal(err)
			}
			calls := 0
			setSeam(t, &mkdirAll, func(path string, mode os.FileMode) error {
				calls++
				if calls > 1 {
					return boom
				}
				return os.MkdirAll(path, mode)
			})
			if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
				t.Fatal("mkdir failure ignored")
			}
		})
	}
}

func TestExtractBundleFileWriteAndCloseFailures(t *testing.T) {
	raw := makeTar(t, []tarEntry{{name: "a", typ: tar.TypeReg, data: []byte("x")}})

	t.Run("write", func(t *testing.T) {
		a := &Archive{bundlePath: filepath.Join(t.TempDir(), "bundle.tar")}
		if err := os.WriteFile(a.bundlePath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		ro := filepath.Join(t.TempDir(), "readonly")
		if err := os.WriteFile(ro, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		f, err := os.Open(ro)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = f.Close() })
		setSeam(t, &openCreate, func(string, int, os.FileMode) (*os.File, error) { return f, nil })
		if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
			t.Fatal("write failure ignored")
		}
	})

	t.Run("close", func(t *testing.T) {
		a := &Archive{bundlePath: filepath.Join(t.TempDir(), "bundle.tar")}
		if err := os.WriteFile(a.bundlePath, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		setSeam(t, &closeFile, func(*os.File) error { return errors.New("boom") })
		if err := a.ExtractBundle(filepath.Join(t.TempDir(), "out")); err == nil {
			t.Fatal("close failure ignored")
		}
	})
}

func TestReadBundleEntryErrors(t *testing.T) {
	root := t.TempDir()
	writeTestFile(t, filepath.Join(root, "a.md"), "a")

	setSeam(t, &walkPath, func(root string, fn walkFunc) error {
		return fn(filepath.Join(root, "a.md"), nil, errors.New("boom"))
	})
	if _, err := ReadBundle(root); err == nil {
		t.Fatal("callback error ignored")
	}

	setSeam(t, &walkPath, func(root string, fn walkFunc) error {
		return fn(filepath.Join(root, "a.md"), fakeEntry{name: "a.md", infoErr: errors.New("boom")}, nil)
	})
	if _, err := ReadBundle(root); err == nil {
		t.Fatal("info error ignored")
	}

	setSeam(t, &walkPath, filepath.WalkDir)
	setSeam(t, &relPath, func(string, string) (string, error) { return "", errors.New("boom") })
	if _, err := ReadBundle(root); err == nil {
		t.Fatal("rel error ignored")
	}
}

func TestReadManifest(t *testing.T) {
	metaBytes, _ := json.Marshal(testState())
	bundleBytes := makeTar(t, []tarEntry{{name: "a/b.md", typ: tar.TypeReg, data: []byte("x")}})

	// Success only needs the first member; the bundle is never staged.
	dir := t.TempDir()
	manifest := testManifest(metaBytes, bundleBytes)
	manifest.GitHead = "deadbeef"
	good := buildArchive(t, dir, manifest, map[string][]byte{
		memberMetadata: metaBytes,
		memberBundle:   bundleBytes,
	}, []string{memberMetadata, memberBundle})
	got, err := readManifest(good)
	if err != nil || got.GitHead != "deadbeef" || got.Counts != manifest.Counts {
		t.Fatalf("manifest = %+v (%v)", got, err)
	}

	notGzip := filepath.Join(t.TempDir(), "not.tar.gz")
	if err := os.WriteFile(notGzip, []byte("not gzip"), 0o600); err != nil {
		t.Fatal(err)
	}
	empty := filepath.Join(t.TempDir(), "empty.tar.gz")
	var emptyBuf bytes.Buffer
	gzEmpty := gzip.NewWriter(&emptyBuf)
	_ = gzEmpty.Close()
	if err := os.WriteFile(empty, emptyBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	badFirst := filepath.Join(t.TempDir(), "bad.tar.gz")
	f, err := os.Create(badFirst)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	_ = writeTarBytes(tw, "x", []byte("x"), time.Now())
	_ = tw.Close()
	_ = gz.Close()
	_ = f.Close()

	badJSON := buildRawArchive(t, []byte("{"), nil, nil)
	badFormatBytes, _ := json.Marshal(Manifest{Format: "other"})
	badFormat := buildRawArchive(t, badFormatBytes, nil, nil)

	for name, path := range map[string]string{
		"missing":      filepath.Join(t.TempDir(), "missing.tar.gz"),
		"not gzip":     notGzip,
		"empty":        empty,
		"first member": badFirst,
		"bad json":     badJSON,
		"bad format":   badFormat,
	} {
		if _, err := readManifest(path); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}

	setSeam(t, &maxManifestBytes, int64(1))
	if _, err := readManifest(good); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("oversized manifest = %v", err)
	}
	setSeam(t, &maxManifestBytes, int64(1<<20))

	setSeam(t, &openPath, func(string) (*os.File, error) { return nil, errors.New("boom") })
	if _, err := readManifest(good); err == nil {
		t.Fatal("open error ignored")
	}
}
