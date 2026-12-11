package backup

import (
	"archive/tar"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"agentmem/internal/meta"
)

// Create writes one verified archive into opts.Dir and prunes older archives
// down to opts.Keep. The body snapshot and the metadata snapshot are taken
// independently; the archive records both so a restore can report mismatches
// instead of hiding them.
func Create(ctx context.Context, deps Deps, opts CreateOptions) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	if deps.Meta == nil {
		return Record{}, ErrUnsupported
	}
	dir := strings.TrimSpace(opts.Dir)
	if dir == "" {
		return Record{}, fmt.Errorf("%w: empty backup directory", ErrInvalidArchive)
	}
	if deps.BundleRoot == "" {
		return Record{}, fmt.Errorf("%w: empty bundle root", ErrInvalidArchive)
	}
	if err := mkdirAll(dir, 0o700); err != nil {
		return Record{}, fmt.Errorf("backup: create directory: %w", err)
	}
	state, err := deps.Meta.ExportBackup(ctx)
	if err != nil {
		return Record{}, fmt.Errorf("backup: export metadata: %w", err)
	}
	if err := validateState(&state); err != nil {
		return Record{}, err
	}
	state.FormatVersion = meta.BackupStateVersion

	head := ""
	if deps.Head != nil {
		head, err = deps.Head()
		if err != nil {
			return Record{}, fmt.Errorf("backup: read git head: %w", err)
		}
	}
	bodies, err := countBodies(deps.BundleRoot)
	if err != nil {
		return Record{}, err
	}

	metadataTmp, err := createTemp("", "agentmem-backup-meta-*")
	if err != nil {
		return Record{}, fmt.Errorf("backup: temp metadata: %w", err)
	}
	defer removePath(metadataTmp.Name())
	metaBytes, err := marshalJSON(state)
	if err != nil {
		_ = closeFile(metadataTmp)
		return Record{}, fmt.Errorf("backup: encode metadata: %w", err)
	}
	if err := writeTo(metadataTmp, metaBytes); err != nil {
		_ = closeFile(metadataTmp)
		return Record{}, fmt.Errorf("backup: write metadata: %w", err)
	}
	if err := closeFile(metadataTmp); err != nil {
		return Record{}, fmt.Errorf("backup: close metadata: %w", err)
	}

	bundleTmp, err := createTemp("", "agentmem-backup-bundle-*")
	if err != nil {
		return Record{}, fmt.Errorf("backup: temp bundle: %w", err)
	}
	defer removePath(bundleTmp.Name())
	if err := writeBundleTar(ctx, deps.BundleRoot, bundleTmp); err != nil {
		_ = closeFile(bundleTmp)
		return Record{}, err
	}
	if err := closeFile(bundleTmp); err != nil {
		return Record{}, fmt.Errorf("backup: close bundle: %w", err)
	}

	metaSize, metaDigest, err := hashFile(metadataTmp.Name())
	if err != nil {
		return Record{}, err
	}
	bundleSize, bundleDigest, err := hashFile(bundleTmp.Name())
	if err != nil {
		return Record{}, err
	}

	// The name only carries milliseconds, so truncate before choosing one: the
	// manifest timestamp and the returned record must equal the parsed name.
	created := now().UTC().Truncate(time.Millisecond)
	name, created, err := freeArchiveName(dir, created)
	if err != nil {
		return Record{}, err
	}
	manifest := Manifest{
		Format:        FormatName,
		FormatVersion: FormatVersion,
		CreatedAt:     created,
		GitHead:       head,
		Counts: Counts{
			Concepts: len(state.Concepts), ACL: len(state.ACL),
			Fingerprints: len(state.Fingerprints), Cursors: len(state.Cursors),
			Bodies: bodies,
		},
		Members: []Member{
			{Name: memberMetadata, Size: metaSize, SHA256: metaDigest},
			{Name: memberBundle, Size: bundleSize, SHA256: bundleDigest},
		},
	}

	out, err := createTemp(dir, ".agentmem-backup-*")
	if err != nil {
		return Record{}, fmt.Errorf("backup: temp archive: %w", err)
	}
	outName := out.Name()
	committed := false
	defer func() {
		if !committed {
			_ = closeFile(out)
			_ = removePath(outName)
		}
	}()
	if err := writeOuter(out, manifest, metadataTmp.Name(), bundleTmp.Name()); err != nil {
		return Record{}, err
	}
	if err := syncFile(out); err != nil {
		return Record{}, fmt.Errorf("backup: sync archive: %w", err)
	}
	if err := closeFile(out); err != nil {
		return Record{}, fmt.Errorf("backup: close archive: %w", err)
	}
	if err := chmodPath(outName, 0o600); err != nil {
		return Record{}, fmt.Errorf("backup: chmod archive: %w", err)
	}
	finalPath := filepath.Join(dir, name)
	if err := publishArchive(outName, finalPath); err != nil {
		return Record{}, fmt.Errorf("backup: publish archive: %w", err)
	}
	committed = true

	if opts.Keep > 0 {
		if _, err := Prune(dir, opts.Keep); err != nil {
			// Pruning never invalidates the archive that was just written.
			slog.Warn("backup: prune failed", "error_type", fmt.Sprintf("%T", err))
		}
	}
	info, err := statPath(finalPath)
	if err != nil {
		return Record{}, fmt.Errorf("backup: stat archive: %w", err)
	}
	return Record{
		Name: name, CreatedAt: created, SizeBytes: info.Size(),
		GitHead: head, Counts: manifest.Counts,
	}, nil
}

