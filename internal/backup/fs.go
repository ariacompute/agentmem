package backup

import (
	"archive/tar"
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Package-level seams keep every failure branch testable without depending on
// filesystem permissions, which root bypasses with CAP_DAC_OVERRIDE. They are
// all production implementations by default and are listed in docs/testing.md.
var (
	now         = time.Now
	createTemp  = os.CreateTemp
	mkdirTemp   = os.MkdirTemp
	renamePath  = os.Rename
	linkPath    = os.Link
	removePath  = os.Remove
	removeAll   = os.RemoveAll
	mkdirAll    = os.MkdirAll
	walkPath    = filepath.WalkDir
	relPath     = filepath.Rel
	openPath    = os.Open
	openCreate  = os.OpenFile
	readPath    = os.ReadFile
	writePath   = os.WriteFile
	statPath    = os.Stat
	readDirPath = os.ReadDir
	chmodPath   = os.Chmod
	writeTo     = func(f *os.File, data []byte) error {
		_, err := f.Write(data)
		return err
	}
	closeFile = func(f *os.File) error { return f.Close() }
	syncFile  = func(f *os.File) error { return f.Sync() }

	marshalJSON   = json.Marshal
	marshalIndent = func(v any) ([]byte, error) { return json.MarshalIndent(v, "", "  ") }

	newTarWriter  = func(w io.Writer) tarWriter { return tar.NewWriter(w) }
	newGzipWriter = func(w io.Writer) gzipWriter { return gzip.NewWriter(w) }
)

// Bounds are variables so tests can lower them instead of allocating gigabytes.
var (
	// MaxUploadBytes bounds one API or console archive upload. The handler also
	// installs this bound on the request body, so an oversized upload is refused
	// before it is written.
	MaxUploadBytes    int64 = 4 << 30
	maxManifestBytes  int64 = 1 << 20
	maxMetadataBytes  int64 = 256 << 20
	maxExtractBytes   int64 = 16 << 30
	maxArchiveMembers       = 200000
)

// walkFunc is the subset of filepath.WalkDir the package uses.
type walkFunc = fs.WalkDirFunc
