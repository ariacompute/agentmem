package backup

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
)

// List returns the archives in dir, newest first. A missing directory is an
// empty list: backups may never have run.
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
		out = append(out, Record{Name: entry.Name(), CreatedAt: at, SizeBytes: info.Size()})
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
