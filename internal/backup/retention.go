package backup

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
)

// List returns the archives in dir, newest first, each annotated with the
// git_head and counts recorded in its manifest. A missing directory is an empty
// list: backups may never have run. An unreadable manifest leaves that record at
// zero counts instead of failing the whole list, so retention and status keep
// working; the archive itself is still refused by Open.
func List(dir string) ([]Record, error) {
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
		manifest, manifestErr := readManifest(filepath.Join(dir, entry.Name()))
		if manifestErr != nil {
			slog.Warn("backup: list manifest failed", "error_type", fmt.Sprintf("%T", manifestErr))
		} else {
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
