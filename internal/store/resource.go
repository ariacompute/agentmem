package store

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"agentmem/internal/safepath"
)

// resourceTemp is the subset of *os.File ApplyResource needs. The seam keeps the
// durability failure paths (chmod, write, fsync, close) testable.
type resourceTemp interface {
	Name() string
	Chmod(os.FileMode) error
	Write([]byte) (int, error)
	Sync() error
	Close() error
}

// createResourceTemp writes next to the target so the final rename never crosses
// a filesystem boundary. It is a seam for the same reason okf.createTemp is.
var createResourceTemp = func(dir string) (resourceTemp, error) {
	return os.CreateTemp(dir, ".agentmem-resource-*.tmp")
}

// renameResource publishes the finished temporary file.
var renameResource = os.Rename

// makeResourceDir is a seam: a read-only filesystem or a path collision is not
// reproducible offline (root bypasses DAC checks).
var makeResourceDir = os.MkdirAll

// ApplyResource writes a non-Markdown bundle resource (a sanctioned .sql body,
// a fixture) and commits it on its own. Concept bodies must keep going through
// Put so the index, log and metadata stay consistent. The path is cleaned and
// confined to the bundle, reserved names are refused, and the file is durable
// and private before the commit.
func (s *OKFStore) ApplyResource(ctx context.Context, rel string, data []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	clean, err := validateResourcePath(rel)
	if err != nil {
		return "", err
	}
	p, err := safepath.Resolve(s.Bundle.Root, clean)
	if err != nil {
		return "", fmt.Errorf("store: resource path %q: %w", clean, err)
	}
	if err := makeResourceDir(filepath.Dir(p), 0o755); err != nil {
		return "", fmt.Errorf("store: create resource directory: %w", err)
	}
	f, err := createResourceTemp(filepath.Dir(p))
	if err != nil {
		return "", fmt.Errorf("store: temp resource: %w", err)
	}
	tmp := f.Name()
	defer func() { _ = os.Remove(tmp) }()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("store: chmod resource: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("store: write resource: %w", err)
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return "", fmt.Errorf("store: sync resource: %w", err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("store: close resource: %w", err)
	}
	if err := renameResource(tmp, p); err != nil {
		return "", fmt.Errorf("store: publish resource: %w", err)
	}
	sha, err := s.Repo.Commit(ctx, "restore: resource "+clean, map[string][]byte{clean: data})
	if err != nil {
		return "", fmt.Errorf("store: commit resource: %w", err)
	}
	return sha, nil
}

// validateResourcePath rejects anything that is not a plain non-Markdown file
// inside the bundle: traversal, absolute paths, .git internals and concept
// document suffixes (those belong to Put).
func validateResourcePath(rel string) (string, error) {
	clean, err := safepath.Clean(rel)
	if err != nil {
		return "", fmt.Errorf("store: resource path: %w", err)
	}
	lower := strings.ToLower(clean)
	if strings.HasSuffix(lower, ".md") {
		return "", fmt.Errorf("store: %q is a concept document", clean)
	}
	for _, segment := range strings.Split(lower, "/") {
		if segment == ".git" {
			return "", fmt.Errorf("store: resource path %q is reserved", clean)
		}
	}
	return clean, nil
}
