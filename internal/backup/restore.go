package backup

import (
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"

	"agentmem/internal/meta"
)

// Decision is one concept's merge outcome before anything is written.
type Decision struct {
	ConceptID string
	Apply     bool
	Conflict  bool
}

// PlanMerge compares archived bodies with the target's current content hashes.
// An absent target always applies; an equal hash always skips; anything else is
// a conflict resolved by the chosen policy.
func PlanMerge(archived []meta.ConceptMeta, target map[string]string, conflict Conflict) ([]Decision, error) {
	out := make([]Decision, 0, len(archived))
	for _, doc := range archived {
		current, exists := target[doc.ConceptID]
		if !exists {
			out = append(out, Decision{ConceptID: doc.ConceptID, Apply: true})
			continue
		}
		if current == doc.ContentHash {
			out = append(out, Decision{ConceptID: doc.ConceptID})
			continue
		}
		switch conflict {
		case ConflictArchive:
			out = append(out, Decision{ConceptID: doc.ConceptID, Apply: true, Conflict: true})
		case ConflictSkip:
			out = append(out, Decision{ConceptID: doc.ConceptID, Conflict: true})
		case ConflictFail:
			return nil, fmt.Errorf("%w: %s", ErrConflict, doc.ConceptID)
		default:
			return nil, fmt.Errorf("%w: conflict %q", ErrInvalidArchive, conflict)
		}
	}
	return out, nil
}

// AutoMode picks exact for an empty target and merge otherwise.
func AutoMode(bodies, concepts int) Mode {
	if bodies == 0 && concepts == 0 {
		return ModeExact
	}
	return ModeMerge
}

// InstallExact replaces target with the archive's bundle. A non-empty target is
// only accepted with force; the old directory is moved aside first so a failed
// rename can be rolled back.
func InstallExact(archive *Archive, target string, force bool) error {
	parent := filepath.Dir(target)
	if err := mkdirAll(parent, 0o755); err != nil {
		return fmt.Errorf("backup: create target parent: %w", err)
	}
	tmpDir, err := mkdirTemp(parent, ".agentmem-restore-*")
	if err != nil {
		return fmt.Errorf("backup: create restore directory: %w", err)
	}
	keep := false
	defer func() {
		if !keep {
			_ = removeAll(tmpDir)
		}
	}()
	if err := archive.ExtractBundle(tmpDir); err != nil {
		return err
	}

	info, statErr := statPath(target)
	if statErr == nil {
		if !info.IsDir() {
			return fmt.Errorf("%w: target is not a directory", ErrInvalidArchive)
		}
		entries, err := readDirPath(target)
		if err != nil {
			return fmt.Errorf("backup: read target: %w", err)
		}
		// .git is version control, not knowledge: a repository with no bodies
		// is an empty target, and the archive carries its own history.
		content := 0
		for _, entry := range entries {
			if entry.Name() != ".git" {
				content++
			}
		}
		if content > 0 {
			if !force {
				return ErrTargetNotEmpty
			}
			old := target + ".agentmem-old-" + strconv.FormatInt(now().UnixNano(), 10)
			if err := renamePath(target, old); err != nil {
				return fmt.Errorf("backup: move old bundle aside: %w", err)
			}
			if err := renamePath(tmpDir, target); err != nil {
				_ = renamePath(old, target)
				return fmt.Errorf("backup: install bundle: %w", err)
			}
			keep = true
			if err := removeAll(old); err != nil {
				slog.Warn("backup: remove previous bundle failed", "error_type", fmt.Sprintf("%T", err))
			}
			return nil
		}
		if err := removeAll(target); err != nil {
			return fmt.Errorf("backup: remove empty target: %w", err)
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("backup: stat target: %w", statErr)
	}

	if err := renamePath(tmpDir, target); err != nil {
		return fmt.Errorf("backup: install bundle: %w", err)
	}
	keep = true
	return nil
}
