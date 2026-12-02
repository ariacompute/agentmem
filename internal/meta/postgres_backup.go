package meta

import (
	"context"
	"database/sql"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

// ExportBackup reads the four durable tables in one read-only transaction so a
// concurrent writer cannot make the snapshot internally inconsistent. The
// ordering makes the JSON stable across runs.
func (s *PostgresStore) ExportBackup(ctx context.Context) (BackupState, error) {
	out := BackupState{FormatVersion: BackupStateVersion}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Order("concept_id").Find(&out.Concepts).Error; err != nil {
			return err
		}
		if err := tx.Order("subject, concept_id").Find(&out.ACL).Error; err != nil {
			return err
		}
		if err := tx.Order("adapter").Find(&out.Fingerprints).Error; err != nil {
			return err
		}
		return tx.Order("job").Find(&out.Cursors).Error
	}, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return BackupState{}, err
	}
	return out, nil
}

// ImportBackup writes a snapshot in one transaction. Replace clears the four
// durable tables first; audit trails are never deleted by a restore.
func (s *PostgresStore) ImportBackup(ctx context.Context, state BackupState, opts ImportOptions) (ImportCounts, error) {
	if err := validateBackupState(state); err != nil {
		return ImportCounts{}, err
	}
	counts := ImportCounts{
		Concepts: len(state.Concepts), ACL: len(state.ACL),
		Fingerprints: len(state.Fingerprints), Cursors: len(state.Cursors),
	}
	err := s.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if opts.Replace {
			for _, model := range []any{
				&ConceptMeta{}, &ACLEntry{}, &EngineFingerprint{}, &Cursor{},
			} {
				// GORM refuses an unrestricted DELETE unless the caller opts in;
				// this is the one place where wiping a table is the intent.
				if err := tx.Session(&gorm.Session{AllowGlobalUpdate: true}).Delete(model).Error; err != nil {
					return err
				}
			}
		}
		if len(state.Concepts) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "concept_id"}},
				DoUpdates: clause.AssignmentColumns([]string{
					"content_hash", "commit_sha", "visibility", "owner", "status", "updated_at",
				}),
			}).CreateInBatches(&state.Concepts, 100).Error; err != nil {
				return err
			}
		}
		if len(state.ACL) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "subject"}, {Name: "concept_id"}},
				DoUpdates: clause.AssignmentColumns([]string{"allow"}),
			}).CreateInBatches(&state.ACL, 100).Error; err != nil {
				return err
			}
		}
		if len(state.Fingerprints) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "adapter"}},
				DoUpdates: clause.AssignmentColumns([]string{"fingerprint", "updated_at"}),
			}).CreateInBatches(&state.Fingerprints, 100).Error; err != nil {
				return err
			}
		}
		if len(state.Cursors) > 0 {
			if err := tx.Clauses(clause.OnConflict{
				Columns:   []clause.Column{{Name: "job"}},
				DoUpdates: clause.AssignmentColumns([]string{"last_concept_id", "done", "updated_at"}),
			}).CreateInBatches(&state.Cursors, 100).Error; err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return ImportCounts{}, err
	}
	return counts, nil
}
