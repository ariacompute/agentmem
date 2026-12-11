package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"agentmem/internal/backup"
	"agentmem/internal/meta"
	"agentmem/internal/okf"
	"agentmem/internal/vcs"
)

// backupState is the in-process single-flight and last-run status. Scheduling
// itself lives in the CLI so the service stays a pure use-case layer.
type backupState struct {
	mu   sync.Mutex
	busy bool
	last *backup.LastRun
}

// ErrBackupUnavailable reports a backup request whose metadata store cannot
// export a snapshot. It is stable so the handler can answer one fixed class.
var ErrBackupUnavailable = errors.New("service: backup is unavailable")

// The two constructors are seams: exact restore must reopen the bundle and the
// Git repository after replacing the directory, and those failure paths are
// not reproducible offline without them.
var (
	openBundle = okf.Open
	newGitRepo = vcs.NewGit
	absPath    = filepath.Abs
	tempDir    = os.MkdirTemp
)

// backupStore returns the metadata port only when the configured store
// implements it. Embedded MetaStore doubles deliberately do not, so the rest of
// the API keeps working while backup answers one stable error.
func (s *KnowledgeService) backupStore() (meta.BackupStore, error) {
	bs, ok := s.Store.Meta.(meta.BackupStore)
	if !ok {
		return nil, ErrBackupUnavailable
	}
	return bs, nil
}

func (s *KnowledgeService) backupDir() string { return s.Config.Backup.Dir }

// beginBackup claims the single-flight slot. Create, upload and restore share
// it: two writers at once would race on the archive directory and the bundle.
func (s *KnowledgeService) beginBackup() error {
	s.backup.mu.Lock()
	defer s.backup.mu.Unlock()
	if s.backup.busy {
		return backup.ErrBusy
	}
	s.backup.busy = true
	return nil
}

func (s *KnowledgeService) endBackup() {
	s.backup.mu.Lock()
	s.backup.busy = false
	s.backup.mu.Unlock()
}

// recordBackup keeps only the outcome and its type; archive paths, contents and
// error text never enter status.
func (s *KnowledgeService) recordBackup(err error, size int64) {
	run := backup.LastRun{At: time.Now().UTC(), Status: "ok", Bytes: size}
	if err != nil {
		run = backup.LastRun{At: time.Now().UTC(), Status: "failed"}
		slog.Warn("backup failed", "error_type", fmt.Sprintf("%T", err))
	}
	s.backup.mu.Lock()
	s.backup.last = &run
	s.backup.mu.Unlock()
}

// CreateBackup writes one archive and prunes older ones down to Keep.
func (s *KnowledgeService) CreateBackup(ctx context.Context, opts backup.CreateOptions) (backup.Record, error) {
	bs, err := s.backupStore()
	if err != nil {
		return backup.Record{}, err
	}
	if err := s.beginBackup(); err != nil {
		return backup.Record{}, err
	}
	defer s.endBackup()
	if strings.TrimSpace(opts.Dir) == "" {
		opts.Dir = s.backupDir()
	}
	if opts.Keep <= 0 {
		opts.Keep = s.Config.Backup.Keep
	}
	rec, err := backup.Create(ctx, backup.Deps{
		BundleRoot: s.Store.Bundle.Root,
		Meta:       bs,
		Head:       func() (string, error) { return s.Store.Repo.Head(ctx) },
	}, opts)
	s.recordBackup(err, rec.SizeBytes)
	if err != nil {
		return backup.Record{}, err
	}
	return rec, nil
}

// ArchiveFile resolves a canonical archive name to a path inside the backup
// directory. A bare name never carries a separator, so no caller can escape it.
func (s *KnowledgeService) ArchiveFile(name string) (string, error) {
	if _, err := s.backupStore(); err != nil {
		return "", err
	}
	if !backup.ValidName(name) {
		return "", fmt.Errorf("%w: name %q", backup.ErrInvalidArchive, name)
	}
	return filepath.Join(s.backupDir(), name), nil
}

