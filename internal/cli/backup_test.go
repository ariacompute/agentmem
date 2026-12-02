package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"testing"

	"agentmem/internal/backup"
	"agentmem/internal/service"
)

// backupEnv points both the bundle and the archive directory at temp dirs.
func backupEnv(t *testing.T) (root, dir string) {
	t.Helper()
	root = filepath.Join(t.TempDir(), "bundle")
	dir = filepath.Join(t.TempDir(), "backups")
	t.Setenv("AGENTMEM_GIT_ROOT", root)
	t.Setenv("AGENTMEM_BACKUP_DIR", dir)
	return root, dir
}

func runJSON[T any](t *testing.T, args ...string) T {
	t.Helper()
	var buf bytes.Buffer
	if err := Run(args, &buf); err != nil {
		t.Fatalf("%v: %v", args, err)
	}
	var out T
	if err := json.Unmarshal(buf.Bytes(), &out); err != nil {
		t.Fatalf("%v output %q: %v", args, buf.String(), err)
	}
	return out
}

func TestBackupCommandsRoundTrip(t *testing.T) {
	_, dir := backupEnv(t)
	if err := Run([]string{
		"put", "--env", "../../nonexistent.env", "--id", "demo/a", "--subject", "alice",
		"--type", "Concept", "--title", "A", "--body", "# A", "--visibility", "public",
	}, io.Discard); err != nil {
		t.Fatal(err)
	}

	rec := runJSON[backup.Record](t, "backup", "--env", "../../nonexistent.env")
	if !backup.ValidName(rec.Name) || rec.Counts.Bodies != 1 || rec.SizeBytes <= 0 {
		t.Fatalf("record = %+v", rec)
	}
	if _, err := os.Stat(filepath.Join(dir, rec.Name)); err != nil {
		t.Fatalf("archive missing: %v", err)
	}

	// --out and --keep are honoured.
	outDir := filepath.Join(t.TempDir(), "other")
	other := runJSON[backup.Record](t, "backup", "--env", "../../nonexistent.env", "--out", outDir, "--keep", "1")
	if _, err := os.Stat(filepath.Join(outDir, other.Name)); err != nil {
		t.Fatalf("--out archive missing: %v", err)
	}

	listed := runJSON[struct {
		Archives []backup.Record `json:"archives"`
		Status   backup.Status   `json:"status"`
	}](t, "backups", "--env", "../../nonexistent.env", "--dir", dir)
	if len(listed.Archives) != 1 || listed.Archives[0].Name != rec.Name || listed.Status.Keep != 7 {
		t.Fatalf("listed = %+v", listed)
	}

	verified := runJSON[struct {
		Valid    bool            `json:"valid"`
		Manifest backup.Manifest `json:"manifest"`
	}](t, "verify-backup", "--in", filepath.Join(dir, rec.Name))
	if !verified.Valid || verified.Manifest.Counts.Bodies != 1 {
		t.Fatalf("verify = %+v", verified)
	}

	// A dry run into an empty bundle plans every body and writes nothing.
	t.Setenv("AGENTMEM_GIT_ROOT", filepath.Join(t.TempDir(), "fresh"))
	dry := runJSON[backup.RestoreReport](t, "restore", "--env", "../../nonexistent.env",
		"--in", rec.Name, "--mode", "merge", "--dry-run")
	if !dry.DryRun || dry.Applied != 1 {
		t.Fatalf("dry run = %+v", dry)
	}

	// Exact restore into the still-empty bundle by absolute path.
	report := runJSON[backup.RestoreReport](t, "restore", "--env", "../../nonexistent.env",
		"--in", filepath.Join(dir, rec.Name), "--mode", "exact")
	if report.Mode != backup.ModeExact || report.Applied != 1 {
		t.Fatalf("exact = %+v", report)
	}
}

