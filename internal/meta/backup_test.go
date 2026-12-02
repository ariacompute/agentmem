package meta

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	sqlmock "github.com/DATA-DOG/go-sqlmock"
)

func TestFakeBackupExportIsDeterministic(t *testing.T) {
	ctx := context.Background()
	f := NewFakeStore()
	if err := f.UpsertConcept(ctx, ConceptMeta{ConceptID: "b", ContentHash: "h2", Visibility: "public", Status: "stable"}); err != nil {
		t.Fatal(err)
	}
	if err := f.UpsertConcept(ctx, ConceptMeta{ConceptID: "a", ContentHash: "h1", Visibility: "private", Owner: "alice", Status: "stable"}); err != nil {
		t.Fatal(err)
	}
	if err := f.PutACL(ctx, ACLEntry{Subject: "z", ConceptID: "a", Allow: true}); err != nil {
		t.Fatal(err)
	}
	if err := f.PutACL(ctx, ACLEntry{Subject: "a", ConceptID: "b", Allow: false}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetEngineFingerprint(ctx, "z", "fz"); err != nil {
		t.Fatal(err)
	}
	if err := f.SetEngineFingerprint(ctx, "a", "fa"); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveMigrationCursor(ctx, "z", Cursor{LastConceptID: "b"}); err != nil {
		t.Fatal(err)
	}
	if err := f.SaveMigrationCursor(ctx, "a", Cursor{LastConceptID: "a", Done: true}); err != nil {
		t.Fatal(err)
	}

	got, err := f.ExportBackup(ctx)
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if got.FormatVersion != BackupStateVersion {
		t.Fatalf("version = %d", got.FormatVersion)
	}
	if len(got.Concepts) != 2 || got.Concepts[0].ConceptID != "a" || got.Concepts[1].ConceptID != "b" {
		t.Fatalf("concepts order = %+v", got.Concepts)
	}
	if len(got.ACL) != 2 || got.ACL[0].Subject != "a" || got.ACL[1].Subject != "z" {
		t.Fatalf("acl order = %+v", got.ACL)
	}
	if len(got.Fingerprints) != 2 || got.Fingerprints[0].Adapter != "a" || got.Fingerprints[1].Adapter != "z" {
		t.Fatalf("fingerprints order = %+v", got.Fingerprints)
	}
	if len(got.Cursors) != 2 || got.Cursors[0].Job != "a" || got.Cursors[1].Job != "z" {
		t.Fatalf("cursors order = %+v", got.Cursors)
	}

	again, err := f.ExportBackup(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, again) {
		t.Fatal("two exports differ")
	}
}

func TestFakeBackupExportContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := NewFakeStore().ExportBackup(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if _, err := NewFakeStore().ImportBackup(ctx, BackupState{FormatVersion: BackupStateVersion}, ImportOptions{}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
}

func TestFakeBackupImportMergeAndReplace(t *testing.T) {
	ctx := context.Background()
	f := NewFakeStore()
	if err := f.UpsertConcept(ctx, ConceptMeta{ConceptID: "keep", Visibility: "public", Status: "stable"}); err != nil {
		t.Fatal(err)
	}
	if err := f.SetProjectionState(ctx, Projection{ConceptID: "keep", Adapter: "memory", Status: "ok"}); err != nil {
		t.Fatal(err)
	}
	if err := f.PutVector(ctx, "keep", Vector{1, 2}); err != nil {
		t.Fatal(err)
	}
	if err := f.UpsertGraphNode(ctx, GraphNodeRecord{ConceptID: "keep"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := f.AppendDecision(ctx, DecisionRecord{ConceptID: "keep"}); err != nil {
		t.Fatal(err)
	}
	if err := f.AppendComputation(ctx, ComputationRecord{JobID: "j", Verdict: "ok"}); err != nil {
		t.Fatal(err)
	}

	state := BackupState{
		FormatVersion: BackupStateVersion,
		Concepts: []ConceptMeta{
			{ConceptID: "keep", ContentHash: "new", Visibility: "team", Owner: "bob", Status: "stable"},
			{ConceptID: "added", ContentHash: "h", Visibility: "public", Status: "stable"},
		},
		ACL:          []ACLEntry{{Subject: "bob", ConceptID: "added", Allow: true}},
		Fingerprints: []EngineFingerprint{{Adapter: "memory", Fingerprint: "fp"}},
		Cursors:      []Cursor{{Job: "restore", LastConceptID: "added", Done: true}},
	}
	counts, err := f.ImportBackup(ctx, state, ImportOptions{})
	if err != nil {
		t.Fatalf("merge: %v", err)
	}
	if counts != (ImportCounts{Concepts: 2, ACL: 1, Fingerprints: 1, Cursors: 1}) {
		t.Fatalf("counts = %+v", counts)
	}
	got, err := f.GetConcept(ctx, "keep")
	if err != nil || got.ContentHash != "new" || got.Owner != "bob" {
		t.Fatalf("merged keep = %+v (%v)", got, err)
	}
	if ok, err := f.CheckACL(ctx, "bob", "added"); err != nil || !ok {
		t.Fatalf("acl = %v (%v)", ok, err)
	}
	if fp, _ := f.EngineFingerprint(ctx, "memory"); fp != "fp" {
		t.Fatalf("fingerprint = %q", fp)
	}
	if c, _ := f.MigrationCursor(ctx, "restore"); c.LastConceptID != "added" || !c.Done {
		t.Fatalf("cursor = %+v", c)
	}
	if ps, _ := f.ListProjections(ctx, ProjectionQuery{}); len(ps) != 1 {
		t.Fatalf("projections lost: %+v", ps)
	}
	if hits, _ := f.QueryVector(ctx, Vector{1, 2}, 1); len(hits) != 1 {
		t.Fatalf("vectors lost: %+v", hits)
	}
	if n, err := f.GetGraphNode(ctx, "keep"); err != nil || n.ConceptID != "keep" {
		t.Fatalf("graph lost: %+v (%v)", n, err)
	}
	if ds, _ := f.ListDecisions(ctx, DecisionQuery{}); len(ds) != 1 {
		t.Fatalf("audit lost: %+v", ds)
	}
	if cs, _ := f.ListComputations(ctx, ComputationQuery{}); len(cs) != 1 {
		t.Fatalf("computation audit lost: %+v", cs)
	}

	if _, err := f.ImportBackup(ctx, BackupState{FormatVersion: BackupStateVersion, Concepts: []ConceptMeta{
		{ConceptID: "only", Visibility: "public", Status: "stable"},
	}}, ImportOptions{Replace: true}); err != nil {
		t.Fatalf("replace: %v", err)
	}
	if _, err := f.GetConcept(ctx, "keep"); !errors.Is(err, errNotFound) {
		t.Fatalf("keep still present: %v", err)
	}
	if _, err := f.GetConcept(ctx, "only"); err != nil {
		t.Fatalf("only missing: %v", err)
	}
	if ds, _ := f.ListDecisions(ctx, DecisionQuery{}); len(ds) != 1 {
		t.Fatalf("replace deleted audit: %+v", ds)
	}
	if ps, _ := f.ListProjections(ctx, ProjectionQuery{}); len(ps) != 1 {
		t.Fatalf("replace deleted projections: %+v", ps)
	}
}

func TestFakeBackupImportInitialisesNilMaps(t *testing.T) {
	ctx := context.Background()
	f := &FakeStore{}
	if _, err := f.ImportBackup(ctx, BackupState{
		FormatVersion: BackupStateVersion,
		Concepts:      []ConceptMeta{{ConceptID: "a", Visibility: "public", Status: "stable"}},
		ACL:           []ACLEntry{{Subject: "s", ConceptID: "a", Allow: true}},
		Fingerprints:  []EngineFingerprint{{Adapter: "x", Fingerprint: "f"}},
		Cursors:       []Cursor{{Job: "j"}},
	}, ImportOptions{}); err != nil {
		t.Fatalf("import: %v", err)
	}
	if _, err := f.GetConcept(ctx, "a"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.ExportBackup(ctx); err != nil {
		t.Fatal(err)
	}
}

func TestBackupStateValidation(t *testing.T) {
	cases := map[string]BackupState{
		"version":     {FormatVersion: 99},
		"concept":     {Concepts: []ConceptMeta{{}}},
		"acl subject": {ACL: []ACLEntry{{ConceptID: "c"}}},
		"acl concept": {ACL: []ACLEntry{{Subject: "s"}}},
		"fingerprint": {Fingerprints: []EngineFingerprint{{}}},
		"cursor":      {Cursors: []Cursor{{}}},
	}
	for name, state := range cases {
		if _, err := NewFakeStore().ImportBackup(context.Background(), state, ImportOptions{}); err == nil {
			t.Fatalf("%s: expected error", name)
		}
	}
}

func TestPostgresExportBackup(t *testing.T) {
	s, mock := newMockStore(t)
	now := time.Now()
	mock.ExpectBegin()
	mock.ExpectQuery(`SELECT \* FROM "concepts_meta" ORDER BY concept_id`).
		WillReturnRows(sqlmock.NewRows([]string{"concept_id", "content_hash", "commit_sha", "visibility", "owner", "status", "created_at", "updated_at"}).
			AddRow("c1", "h", "sha", "public", "alice", "stable", now, now))
	mock.ExpectQuery(`SELECT \* FROM "acl" ORDER BY subject, concept_id`).
		WillReturnRows(sqlmock.NewRows([]string{"subject", "concept_id", "allow"}).AddRow("alice", "c1", true))
	mock.ExpectQuery(`SELECT \* FROM "engine_fingerprints" ORDER BY adapter`).
		WillReturnRows(sqlmock.NewRows([]string{"adapter", "fingerprint", "updated_at"}).AddRow("memory", "fp", now))
	mock.ExpectQuery(`SELECT \* FROM "migration_cursors" ORDER BY job`).
		WillReturnRows(sqlmock.NewRows([]string{"job", "last_concept_id", "done", "updated_at"}).AddRow("j", "c1", true, now))
	mock.ExpectCommit()

	state, err := s.ExportBackup(context.Background())
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	if len(state.Concepts) != 1 || len(state.ACL) != 1 || len(state.Fingerprints) != 1 || len(state.Cursors) != 1 {
		t.Fatalf("state = %+v", state)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresExportBackupErrors(t *testing.T) {
	boom := errors.New("boom")
	cases := map[string]func(sqlmock.Sqlmock){
		"concepts": func(m sqlmock.Sqlmock) { m.ExpectQuery(`SELECT \* FROM "concepts_meta"`).WillReturnError(boom) },
		"acl": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`SELECT \* FROM "concepts_meta"`).WillReturnRows(sqlmock.NewRows([]string{"concept_id"}))
			m.ExpectQuery(`SELECT \* FROM "acl"`).WillReturnError(boom)
		},
		"fingerprints": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`SELECT \* FROM "concepts_meta"`).WillReturnRows(sqlmock.NewRows([]string{"concept_id"}))
			m.ExpectQuery(`SELECT \* FROM "acl"`).WillReturnRows(sqlmock.NewRows([]string{"subject"}))
			m.ExpectQuery(`SELECT \* FROM "engine_fingerprints"`).WillReturnError(boom)
		},
		"cursors": func(m sqlmock.Sqlmock) {
			m.ExpectQuery(`SELECT \* FROM "concepts_meta"`).WillReturnRows(sqlmock.NewRows([]string{"concept_id"}))
			m.ExpectQuery(`SELECT \* FROM "acl"`).WillReturnRows(sqlmock.NewRows([]string{"subject"}))
			m.ExpectQuery(`SELECT \* FROM "engine_fingerprints"`).WillReturnRows(sqlmock.NewRows([]string{"adapter"}))
			m.ExpectQuery(`SELECT \* FROM "migration_cursors"`).WillReturnError(boom)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			s, mock := newMockStore(t)
			mock.ExpectBegin()
			setup(mock)
			mock.ExpectRollback()
			if _, err := s.ExportBackup(context.Background()); err == nil {
				t.Fatal("expected error")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestPostgresImportBackupMerge(t *testing.T) {
	s, mock := newMockStore(t)
	now := time.Now()
	state := BackupState{
		FormatVersion: BackupStateVersion,
		Concepts:      []ConceptMeta{{ConceptID: "c1", Visibility: "public", Status: "stable", CreatedAt: now, UpdatedAt: now}},
		ACL:           []ACLEntry{{Subject: "a", ConceptID: "c1", Allow: true}},
		Fingerprints:  []EngineFingerprint{{Adapter: "memory", Fingerprint: "fp", UpdatedAt: now}},
		Cursors:       []Cursor{{Job: "j", LastConceptID: "c1", UpdatedAt: now}},
	}
	mock.ExpectBegin()
	mock.ExpectExec(`INSERT INTO "concepts_meta"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO "acl"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO "engine_fingerprints"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectExec(`INSERT INTO "migration_cursors"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	counts, err := s.ImportBackup(context.Background(), state, ImportOptions{})
	if err != nil {
		t.Fatalf("import: %v", err)
	}
	if counts != (ImportCounts{Concepts: 1, ACL: 1, Fingerprints: 1, Cursors: 1}) {
		t.Fatalf("counts = %+v", counts)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresImportBackupReplace(t *testing.T) {
	s, mock := newMockStore(t)
	state := BackupState{FormatVersion: BackupStateVersion, Concepts: []ConceptMeta{{ConceptID: "c1", Visibility: "public", Status: "stable"}}}
	mock.ExpectBegin()
	for _, table := range []string{"concepts_meta", "acl", "engine_fingerprints", "migration_cursors"} {
		mock.ExpectExec(`DELETE FROM "` + table + `"`).WillReturnResult(sqlmock.NewResult(0, 0))
	}
	mock.ExpectExec(`INSERT INTO "concepts_meta"`).WillReturnResult(sqlmock.NewResult(1, 1))
	mock.ExpectCommit()

	if _, err := s.ImportBackup(context.Background(), state, ImportOptions{Replace: true}); err != nil {
		t.Fatalf("import: %v", err)
	}
	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresImportBackupErrors(t *testing.T) {
	boom := errors.New("boom")
	if _, err := (&PostgresStore{}).ImportBackup(context.Background(), BackupState{FormatVersion: 99}, ImportOptions{}); err == nil {
		t.Fatal("version must be rejected before touching the database")
	}

	cases := map[string]struct {
		state BackupState
		opts  ImportOptions
		setup func(sqlmock.Sqlmock)
	}{
		"delete": {
			state: BackupState{FormatVersion: BackupStateVersion},
			opts:  ImportOptions{Replace: true},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec(`DELETE FROM "concepts_meta"`).WillReturnError(boom)
			},
		},
		"concept batch": {
			state: BackupState{FormatVersion: BackupStateVersion, Concepts: []ConceptMeta{{ConceptID: "c"}}},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec(`INSERT INTO "concepts_meta"`).WillReturnError(boom)
			},
		},
		"acl batch": {
			state: BackupState{FormatVersion: BackupStateVersion, ACL: []ACLEntry{{Subject: "s", ConceptID: "c"}}},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec(`INSERT INTO "acl"`).WillReturnError(boom)
			},
		},
		"fingerprint batch": {
			state: BackupState{FormatVersion: BackupStateVersion, Fingerprints: []EngineFingerprint{{Adapter: "a"}}},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec(`INSERT INTO "engine_fingerprints"`).WillReturnError(boom)
			},
		},
		"cursor batch": {
			state: BackupState{FormatVersion: BackupStateVersion, Cursors: []Cursor{{Job: "j"}}},
			setup: func(m sqlmock.Sqlmock) {
				m.ExpectExec(`INSERT INTO "migration_cursors"`).WillReturnError(boom)
			},
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			s, mock := newMockStore(t)
			mock.ExpectBegin()
			tc.setup(mock)
			mock.ExpectRollback()
			if _, err := s.ImportBackup(context.Background(), tc.state, tc.opts); err == nil {
				t.Fatal("expected error")
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