// ListBackups returns the archives in the configured directory, newest first.
// Manifests are cached across polls by the service's lister.
func (s *KnowledgeService) ListBackups(ctx context.Context) ([]backup.Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := s.backupStore(); err != nil {
		return nil, err
	}
	return s.lister.List(s.backupDir())
}

// ImportArchive verifies an uploaded archive and publishes it under the
// configured directory. The archive name is strict, so a client cannot choose a
// path, and an existing archive is never overwritten.
func (s *KnowledgeService) ImportArchive(ctx context.Context, name string, r io.Reader) (backup.Record, error) {
	if _, err := s.backupStore(); err != nil {
		return backup.Record{}, err
	}
	if err := ctx.Err(); err != nil {
		return backup.Record{}, err
	}
	if err := s.beginBackup(); err != nil {
		return backup.Record{}, err
	}
	defer s.endBackup()
	return backup.Import(s.backupDir(), name, r)
}

// BackupStatus is the read-only view the API and console poll.
func (s *KnowledgeService) BackupStatus() backup.Status {
	st := backup.Status{
		Scheduled:      s.Config.Backup.Enabled,
		IntervalMS:     s.Config.Backup.IntervalMS,
		Keep:           s.Config.Backup.Keep,
		MaxUploadBytes: backup.MaxUploadBytes,
	}
	s.backup.mu.Lock()
	st.Running = s.backup.busy
	if s.backup.last != nil {
		last := *s.backup.last
		st.Last = &last
	}
	s.backup.mu.Unlock()
	return st
}

// RestoreBackup applies one archive. Source is a canonical name inside the
// configured directory or an explicit path. Only the CLI passes a path: the
// HTTP handler refuses a non-canonical name before calling this.
func (s *KnowledgeService) RestoreBackup(ctx context.Context, source string, opts backup.RestoreOptions) (backup.RestoreReport, error) {
	bs, err := s.backupStore()
	if err != nil {
		return backup.RestoreReport{}, err
	}
	archivePath, err := s.resolveArchive(source)
	if err != nil {
		return backup.RestoreReport{}, err
	}
	if opts.Mode == "" {
		opts.Mode = backup.ModeAuto
	}
	if opts.Conflict == "" {
		opts.Conflict = backup.ConflictArchive
	}
	switch opts.Mode {
	case backup.ModeAuto, backup.ModeExact, backup.ModeMerge:
	default:
		return backup.RestoreReport{}, fmt.Errorf("%w: mode %q", backup.ErrInvalidArchive, opts.Mode)
	}
	switch opts.Conflict {
	case backup.ConflictArchive, backup.ConflictSkip, backup.ConflictFail:
	default:
		return backup.RestoreReport{}, fmt.Errorf("%w: conflict %q", backup.ErrInvalidArchive, opts.Conflict)
	}
	if err := s.beginBackup(); err != nil {
		return backup.RestoreReport{}, err
	}
	defer s.endBackup()

	archive, err := backup.Open(archivePath)
	if err != nil {
		return backup.RestoreReport{}, err
	}
	defer archive.Close()

	report := backup.RestoreReport{
		Mode: opts.Mode, DryRun: opts.DryRun,
		Source: backup.Source{
			CreatedAt: archive.Manifest.CreatedAt,
			GitHead:   archive.Manifest.GitHead,
			Counts:    archive.Manifest.Counts,
		},
	}
	if opts.Mode == backup.ModeAuto {
		bodies, concepts := s.targetSize(ctx)
		opts.Mode = backup.AutoMode(bodies, concepts)
		report.Mode = opts.Mode
	}
	if opts.Mode == backup.ModeExact {
		err = s.restoreExact(ctx, archive, bs, opts, &report)
	} else {
		err = s.restoreMerge(ctx, archive, bs, opts, &report)
	}
	if err != nil {
		return report, err
	}
	if opts.DryRun {
		return report, nil
	}
	if opts.Mode == backup.ModeExact {
		s.rebuildGraph(ctx, &report)
	}
	return report, nil
}