func TestBackupCommandErrors(t *testing.T) {
	backupEnv(t)
	if err := Run([]string{"backup", "--nope"}, io.Discard); err == nil {
		t.Fatal("unknown flag must fail")
	}
	if err := Run([]string{"backup", "--env", writeTempEnv(t, "AGENTMEM_NOPE=1\n")}, io.Discard); err == nil {
		t.Fatal("invalid config must fail")
	}

	// A file where the directory should be makes creation fail.
	file := filepath.Join(t.TempDir(), "blocked")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := Run([]string{"backup", "--env", "../../nonexistent.env", "--out", filepath.Join(file, "sub")}, io.Discard); err == nil {
		t.Fatal("unwritable directory must fail")
	}

	// Listing a file is an error too.
	t.Setenv("AGENTMEM_BACKUP_DIR", file)
	if err := Run([]string{"backups", "--env", "../../nonexistent.env"}, io.Discard); err == nil {
		t.Fatal("listing a file must fail")
	}
}

func TestRestoreCommandErrors(t *testing.T) {
	backupEnv(t)
	cases := [][]string{
		{"restore", "--env", "../../nonexistent.env"},
		{"restore", "--env", "../../nonexistent.env", "--in", "x", "--mode", "bogus"},
		{"restore", "--env", "../../nonexistent.env", "--in", "x", "--conflict", "bogus"},
		{"restore", "--env", "../../nonexistent.env", "--in", "missing.tar.gz"},
		{"restore", "--nope"},
		{"verify-backup"},
		{"verify-backup", "--in", filepath.Join(t.TempDir(), "missing.tar.gz")},
	}
	for _, args := range cases {
		if err := Run(args, io.Discard); err == nil {
			t.Fatalf("%v must fail", args)
		}
	}
}

type fakeScheduler struct{ started, stopped int }

func (f *fakeScheduler) Start(context.Context) { f.started++ }
func (f *fakeScheduler) Stop()                 { f.stopped++ }

func TestServeStartsAndStopsBackupScheduler(t *testing.T) {
	offlineRoot(t)
	t.Setenv("AGENTMEM_BACKUP_ENABLED", "true")
	t.Setenv("AGENTMEM_BACKUP_DIR", filepath.Join(t.TempDir(), "backups"))
	fake := &fakeScheduler{}
	previous := startBackupScheduler
	startBackupScheduler = func(*service.KnowledgeService) backupScheduler { return fake }
	t.Cleanup(func() { startBackupScheduler = previous })

	if err := Run([]string{"serve", "--env", "../../nonexistent.env", "--addr", "not-a-valid-addr:!!"}, io.Discard); err == nil {
		t.Fatal("serve must fail on a bad listen address")
	}
	if fake.started != 1 || fake.stopped != 1 {
		t.Fatalf("scheduler lifecycle = %+v", fake)
	}
}

func TestDefaultBackupSchedulerWiring(t *testing.T) {
	offlineRoot(t)
	t.Setenv("AGENTMEM_BACKUP_DIR", filepath.Join(t.TempDir(), "backups"))
	t.Setenv("AGENTMEM_BACKUP_INTERVAL_MS", "60000")
	svc, err := mustAssemble("../../nonexistent.env")
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	scheduler := startBackupScheduler(svc)
	scheduler.Start(context.Background())
	scheduler.Start(context.Background()) // idempotent
	scheduler.Stop()
	scheduler.Stop()
}

func TestBackupCommandFlagAndAssemblyErrors(t *testing.T) {
	backupEnv(t)
	bad := writeTempEnv(t, "AGENTMEM_NOPE=1\n")
	for _, args := range [][]string{
		{"backups", "--nope"},
		{"backups", "--env", bad},
		{"restore", "--env", bad, "--in", "x"},
		{"verify-backup", "--nope"},
	} {
		if err := Run(args, io.Discard); err == nil {
			t.Fatalf("%v must fail", args)
		}
	}
}

func TestBackupRunTicks(t *testing.T) {
	_, dir := backupEnv(t)
	svc, err := mustAssemble("../../nonexistent.env")
	if err != nil {
		t.Fatal(err)
	}
	defer svc.Close()

	if err := backupRun(svc)(context.Background()); err != nil {
		t.Fatalf("scheduled run: %v", err)
	}
	records, err := svc.ListBackups(context.Background())
	if err != nil || len(records) != 1 {
		t.Fatalf("records = %+v (%v)", records, err)
	}
	if _, err := os.Stat(filepath.Join(dir, records[0].Name)); err != nil {
		t.Fatalf("archive missing: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := backupRun(svc)(ctx); err == nil {
		t.Fatal("a canceled tick must report an error")
	}
}