// archiveNameAttempts bounds the search for a free millisecond. Single-flight
// makes a collision unlikely; a thousand occupied milliseconds means the clock
// or the directory is not what this process expects.
const archiveNameAttempts = 1000

// freeArchiveName returns the first canonical name at or after at that no file
// occupies, together with the matching timestamp. Choosing the name from the
// clock alone would let a second creation in the same millisecond rename over an
// archive that is already on disk.
func freeArchiveName(dir string, at time.Time) (string, time.Time, error) {
	for i := 0; i < archiveNameAttempts; i++ {
		name := ArchiveName(at)
		_, err := statPath(filepath.Join(dir, name))
		switch {
		case errors.Is(err, os.ErrNotExist):
			return name, at, nil
		case err != nil:
			return "", at, fmt.Errorf("backup: inspect archive name: %w", err)
		}
		at = at.Add(time.Millisecond)
	}
	return "", at, fmt.Errorf("%w: %d milliseconds occupied", ErrNameExhausted, archiveNameAttempts)
}

// publishArchive gives a finished temporary file its final name without ever
// replacing an existing archive. A hard link is atomic and fails with EEXIST
// when another writer got there first; a filesystem without hard links falls
// back to a stat-guarded rename, which keeps backups working there but cannot
// close the race.
func publishArchive(tmp, final string) error {
	err := linkPath(tmp, final)
	if err == nil {
		// The final name now owns the inode; the temporary name is redundant.
		_ = removePath(tmp)
		return nil
	}
	if errors.Is(err, os.ErrExist) {
		return ErrArchiveExists
	}
	if _, statErr := statPath(final); statErr == nil {
		return ErrArchiveExists
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("backup: inspect archive name: %w", statErr)
	}
	return renamePath(tmp, final)
}

// countBodies counts concept documents the same way the canonical bundle does:
// only Markdown files, never the reserved index.md/log.md, never .git.
func countBodies(root string) (int, error) {
	count := 0
	err := walkPath(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".md") {
			return nil
		}
		base := strings.TrimSuffix(d.Name(), ".md")
		if base == "index" || base == "log" {
			return nil
		}
		count++
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("backup: count bundle: %w", err)
	}
	return count, nil
}

