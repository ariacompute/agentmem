package meta

import (
	"context"
	"sort"
)

// ExportBackup returns a deterministic snapshot of the durable fake state.
// Maps are sorted by their primary key so two exports of the same store are
// byte-identical, which makes archive checksums and tests stable.
func (f *FakeStore) ExportBackup(ctx context.Context) (BackupState, error) {
	if err := ctx.Err(); err != nil {
		return BackupState{}, err
	}
	f.mu.Lock()
	defer f.mu.Unlock()

	out := BackupState{FormatVersion: BackupStateVersion}

	ids := make([]string, 0, len(f.concepts))
	for id := range f.concepts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		out.Concepts = append(out.Concepts, f.concepts[id])
	}

	aclKeys := make([]string, 0, len(f.acl))
	for key := range f.acl {
		aclKeys = append(aclKeys, key)
	}
	sort.Strings(aclKeys)
	for _, key := range aclKeys {
		out.ACL = append(out.ACL, f.acl[key])
	}

	adapters := make([]string, 0, len(f.fingerprint))
	for adapter := range f.fingerprint {
		adapters = append(adapters, adapter)
	}
	sort.Strings(adapters)
	for _, adapter := range adapters {
		out.Fingerprints = append(out.Fingerprints, EngineFingerprint{
			Adapter: adapter, Fingerprint: f.fingerprint[adapter],
		})
	}

	jobs := make([]string, 0, len(f.cursors))
	for job := range f.cursors {
		jobs = append(jobs, job)
	}
	sort.Strings(jobs)
	for _, job := range jobs {
		out.Cursors = append(out.Cursors, f.cursors[job])
	}

	return out, ctx.Err()
}

// ImportBackup merges a snapshot into the fake store. Replace resets only the
// four durable collections: projections, vectors, graph rows and the audit
// trail stay untouched, exactly like the PostgreSQL implementation.
func (f *FakeStore) ImportBackup(ctx context.Context, state BackupState, opts ImportOptions) (ImportCounts, error) {
	if err := ctx.Err(); err != nil {
		return ImportCounts{}, err
	}
	if err := validateBackupState(state); err != nil {
		return ImportCounts{}, err
	}
	var counts ImportCounts
	f.mu.Lock()
	defer f.mu.Unlock()
	if opts.Replace {
		f.concepts = map[string]ConceptMeta{}
		f.acl = map[string]ACLEntry{}
		f.fingerprint = map[string]string{}
		f.cursors = map[string]Cursor{}
	}
	if f.concepts == nil {
		f.concepts = map[string]ConceptMeta{}
	}
	if f.acl == nil {
		f.acl = map[string]ACLEntry{}
	}
	if f.fingerprint == nil {
		f.fingerprint = map[string]string{}
	}
	if f.cursors == nil {
		f.cursors = map[string]Cursor{}
	}
	for _, c := range state.Concepts {
		f.concepts[c.ConceptID] = c
		counts.Concepts++
	}
	for _, a := range state.ACL {
		f.acl[aclKey(a.Subject, a.ConceptID)] = a
		counts.ACL++
	}
	for _, fp := range state.Fingerprints {
		f.fingerprint[fp.Adapter] = fp.Fingerprint
		counts.Fingerprints++
	}
	for _, c := range state.Cursors {
		f.cursors[c.Job] = c
		counts.Cursors++
	}
	return counts, ctx.Err()
}
