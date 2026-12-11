package backup

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"
)

// manifestLoader reads the manifest for one archive. unreadable reports that
// the record should expose unknown counts instead of failing the whole list.
type manifestLoader func(path string, info os.FileInfo) (Manifest, bool)

// List returns the archives in dir, newest first, each annotated with the
// git_head and counts recorded in its manifest. A missing directory is an empty
// list: backups may never have run. An unreadable manifest leaves that record
// at zero counts with ManifestUnreadable set instead of failing the whole list,
// so retention and status keep working; the archive itself is still refused by
// Open.
func List(dir string) ([]Record, error) {
	return listArchives(dir, readManifestLogged)
}

// Lister lists archives while remembering each manifest, keyed by name and
// validated against size and modification time. Published archives never change
// in place, so polling the status endpoint costs one directory read instead of
// one gzip member read per archive. The zero value is ready to use and safe for
// concurrent callers.
type Lister struct {
	mu   sync.Mutex
	seen map[string]cachedManifest
}

type cachedManifest struct {
	size       int64
	mod        time.Time
	manifest   Manifest
	unreadable bool
}

// List returns the archives in dir using the cached manifests.
func (l *Lister) List(dir string) ([]Record, error) {
	previous := l.snapshot()
	next := make(map[string]cachedManifest, len(previous))
	records, err := listArchives(dir, func(path string, info os.FileInfo) (Manifest, bool) {
		if cached, ok := previous[path]; ok && cached.size == info.Size() && cached.mod.Equal(info.ModTime()) {
			next[path] = cached
			return cached.manifest, cached.unreadable
		}
		manifest, unreadable := readManifestLogged(path, info)
		next[path] = cachedManifest{
			size: info.Size(), mod: info.ModTime(), manifest: manifest, unreadable: unreadable,
		}
		return manifest, unreadable
	})
	if err != nil {
		return nil, err
	}
	l.mu.Lock()
	l.seen = next
	l.mu.Unlock()
	return records, nil
}

// snapshot copies the current cache map header under the lock. Entries are
// never mutated after they are stored, so reading the returned map outside the
// lock is safe.
func (l *Lister) snapshot() map[string]cachedManifest {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seen
}

func readManifestLogged(path string, _ os.FileInfo) (Manifest, bool) {
	manifest, err := readManifest(path)
	if err != nil {
		slog.Warn("backup: list manifest failed", "error_type", fmt.Sprintf("%T", err))
		return Manifest{}, true
	}
	return manifest, false
}

func listArchives(dir string, load manifestLoader) ([]Record, error) {
	entries, err := readDirPath(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []Record{}, nil
		}
		return nil, fmt.Errorf("backup: list directory: %w", err)
	}
	out := make([]Record, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		at, err := ParseArchiveName(entry.Name())
		if err != nil {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			return nil, fmt.Errorf("backup: stat archive: %w", err)
		}
		rec := Record{Name: entry.Name(), CreatedAt: at, SizeBytes: info.Size()}
		manifest, unreadable := load(filepath.Join(dir, entry.Name()), info)
		rec.ManifestUnreadable = unreadable
		if !unreadable {
			rec.GitHead, rec.Counts = manifest.GitHead, manifest.Counts
		}
		out = append(out, rec)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name > out[j].Name })
	return out, nil
}

// Prune keeps the newest keep archives and removes the rest. A non-positive
// keep disables pruning.
func Prune(dir string, keep int) (int, error) {
	if keep <= 0 {
		return 0, nil
	}
	records, err := List(dir)
	if err != nil {
		return 0, err
	}
	removed := 0
	for i := keep; i < len(records); i++ {
		if err := removePath(filepath.Join(dir, records[i].Name)); err != nil {
			return removed, fmt.Errorf("backup: remove old archive: %w", err)
		}
		removed++
	}
	return removed, nil
}
