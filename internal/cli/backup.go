package cli

import (
	"context"
	"errors"
	"io"

	"agentmem/internal/backup"
)

// cmdBackup writes one archive. --out is a directory: the canonical file name
// carries the timestamp at millisecond precision, so a run that lands on an
// already occupied millisecond moves to the next free one instead of replacing
// an existing archive. A user-chosen file name would make the archive invisible
// to "backups".
func cmdBackup(args []string, out io.Writer) error {
	fs := newFlags("backup")
	envPath := fs.String("env", "", "path to .env file (default .env)")
	dir := fs.String("out", "", "output directory (default is AGENTMEM_BACKUP_DIR)")
	keep := fs.Int("keep", 0, "archives to retain (default is AGENTMEM_BACKUP_KEEP)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	svc, err := assemble(*envPath)
	if err != nil {
		return err
	}
	defer svc.Close()
	rec, err := svc.CreateBackup(context.Background(), backup.CreateOptions{Dir: *dir, Keep: *keep})
	if err != nil {
		return err
	}
	return printJSON(out, rec)
}

func cmdBackups(args []string, out io.Writer) error {
	fs := newFlags("backups")
	envPath := fs.String("env", "", "path to .env file (default .env)")
	dir := fs.String("dir", "", "directory to list (default is AGENTMEM_BACKUP_DIR)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	svc, err := assemble(*envPath)
	if err != nil {
		return err
	}
	defer svc.Close()
	if *dir != "" {
		svc.Config.Backup.Dir = *dir
	}
	records, err := svc.ListBackups(context.Background())
	if err != nil {
		return err
	}
	status := svc.BackupStatus()
	return printJSON(out, map[string]any{"archives": records, "status": status})
}

func cmdRestore(args []string, out io.Writer) error {
	fs := newFlags("restore")
	envPath := fs.String("env", "", "path to .env file (default .env)")
	in := fs.String("in", "", "archive name in AGENTMEM_BACKUP_DIR or a file path")
	mode := fs.String("mode", "", "auto|exact|merge (default auto)")
	conflict := fs.String("conflict", "", "archive|skip|fail (default archive)")
	dryRun := fs.Bool("dry-run", false, "plan only, write nothing")
	force := fs.Bool("force", false, "replace a non-empty bundle in exact mode")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("restore: --in is required")
	}
	parsedMode, err := backup.ParseMode(*mode)
	if err != nil {
		return err
	}
	parsedConflict, err := backup.ParseConflict(*conflict)
	if err != nil {
		return err
	}
	svc, err := assemble(*envPath)
	if err != nil {
		return err
	}
	defer svc.Close()
	report, err := svc.RestoreBackup(context.Background(), *in, backup.RestoreOptions{
		Mode: parsedMode, Conflict: parsedConflict, DryRun: *dryRun, Force: *force,
	})
	if err != nil {
		return err
	}
	return printJSON(out, report)
}

// cmdVerifyBackup is deliberately independent of configuration: an operator
// must be able to inspect an archive copied from another host.
func cmdVerifyBackup(args []string, out io.Writer) error {
	fs := newFlags("verify-backup")
	in := fs.String("in", "", "archive path")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *in == "" {
		return errors.New("verify-backup: --in is required")
	}
	archive, err := backup.Open(*in)
	if err != nil {
		return err
	}
	defer archive.Close()
	return printJSON(out, struct {
		Valid    bool            `json:"valid"`
		Path     string          `json:"path"`
		Manifest backup.Manifest `json:"manifest"`
	}{Valid: true, Path: *in, Manifest: archive.Manifest})
}