// resolveArchive maps a source to a file: a bare name must be canonical and
// stays inside the configured directory, anything with a separator is an
// explicit path (the CLI's `restore --in`). The HTTP handler never reaches the
// path branch: it rejects a non-canonical name first.
func (s *KnowledgeService) resolveArchive(source string) (string, error) {
	source = strings.TrimSpace(source)
	if source == "" {
		return "", fmt.Errorf("%w: empty source", backup.ErrInvalidArchive)
	}
	if strings.ContainsAny(source, `/\`) {
		abs, err := absPath(source)
		if err != nil {
			return "", fmt.Errorf("service: resolve archive: %w", err)
		}
		return abs, nil
	}
	if !backup.ValidName(source) {
		return "", fmt.Errorf("%w: name %q", backup.ErrInvalidArchive, source)
	}
	return filepath.Join(s.backupDir(), source), nil
}

func (s *KnowledgeService) targetSize(ctx context.Context) (bodies, concepts int) {
	if ids, err := s.Store.Bundle.List(); err == nil {
		bodies = len(ids)
	}
	if list, err := s.Store.Meta.ListConcepts(ctx, 0); err == nil {
		concepts = len(list)
	}
	return bodies, concepts
}

// restoreExact replaces the bundle (preserving its Git history) and imports all
// metadata. A non-empty target needs Force; content_hash drift is reported, not
// rewritten, because the body is the authority.
func (s *KnowledgeService) restoreExact(ctx context.Context, archive *backup.Archive, bs meta.BackupStore, opts backup.RestoreOptions, report *backup.RestoreReport) error {
	bodies, concepts := s.targetSize(ctx)
	if !opts.Force && (bodies > 0 || concepts > 0) {
		return backup.ErrTargetNotEmpty
	}
	report.Applied = archive.Manifest.Counts.Bodies
	for i, m := range archive.Metadata.Concepts {
		if i >= maxReportActions {
			break
		}
		report.Actions = append(report.Actions, backup.Action{ConceptID: m.ConceptID, Action: "installed"})
	}
	if opts.DryRun {
		return nil
	}
	if err := backup.InstallExact(archive, s.Config.Git.Root, opts.Force); err != nil {
		return err
	}
	bundle, err := openBundle(s.Config.Git.Root)
	if err != nil {
		return fmt.Errorf("service: reopen bundle: %w", err)
	}
	repo, err := newGitRepo(s.Config.Git.Root, s.Config.Git.AuthorName, s.Config.Git.AuthorEmail)
	if err != nil {
		return fmt.Errorf("service: reopen repository: %w", err)
	}
	s.Store.Bundle, s.Store.Repo = bundle, repo
	counts, err := bs.ImportBackup(ctx, archive.Metadata, meta.ImportOptions{Replace: true})
	if err != nil {
		return fmt.Errorf("service: import metadata: %w", err)
	}
	report.Metadata = counts
	report.Mismatched = s.hashMismatches(archive.Metadata.Concepts)
	return nil
}

// hashMismatches compares each recorded content_hash with the restored body.
// A concept without a body counts as a mismatch, never as a silent pass.
func (s *KnowledgeService) hashMismatches(concepts []meta.ConceptMeta) int {
	mismatched := 0
	for _, m := range concepts {
		p, err := s.Store.Bundle.Path(m.ConceptID)
		if err != nil {
			mismatched++
			continue
		}
		data, err := os.ReadFile(p)
		if err != nil || okf.Hash(data) != m.ContentHash {
			mismatched++
		}
	}
	return mismatched
}

// restoreMerge writes bodies concept by concept. Concepts are compared by
// content_hash and resolved by the conflict policy; resources are written as
// files. The archive's Git history is deliberately not merged.
func (s *KnowledgeService) restoreMerge(ctx context.Context, archive *backup.Archive, bs meta.BackupStore, opts backup.RestoreOptions, report *backup.RestoreReport) error {
	dir, err := tempDir("", "agentmem-restore-*")
	if err != nil {
		return fmt.Errorf("service: restore directory: %w", err)
	}
	defer os.RemoveAll(dir)
	if err := archive.ExtractBundle(dir); err != nil {
		return err
	}
	files, err := backup.ReadBundle(dir)
	if err != nil {
		return err
	}
	recorded := make(map[string]meta.ConceptMeta, len(archive.Metadata.Concepts))
	for _, m := range archive.Metadata.Concepts {
		recorded[m.ConceptID] = m
	}
	archived := make([]meta.ConceptMeta, 0, len(files))
	bodies := make(map[string][]byte, len(files))
	resources := make([]backup.BundleFile, 0, len(files))
	for _, f := range files {
		if f.ConceptID == "" {
			resources = append(resources, f)
			continue
		}
		m, ok := recorded[f.ConceptID]
		if !ok {
			m = meta.ConceptMeta{ConceptID: f.ConceptID, ContentHash: okf.Hash(f.Data)}
		}
		archived = append(archived, m)
		bodies[m.ConceptID] = f.Data
	}
	target := make(map[string]string, len(archived))
	for _, m := range archived {
		if existing, err := s.Store.Meta.GetConcept(ctx, m.ConceptID); err == nil {
			target[m.ConceptID] = existing.ContentHash
		}
	}
	decisions, err := backup.PlanMerge(archived, target, opts.Conflict)
	if err != nil {
		return err
	}
	apply := make(map[string]bool, len(decisions))
	for _, d := range decisions {
		if d.Conflict {
			report.Conflicts++
		}
		if d.Apply {
			apply[d.ConceptID] = true
			report.Applied++
		} else {
			report.Skipped++
		}
		if len(report.Actions) < maxReportActions {
			state := "skipped"
			if d.Apply {
				state = "applied"
			}
			report.Actions = append(report.Actions, backup.Action{ConceptID: d.ConceptID, Action: state})
		}
	}
	if opts.DryRun {
		return nil
	}
	for _, m := range archived {
		if !apply[m.ConceptID] {
			continue
		}
		doc, err := okf.ParseDocument(bodies[m.ConceptID])
		if err != nil {
			return fmt.Errorf("service: parse %q: %w", m.ConceptID, err)
		}
		if _, err := s.Store.Put(ctx, m.ConceptID, doc); err != nil {
			return fmt.Errorf("service: restore %q: %w", m.ConceptID, err)
		}
		s.projectGraph(ctx, m.ConceptID)
	}
	for _, r := range resources {
		if _, err := s.Store.ApplyResource(ctx, r.Rel, r.Data); err != nil {
			return err
		}
		if len(report.Actions) < maxReportActions {
			report.Actions = append(report.Actions, backup.Action{ConceptID: r.Rel, Action: "resource"})
		}
	}
	counts, err := bs.ImportBackup(ctx, meta.BackupState{
		FormatVersion: archive.Metadata.FormatVersion,
		ACL:           archive.Metadata.ACL,
		Fingerprints:  archive.Metadata.Fingerprints,
		Cursors:       archive.Metadata.Cursors,
	}, meta.ImportOptions{})
	if err != nil {
		return fmt.Errorf("service: import metadata: %w", err)
	}
	report.Metadata = counts
	return nil
}

// rebuildGraph refreshes the projection after an exact restore. The bodies are
// already canonical, so a projection failure is a warning plus a reindex hint.
func (s *KnowledgeService) rebuildGraph(ctx context.Context, report *backup.RestoreReport) {
	if s.GraphProjector == nil {
		return
	}
	if _, err := s.GraphProjector.Rebuild(ctx); err != nil {
		slog.Warn("graph rebuild after restore failed", "error_type", fmt.Sprintf("%T", err))
		report.ReindexRequired = true
	}
}

const maxReportActions = 100
