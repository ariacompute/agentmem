package config

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestBackupDefaults(t *testing.T) {
	cfg := Default()
	if cfg.Backup.Enabled || cfg.Backup.IntervalMS != 21600000 || cfg.Backup.Keep != 7 ||
		cfg.Backup.Dir != "./data/backups" {
		t.Fatalf("backup defaults = %+v", cfg.Backup)
	}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("default backup must validate: %v", err)
	}
}

func TestBackupValidationRejectsBadBounds(t *testing.T) {
	cases := map[string]func(*Config){
		"short interval":  func(c *Config) { c.Backup.IntervalMS = 59999 },
		"long interval":   func(c *Config) { c.Backup.IntervalMS = 604800001 },
		"small keep":      func(c *Config) { c.Backup.Keep = 0 },
		"large keep":      func(c *Config) { c.Backup.Keep = 366 },
		"empty dir":       func(c *Config) { c.Backup.Dir = "  " },
		"dir inside root": func(c *Config) { c.Backup.Dir = filepath.Join(c.Git.Root, "backups") },
		"dir is root":     func(c *Config) { c.Backup.Dir = c.Git.Root },
	}
	for name, mutate := range cases {
		cfg := Default()
		mutate(cfg)
		if err := cfg.Validate(); err == nil {
			t.Fatalf("%s must be rejected", name)
		}
	}
}

func TestBackupDirSiblingIsAccepted(t *testing.T) {
	cfg := Default()
	cfg.Git.Root = filepath.Join(t.TempDir(), "bundle")
	cfg.Backup.Dir = filepath.Join(filepath.Dir(cfg.Git.Root), "backups")
	if err := cfg.Validate(); err != nil {
		t.Fatalf("sibling backup dir rejected: %v", err)
	}
}

func TestBackupEnvKeys(t *testing.T) {
	p := writeEnv(t, "AGENTMEM_BACKUP_ENABLED=true\n"+
		"AGENTMEM_BACKUP_INTERVAL_MS=60000\n"+
		"AGENTMEM_BACKUP_DIR=./var/backups\n"+
		"AGENTMEM_BACKUP_KEEP=3\n")
	cfg, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Backup.Enabled || cfg.Backup.IntervalMS != 60000 ||
		cfg.Backup.Dir != "./var/backups" || cfg.Backup.Keep != 3 {
		t.Fatalf("backup env = %+v", cfg.Backup)
	}
}

func TestBackupProcessEnvOverridesFile(t *testing.T) {
	t.Setenv("AGENTMEM_BACKUP_KEEP", "9")
	cfg, err := Load(writeEnv(t, "AGENTMEM_BACKUP_KEEP=2\n"))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Backup.Keep != 9 {
		t.Fatalf("keep = %d", cfg.Backup.Keep)
	}
}

func TestBackupDotenvFileIsValid(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ".env")
	body := "AGENTMEM_GIT_ROOT=" + filepath.Join(dir, "bundle") + "\n" +
		"AGENTMEM_BACKUP_ENABLED=true\n" +
		"AGENTMEM_BACKUP_DIR=" + filepath.Join(dir, "backups") + "\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err != nil {
		t.Fatalf("backup env file rejected: %v", err)
	}
}

func TestBackupDirWithinErrors(t *testing.T) {
	boom := errors.New("boom")
	real := absPath
	t.Cleanup(func() { absPath = real })

	calls := 0
	absPath = func(path string) (string, error) {
		calls++
		if calls == 1 {
			return "", boom
		}
		return real(path)
	}
	if err := Default().Validate(); err == nil {
		t.Fatal("an unresolvable git root must fail closed")
	}

	calls = 0
	absPath = func(path string) (string, error) {
		calls++
		if calls == 2 {
			return "", boom
		}
		return real(path)
	}
	if err := Default().Validate(); err == nil {
		t.Fatal("an unresolvable backup dir must fail closed")
	}
}
