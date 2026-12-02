package backup

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"agentmem/internal/meta"
	"agentmem/internal/okf"
)

// Archive is an opened and verified backup. The bundle is held in a temporary
// tar file so a multi-gigabyte archive never has to fit in memory.
type Archive struct {
	Path     string
	Manifest Manifest
	Metadata meta.BackupState

	bundlePath string
}

// readManifestMember decodes and validates the manifest that every archive
// carries as its first member. Listing and Open share it, so a listed archive is
// exactly one this build can open.
func readManifestMember(tr *tar.Reader) (Manifest, error) {
	header, err := tr.Next()
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: empty archive", ErrInvalidArchive)
	}
	if header.Name != memberManifest || header.Typeflag != tar.TypeReg {
		return Manifest{}, fmt.Errorf("%w: first member must be %s", ErrInvalidArchive, memberManifest)
	}
	data, err := readLimited(tr, maxManifestBytes)
	if err != nil {
		return Manifest{}, err
	}
	var manifest Manifest
	if err := decodeStrict(data, &manifest); err != nil {
		return Manifest{}, fmt.Errorf("%w: manifest: %v", ErrInvalidArchive, err)
	}
	if err := validateManifest(manifest); err != nil {
		return Manifest{}, err
	}
	return manifest, nil
}

// Open verifies every member, decodes the metadata and stages bundle.tar in a
// temporary file. Callers must Close the archive.
func Open(file string) (*Archive, error) {
	f, err := openPath(file)
	if err != nil {
		return nil, fmt.Errorf("backup: open archive: %w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, fmt.Errorf("%w: gzip: %v", ErrInvalidArchive, err)
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	manifest, err := readManifestMember(tr)
	if err != nil {
		return nil, err
	}

	members := make(map[string]Member, len(manifest.Members))
	for _, m := range manifest.Members {
		if m.Size > maxExtractBytes {
			return nil, ErrTooLarge
		}
		members[m.Name] = m
	}
	seen := make(map[string]bool, len(members))
	archive := &Archive{Path: file, Manifest: manifest}
	cleanup := func() {
		if archive.bundlePath != "" {
			_ = removePath(archive.bundlePath)
			archive.bundlePath = ""
		}
	}
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			cleanup()
			return nil, fmt.Errorf("%w: tar: %v", ErrInvalidArchive, err)
		}
		if header.Typeflag != tar.TypeReg {
			cleanup()
			return nil, fmt.Errorf("%w: member %q is not a regular file", ErrInvalidArchive, header.Name)
		}
		member, ok := members[header.Name]
		if !ok || seen[header.Name] {
			cleanup()
			return nil, fmt.Errorf("%w: unexpected or duplicate member %q", ErrInvalidArchive, header.Name)
		}
		seen[header.Name] = true
		switch header.Name {
		case memberMetadata:
			data, err := readLimited(tr, maxMetadataBytes)
			if err != nil {
				cleanup()
				return nil, err
			}
			if int64(len(data)) != member.Size || digest(data) != member.SHA256 {
				cleanup()
				return nil, fmt.Errorf("%w: metadata checksum", ErrInvalidArchive)
			}
			var state meta.BackupState
			if err := decodeStrict(data, &state); err != nil {
				cleanup()
				return nil, fmt.Errorf("%w: metadata: %v", ErrInvalidArchive, err)
			}
			if err := validateState(&state); err != nil {
				cleanup()
				return nil, err
			}
			archive.Metadata = state
		case memberBundle:
			tmp, err := createTemp("", "agentmem-backup-open-*")
			if err != nil {
				cleanup()
				return nil, fmt.Errorf("backup: temp bundle: %w", err)
			}
			h := sha256.New()
			n, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(tr, member.Size+1))
			closeErr := closeFile(tmp)
			if err != nil || closeErr != nil {
				_ = removePath(tmp.Name())
				cleanup()
				if err != nil {
					return nil, fmt.Errorf("backup: stage bundle: %w", err)
				}
				return nil, fmt.Errorf("backup: stage bundle: %w", closeErr)
			}
			if n != member.Size || hex.EncodeToString(h.Sum(nil)) != member.SHA256 {
				_ = removePath(tmp.Name())
				cleanup()
				return nil, fmt.Errorf("%w: bundle checksum", ErrInvalidArchive)
			}
			archive.bundlePath = tmp.Name()
		}
	}
	if !seen[memberMetadata] || !seen[memberBundle] {
		cleanup()
		return nil, fmt.Errorf("%w: missing member", ErrInvalidArchive)
	}
	return archive, nil
}

