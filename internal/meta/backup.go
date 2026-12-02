package meta

import (
	"context"
	"errors"
	"fmt"
)

// BackupStateVersion is the version of the portable metadata snapshot embedded
// in a backup archive. The archive format owns the outer version; this one
// guards the shape of the structured state on its own so a future change can be
// refused even if the outer container is unchanged.
const BackupStateVersion = 1

// BackupState is the durable, portable subset of the metadata store.
//
// Projections, vectors, graph rows and audit trails are deliberately absent:
// they are rebuildable or historical, not authoritative, and a backup restore
// must not resurrect a projection that contradicts the canonical body.
type BackupState struct {
	FormatVersion int                 `json:"format_version"`
	Concepts      []ConceptMeta       `json:"concepts"`
	ACL           []ACLEntry          `json:"acl"`
	Fingerprints  []EngineFingerprint `json:"fingerprints"`
	Cursors       []Cursor            `json:"cursors"`
}

// ImportOptions controls how a snapshot is applied to an existing store.
// Replace removes the four durable tables before inserting, which is the exact
// restore contract; the zero value merges by primary key.
type ImportOptions struct {
	Replace bool
}

// ImportCounts reports how many rows of each kind were written.
type ImportCounts struct {
	Concepts     int `json:"concepts"`
	ACL          int `json:"acl"`
	Fingerprints int `json:"fingerprints"`
	Cursors      int `json:"cursors"`
}

// BackupStore is the optional metadata capability used by the backup feature.
// It is a separate port (like GraphIndex and SQLExecutor) so the core
// MetaStore stays unchanged, and a test double that only needs the core does
// not have to grow two more methods.
type BackupStore interface {
	ExportBackup(ctx context.Context) (BackupState, error)
	ImportBackup(ctx context.Context, state BackupState, opts ImportOptions) (ImportCounts, error)
}

// ErrBackupEntry reports a snapshot row whose primary key is empty. The backup
// package validates concept ids before calling, but the port must not write a
// row that could never be read back.
var ErrBackupEntry = errors.New("meta: backup entry has an empty key")

func validateBackupState(state BackupState) error {
	if state.FormatVersion != 0 && state.FormatVersion != BackupStateVersion {
		return fmt.Errorf("meta: unsupported backup state version %d", state.FormatVersion)
	}
	for _, c := range state.Concepts {
		if c.ConceptID == "" {
			return fmt.Errorf("%w: concept", ErrBackupEntry)
		}
	}
	for _, a := range state.ACL {
		if a.Subject == "" || a.ConceptID == "" {
			return fmt.Errorf("%w: acl", ErrBackupEntry)
		}
	}
	for _, f := range state.Fingerprints {
		if f.Adapter == "" {
			return fmt.Errorf("%w: fingerprint", ErrBackupEntry)
		}
	}
	for _, c := range state.Cursors {
		if c.Job == "" {
			return fmt.Errorf("%w: cursor", ErrBackupEntry)
		}
	}
	return nil
}
