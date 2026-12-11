package backup

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Import verifies an uploaded archive and publishes it under dir. The name must
// be canonical, so a client can never choose a path, and an existing archive is
// never overwritten. The temporary file lives in dir so the rename stays on one
// filesystem and a failed verification leaves no archive behind.
func Import(dir, name string, r io.Reader) (Record, error) {
	if !ValidName(name) {
		return Record{}, fmt.Errorf("%w: name %q", ErrInvalidArchive, name)
	}
	if err := mkdirAll(dir, 0o700); err != nil {
		return Record{}, fmt.Errorf("backup: create directory: %w", err)
	}
	final := filepath.Join(dir, name)
	if _, err := statPath(final); err == nil {
		return Record{}, ErrArchiveExists
	} else if !errors.Is(err, os.ErrNotExist) {
		return Record{}, fmt.Errorf("backup: inspect archive: %w", err)
	}
	tmp, err := createTemp(dir, ".agentmem-upload-*")
	if err != nil {
		return Record{}, fmt.Errorf("backup: temp archive: %w", err)
	}
	tmpName := tmp.Name()
	committed := false
	defer func() {
		if !committed {
			_ = closeFile(tmp)
			_ = removePath(tmpName)
		}
	}()
	n, err := io.Copy(tmp, io.LimitReader(r, MaxUploadBytes+1))
	if err != nil {
		return Record{}, fmt.Errorf("backup: receive archive: %w", err)
	}
	if n > MaxUploadBytes {
		return Record{}, ErrTooLarge
	}
	if err := syncFile(tmp); err != nil {
		return Record{}, fmt.Errorf("backup: sync archive: %w", err)
	}
	if err := closeFile(tmp); err != nil {
		return Record{}, fmt.Errorf("backup: close archive: %w", err)
	}
	if err := chmodPath(tmpName, 0o600); err != nil {
		return Record{}, fmt.Errorf("backup: chmod archive: %w", err)
	}
	archive, err := Open(tmpName)
	if err != nil {
		return Record{}, err
	}
	rec := Record{
		Name: name, CreatedAt: archive.Manifest.CreatedAt, SizeBytes: n,
		GitHead: archive.Manifest.GitHead, Counts: archive.Manifest.Counts,
	}
	if err := archive.Close(); err != nil {
		return Record{}, err
	}
	if err := publishArchive(tmpName, final); err != nil {
		return Record{}, fmt.Errorf("backup: publish archive: %w", err)
	}
	committed = true
	return rec, nil
}