func writeBundleTar(ctx context.Context, root string, w io.Writer) error {
	tw := newTarWriter(w)
	count := 0
	err := walkPath(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if count++; count > maxArchiveMembers {
			return fmt.Errorf("%w: too many bundle entries", ErrTooLarge)
		}
		rel, err := relPath(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 || (!info.IsDir() && !info.Mode().IsRegular()) {
			return fmt.Errorf("backup: unsupported file %q in bundle", rel)
		}
		// Build the header explicitly: only directories and regular files reach
		// here, and tar.FileInfoHeader would only add an unreachable error path.
		header := &tar.Header{
			Name:    filepath.ToSlash(rel),
			Mode:    int64(info.Mode().Perm()),
			ModTime: info.ModTime(),
		}
		if info.IsDir() {
			header.Typeflag = tar.TypeDir
			header.Name += "/"
			if err := tw.WriteHeader(header); err != nil {
				return err
			}
			return nil
		}
		header.Typeflag = tar.TypeReg
		header.Size = info.Size()
		if err := tw.WriteHeader(header); err != nil {
			return err
		}
		f, err := openPath(path)
		if err != nil {
			return err
		}
		_, copyErr := io.Copy(tw, f)
		closeErr := f.Close()
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	})
	if err != nil {
		_ = tw.Close()
		return fmt.Errorf("backup: archive bundle: %w", err)
	}
	return tw.Close()
}

func hashFile(path string) (int64, string, error) {
	f, err := openPath(path)
	if err != nil {
		return 0, "", fmt.Errorf("backup: open member: %w", err)
	}
	defer f.Close()
	return hashReader(f)
}

func hashReader(r io.Reader) (int64, string, error) {
	h := sha256.New()
	n, err := io.Copy(h, r)
	if err != nil {
		return 0, "", fmt.Errorf("backup: hash member: %w", err)
	}
	return n, hex.EncodeToString(h.Sum(nil)), nil
}

// tarWriter is the subset of *tar.Writer this package uses. The seam keeps the
// close/write failure paths testable without a multi-gigabyte archive.
type tarWriter interface {
	io.Writer
	WriteHeader(*tar.Header) error
	Close() error
}

// gzipWriter is the subset of *gzip.Writer this package uses.
type gzipWriter interface {
	io.Writer
	Close() error
}

func writeOuter(w io.Writer, manifest Manifest, metadataPath, bundlePath string) error {
	gz := newGzipWriter(w)
	tw := newTarWriter(gz)
	encoded, err := marshalIndent(manifest)
	if err != nil {
		return fmt.Errorf("backup: encode manifest: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeTarBytes(tw, memberManifest, encoded, manifest.CreatedAt); err != nil {
		return err
	}
	for _, member := range manifest.Members {
		src := metadataPath
		if member.Name == memberBundle {
			src = bundlePath
		}
		if err := writeTarFile(tw, member, src, manifest.CreatedAt); err != nil {
			return err
		}
	}
	if err := tw.Close(); err != nil {
		return fmt.Errorf("backup: close tar: %w", err)
	}
	if err := gz.Close(); err != nil {
		return fmt.Errorf("backup: close gzip: %w", err)
	}
	return nil
}

func writeTarBytes(tw tarWriter, name string, data []byte, mod time.Time) error {
	h := &tar.Header{Name: name, Mode: 0o600, Size: int64(len(data)), ModTime: mod}
	if err := tw.WriteHeader(h); err != nil {
		return fmt.Errorf("backup: write %s header: %w", name, err)
	}
	if _, err := tw.Write(data); err != nil {
		return fmt.Errorf("backup: write %s: %w", name, err)
	}
	return nil
}

func writeTarFile(tw tarWriter, member Member, src string, mod time.Time) error {
	f, err := openPath(src)
	if err != nil {
		return fmt.Errorf("backup: open %s: %w", member.Name, err)
	}
	defer f.Close()
	h := &tar.Header{Name: member.Name, Mode: 0o600, Size: member.Size, ModTime: mod}
	if err := tw.WriteHeader(h); err != nil {
		return fmt.Errorf("backup: write %s header: %w", member.Name, err)
	}
	n, err := io.Copy(tw, io.LimitReader(f, member.Size))
	if err != nil {
		return fmt.Errorf("backup: write %s: %w", member.Name, err)
	}
	if n != member.Size {
		return fmt.Errorf("backup: %s changed while archiving", member.Name)
	}
	return nil
}
