package backup

import (
	"errors"
	"testing"
	"time"

	"agentmem/internal/meta"
)

func TestArchiveNameRoundTrip(t *testing.T) {
	at := time.Date(2026, 12, 2, 10, 15, 0, 123000000, time.UTC)
	name := ArchiveName(at)
	if name != "agentmem-backup-20261202T101500123Z.tar.gz" {
		t.Fatalf("name = %q", name)
	}
	got, err := ParseArchiveName(name)
	if err != nil || !got.Equal(at) {
		t.Fatalf("parse = %v (%v)", got, err)
	}
	if !ValidName(name) {
		t.Fatal("ValidName rejected a canonical name")
	}
	for _, bad := range []string{
		"", "x", "agentmem-backup-20261202T101500123.tar.gz",
		"agentmem-backup-20261202101500123Z.tar.gz",
		"agentmem-backup-20261302T101500123Z.tar.gz",
		"../agentmem-backup-20261202T101500123Z.tar.gz",
	} {
		if ValidName(bad) {
			t.Fatalf("ValidName accepted %q", bad)
		}
		if _, err := ParseArchiveName(bad); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("ParseArchiveName(%q) = %v", bad, err)
		}
	}
}

func TestParseModeAndConflict(t *testing.T) {
	for raw, want := range map[string]Mode{"": ModeAuto, "auto": ModeAuto, " exact ": ModeExact, "merge": ModeMerge} {
		got, err := ParseMode(raw)
		if err != nil || got != want {
			t.Fatalf("ParseMode(%q) = %q (%v)", raw, got, err)
		}
	}
	if _, err := ParseMode("sideways"); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("bad mode = %v", err)
	}
	for raw, want := range map[string]Conflict{"": ConflictArchive, "archive": ConflictArchive, " skip ": ConflictSkip, "fail": ConflictFail} {
		got, err := ParseConflict(raw)
		if err != nil || got != want {
			t.Fatalf("ParseConflict(%q) = %q (%v)", raw, got, err)
		}
	}
	if _, err := ParseConflict("keep"); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("bad conflict = %v", err)
	}
}

func TestRestoreOptionsValidate(t *testing.T) {
	for _, opts := range []RestoreOptions{
		{}, {Mode: ModeAuto}, {Mode: ModeExact, Conflict: ConflictArchive},
		{Mode: ModeMerge, Conflict: ConflictSkip}, {Mode: ModeMerge, Conflict: ConflictFail},
	} {
		if err := opts.Validate(); err != nil {
			t.Fatalf("%+v: %v", opts, err)
		}
	}
	for _, opts := range []RestoreOptions{
		{Mode: "x"}, {Mode: ModeMerge, Conflict: "x"},
	} {
		if err := opts.Validate(); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("%+v: %v", opts, err)
		}
	}
}

func TestValidateManifest(t *testing.T) {
	valid := Manifest{
		Format:        FormatName,
		FormatVersion: FormatVersion,
		CreatedAt:     time.Now().UTC(),
		Members: []Member{
			{Name: memberMetadata, Size: 1, SHA256: "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},
			{Name: memberBundle, Size: 1, SHA256: "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"},
		},
	}
	if err := validateManifest(valid); err != nil {
		t.Fatalf("valid: %v", err)
	}
	cases := map[string]func(*Manifest){
		"format":     func(m *Manifest) { m.Format = "x" },
		"version":    func(m *Manifest) { m.FormatVersion = 2 },
		"created_at": func(m *Manifest) { m.CreatedAt = time.Time{} },
		"counts":     func(m *Manifest) { m.Counts.Concepts = -1 },
		"members":    func(m *Manifest) { m.Members = m.Members[:1] },
		"unknown":    func(m *Manifest) { m.Members[0].Name = "x" },
		"duplicate":  func(m *Manifest) { m.Members[0].Name = m.Members[1].Name },
		"size":       func(m *Manifest) { m.Members[0].Size = -1 },
		"digest":     func(m *Manifest) { m.Members[0].SHA256 = "x" },
	}
	for name, mutate := range cases {
		m := valid
		m.Members = append([]Member(nil), valid.Members...)
		mutate(&m)
		if err := validateManifest(m); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}

func TestValidateState(t *testing.T) {
	valid := meta.BackupState{
		FormatVersion: meta.BackupStateVersion,
		Concepts: []meta.ConceptMeta{{
			ConceptID: "a/b", ContentHash: "h", Visibility: "public", Status: "stable",
		}},
		ACL:          []meta.ACLEntry{{Subject: "alice", ConceptID: "a/b"}},
		Fingerprints: []meta.EngineFingerprint{{Adapter: "memory", Fingerprint: "fp"}},
		Cursors:      []meta.Cursor{{Job: "j"}},
	}
	if err := validateState(&valid); err != nil {
		t.Fatalf("valid: %v", err)
	}
	zero := valid
	zero.FormatVersion = 0
	if err := validateState(&zero); err != nil || zero.FormatVersion != meta.BackupStateVersion {
		t.Fatalf("zero version = %d (%v)", zero.FormatVersion, err)
	}
	cases := map[string]func(*meta.BackupState){
		"version":       func(s *meta.BackupState) { s.FormatVersion = 9 },
		"concept id":    func(s *meta.BackupState) { s.Concepts[0].ConceptID = "index" },
		"concept long":  func(s *meta.BackupState) { s.Concepts[0].Owner = string(make([]byte, 129)) },
		"visibility":    func(s *meta.BackupState) { s.Concepts[0].Visibility = "secret" },
		"no status":     func(s *meta.BackupState) { s.Concepts[0].Status = "" },
		"acl":           func(s *meta.BackupState) { s.ACL[0].Subject = "" },
		"acl concept":   func(s *meta.BackupState) { s.ACL[0].ConceptID = "index" },
		"fingerprint":   func(s *meta.BackupState) { s.Fingerprints[0].Adapter = "" },
		"fingerprintlf": func(s *meta.BackupState) { s.Fingerprints[0].Fingerprint = string(make([]byte, 257)) },
		"cursor":        func(s *meta.BackupState) { s.Cursors[0].Job = "" },
		"cursor last":   func(s *meta.BackupState) { s.Cursors[0].LastConceptID = string(make([]byte, 513)) },
	}
	for name, mutate := range cases {
		state := valid
		state.Concepts = append([]meta.ConceptMeta(nil), valid.Concepts...)
		state.ACL = append([]meta.ACLEntry(nil), valid.ACL...)
		state.Fingerprints = append([]meta.EngineFingerprint(nil), valid.Fingerprints...)
		state.Cursors = append([]meta.Cursor(nil), valid.Cursors...)
		mutate(&state)
		if err := validateState(&state); !errors.Is(err, ErrInvalidArchive) {
			t.Fatalf("%s: %v", name, err)
		}
	}
}