// readManifest reads just the first member of an archive. Listing must not
// stage a multi-gigabyte bundle, so it stops as soon as the manifest is decoded.
func readManifest(file string) (Manifest, error) {
	f, err := openPath(file)
	if err != nil {
		return Manifest{}, fmt.Errorf("backup: open archive: %w", err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return Manifest{}, fmt.Errorf("%w: gzip: %v", ErrInvalidArchive, err)
	}
	defer gz.Close()
	return readManifestMember(tar.NewReader(gz))
}

// Close removes the staged bundle file.
func (a *Archive) Close() error {
	if a == nil || a.bundlePath == "" {
		return nil
	}
	err := removePath(a.bundlePath)
	a.bundlePath = ""
	return err
}

// ExtractBundle unpacks bundle.tar into dest, refusing traversal, links,
// devices and anything beyond the configured extraction bounds.
func (a *Archive) ExtractBundle(dest string) error {
	if err := mkdirAll(dest, 0o700); err != nil {
		return fmt.Errorf("backup: create restore directory: %w", err)
	}
	f, err := openPath(a.bundlePath)
	if err != nil {
		return fmt.Errorf("backup: open staged bundle: %w", err)
	}
	defer f.Close()
	tr := tar.NewReader(f)
	seen := map[string]bool{}
	var total int64
	entries := 0
	for {
		header, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("%w: bundle tar: %v", ErrInvalidArchive, err)
		}
		if entries++; entries > maxArchiveMembers {
			return ErrTooLarge
		}
		rel, err := archiveRel(header.Name)
		if err != nil {
			return err
		}
		if seen[rel] {
			return fmt.Errorf("%w: duplicate bundle entry %q", ErrInvalidArchive, rel)
		}
		seen[rel] = true
		target := filepath.Join(dest, filepath.FromSlash(rel))
		switch header.Typeflag {
		case tar.TypeDir:
			if err := mkdirAll(target, 0o755); err != nil {
				return fmt.Errorf("backup: create directory: %w", err)
			}
		case tar.TypeReg:
			if header.Size < 0 || header.Size > maxExtractBytes-total {
				return ErrTooLarge
			}
			if err := mkdirAll(filepath.Dir(target), 0o755); err != nil {
				return fmt.Errorf("backup: create parent: %w", err)
			}
			mode := os.FileMode(header.Mode & 0o777)
			if mode == 0 {
				mode = 0o600
			}
			out, err := openCreate(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
			if err != nil {
				return fmt.Errorf("backup: create bundle file: %w", err)
			}
			n, err := io.Copy(out, io.LimitReader(tr, header.Size))
			closeErr := closeFile(out)
			if err != nil || closeErr != nil {
				if err != nil {
					return fmt.Errorf("backup: write bundle file: %w", err)
				}
				return fmt.Errorf("backup: close bundle file: %w", closeErr)
			}
			total += n
		default:
			return fmt.Errorf("%w: bundle entry %q is not a file or directory", ErrInvalidArchive, rel)
		}
	}
}

// ReadBundle reads an extracted bundle into memory for a merge restore.
// index.md and log.md are regenerated by the canonical writer, not restored.
func ReadBundle(root string) ([]BundleFile, error) {
	var files []BundleFile
	var total int64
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
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !info.Mode().IsRegular() {
			return fmt.Errorf("%w: non-regular bundle entry %q", ErrInvalidArchive, p)
		}
		data, err := readPath(p)
		if err != nil {
			return fmt.Errorf("backup: read bundle file: %w", err)
		}
		total += int64(len(data))
		if total > maxExtractBytes {
			return ErrTooLarge
		}
		rel, err := relPath(root, p)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		base := strings.TrimSuffix(path.Base(rel), ".md")
		if strings.HasSuffix(rel, ".md") && base != "index" && base != "log" {
			id := strings.TrimSuffix(rel, ".md")
			if _, err := okf.ValidateConceptID(id); err != nil {
				return fmt.Errorf("%w: concept %q", ErrInvalidArchive, id)
			}
			files = append(files, BundleFile{Rel: rel, ConceptID: id, Data: data})
			return nil
		}
		if base == "index" || base == "log" {
			return nil
		}
		files = append(files, BundleFile{Rel: rel, Data: data})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return files, nil
}

func readLimited(r io.Reader, limit int64) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, limit+1))
	if err != nil {
		return nil, fmt.Errorf("backup: read member: %w", err)
	}
	if int64(len(data)) > limit {
		return nil, ErrTooLarge
	}
	return data, nil
}

func decodeStrict(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("trailing data")
	}
	return nil
}

func digest(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func archiveRel(name string) (string, error) {
	if name == "" || strings.ContainsRune(name, 0) || strings.Contains(name, "\\") ||
		strings.Contains(name, "//") {
		return "", fmt.Errorf("%w: unsafe bundle path %q", ErrInvalidArchive, name)
	}
	for _, segment := range strings.Split(name, "/") {
		if segment == ".." {
			return "", fmt.Errorf("%w: bundle path escapes: %q", ErrInvalidArchive, name)
		}
	}
	clean := path.Clean(name)
	if clean == "." {
		return "", fmt.Errorf("%w: unusable bundle path %q", ErrInvalidArchive, name)
	}
	if clean == ".." || strings.HasPrefix(clean, "../") || strings.HasPrefix(clean, "/") ||
		filepath.IsAbs(clean) {
		return "", fmt.Errorf("%w: bundle path escapes: %q", ErrInvalidArchive, name)
	}
	return clean, nil
}
