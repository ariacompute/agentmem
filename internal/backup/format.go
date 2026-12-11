// Package backup owns the portable archive format, its verification and the
// file-level restore primitives. It deliberately has no knowledge of the
// service or HTTP layers: callers pass ports and receive plain values.
package backup

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"agentmem/internal/meta"
	"agentmem/internal/okf"
)

const (
	// FormatName identifies an agentmem backup archive.
	FormatName = "agentmem-backup"
	// FormatVersion is the only archive layout this build can read.
	FormatVersion = 1

	memberManifest = "manifest.json"
	memberMetadata = "metadata.json"
	memberBundle   = "bundle.tar"
)

var (
	// ErrBusy is returned when a backup or restore is already running.
	ErrBusy = errors.New("backup: another backup or restore is running")
	// ErrInvalidArchive marks a file that is not a well-formed backup.
	ErrInvalidArchive = errors.New("backup: invalid archive")
	// ErrArchiveExists marks an upload whose name is already present.
	ErrArchiveExists = errors.New("backup: archive already exists")
	// ErrNameExhausted marks a directory where no archive name in the bounded
	// search window is free. It is an internal or environment fault (the clock
	// or the directory is not what this process expects), not a conflict.
	ErrNameExhausted = errors.New("backup: no free archive name in the backup directory")
	// ErrTargetNotEmpty marks an exact restore into an existing bundle.
	ErrTargetNotEmpty = errors.New("backup: restore target is not empty")
	// ErrTooLarge marks an archive that exceeds the extraction bounds.
	ErrTooLarge = errors.New("backup: archive exceeds the extraction limit")
	// ErrConflict marks a merge restore that stopped on a conflicting body.
	ErrConflict = errors.New("backup: restore conflict")
	// ErrUnsupported marks a metadata store without the backup capability.
	ErrUnsupported = errors.New("backup: metadata store does not support backup")
)

// Manifest is the first member of every archive.
type Manifest struct {
	Format        string    `json:"format"`
	FormatVersion int       `json:"format_version"`
	CreatedAt     time.Time `json:"created_at"`
	GitHead       string    `json:"git_head,omitempty"`
	Counts        Counts    `json:"counts"`
	Members       []Member  `json:"members"`
}

// Counts summarises what the archive holds.
type Counts struct {
	Concepts     int `json:"concepts"`
	ACL          int `json:"acl"`
	Fingerprints int `json:"fingerprints"`
	Cursors      int `json:"cursors"`
	Bodies       int `json:"bodies"`
}

// Member is one file inside the outer tar.
type Member struct {
	Name   string `json:"name"`
	Size   int64  `json:"size"`
	SHA256 string `json:"sha256"`
}

// Record describes one archive on disk.
type Record struct {
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"created_at"`
	SizeBytes int64     `json:"size_bytes"`
	GitHead   string    `json:"git_head,omitempty"`
	Counts    Counts    `json:"counts"`
	// ManifestUnreadable reports that the manifest could not be read, so
	// Counts and GitHead are unknown rather than zero. Creation and upload
	// always return a readable record.
	ManifestUnreadable bool `json:"manifest_unreadable,omitempty"`
}

// LastRun is the outcome of the most recent scheduled or manual backup.
type LastRun struct {
	At     time.Time `json:"at"`
	Status string    `json:"status"`
	Bytes  int64     `json:"bytes"`
}

// Status is the read-only view exposed to the CLI and HTTP status endpoint.
type Status struct {
	Scheduled      bool     `json:"scheduled"`
	IntervalMS     int      `json:"interval_ms"`
	Keep           int      `json:"keep"`
	Running        bool     `json:"running"`
	Last           *LastRun `json:"last"`
	MaxUploadBytes int64    `json:"max_upload_bytes"`
}

// CreateOptions controls one archive.
type CreateOptions struct {
	Dir  string
	Keep int
}

// Deps are the ports a backup creation needs.
type Deps struct {
	BundleRoot string
	Meta       meta.BackupStore
	Head       func() (string, error)
}

// Mode is a restore strategy.
type Mode string

const (
	ModeAuto  Mode = "auto"
	ModeExact Mode = "exact"
	ModeMerge Mode = "merge"
)

// Conflict is the merge policy for a concept that exists on both sides.
type Conflict string

const (
	ConflictArchive Conflict = "archive"
	ConflictSkip    Conflict = "skip"
	ConflictFail    Conflict = "fail"
)

// RestoreOptions controls one restore.
type RestoreOptions struct {
	Mode     Mode
	Conflict Conflict
	DryRun   bool
	Force    bool
}

// Action is one per-concept outcome in a restore report.
type Action struct {
	ConceptID string `json:"concept_id"`
	Action    string `json:"action"`
}

// Source describes the archive a restore report came from.
type Source struct {
	CreatedAt time.Time `json:"created_at"`
	GitHead   string    `json:"git_head,omitempty"`
	Counts    Counts    `json:"counts"`
}

// RestoreReport is the result of a restore (or a dry run).
type RestoreReport struct {
	Mode            Mode              `json:"mode"`
	DryRun          bool              `json:"dry_run"`
	Source          Source            `json:"source"`
	Applied         int               `json:"applied"`
	Skipped         int               `json:"skipped"`
	Conflicts       int               `json:"conflicts"`
	Mismatched      int               `json:"mismatched"`
	Metadata        meta.ImportCounts `json:"metadata"`
	Actions         []Action          `json:"actions"`
	ReindexRequired bool              `json:"reindex_required"`
}

// BundleFile is one extracted bundle entry. ConceptID is empty for resources.
type BundleFile struct {
	Rel       string
	ConceptID string
	Data      []byte
}

var archiveNameRe = regexp.MustCompile(`^agentmem-backup-[0-9]{8}T[0-9]{9}Z\.tar\.gz$`)

const archiveTimeLayout = "20060102T150405"

// ArchiveName builds the canonical file name for a moment in time. Go's time
// layout has no fractional-second token without a separator, so milliseconds
// are appended explicitly; that keeps the name sortable and avoids a dot.
func ArchiveName(at time.Time) string {
	u := at.UTC()
	return fmt.Sprintf("%s-%s%03dZ.tar.gz", FormatName, u.Format(archiveTimeLayout), u.Nanosecond()/1e6)
}

// ParseArchiveName validates a canonical name and returns its timestamp.
func ParseArchiveName(name string) (time.Time, error) {
	if !archiveNameRe.MatchString(name) {
		return time.Time{}, fmt.Errorf("%w: name %q", ErrInvalidArchive, name)
	}
	// The regexp fixes the shape: YYYYMMDD 'T' [0-9]{9} 'Z', so the slice
	// below is always 15 + 3 characters and needs no length check.
	raw := strings.TrimSuffix(strings.TrimSuffix(strings.TrimPrefix(name, FormatName+"-"), ".tar.gz"), "Z")
	at, err := time.ParseInLocation(archiveTimeLayout, raw[:15], time.UTC)
	if err != nil {
		return time.Time{}, fmt.Errorf("%w: name %q", ErrInvalidArchive, name)
	}
	ms := int(raw[15]-'0')*100 + int(raw[16]-'0')*10 + int(raw[17]-'0')
	return at.Add(time.Duration(ms) * time.Millisecond), nil
}

// ValidName reports whether name is a canonical archive name.
func ValidName(name string) bool {
	_, err := ParseArchiveName(name)
	return err == nil
}

// ParseMode validates a restore mode; the empty string is auto.
func ParseMode(raw string) (Mode, error) {
	switch Mode(strings.TrimSpace(raw)) {
	case "", ModeAuto:
		return ModeAuto, nil
	case ModeExact:
		return ModeExact, nil
	case ModeMerge:
		return ModeMerge, nil
	default:
		return "", fmt.Errorf("%w: mode %q", ErrInvalidArchive, raw)
	}
}

// ParseConflict validates a merge conflict policy; the empty string is archive.
func ParseConflict(raw string) (Conflict, error) {
	switch Conflict(strings.TrimSpace(raw)) {
	case "", ConflictArchive:
		return ConflictArchive, nil
	case ConflictSkip:
		return ConflictSkip, nil
	case ConflictFail:
		return ConflictFail, nil
	default:
		return "", fmt.Errorf("%w: conflict %q", ErrInvalidArchive, raw)
	}
}

func (o RestoreOptions) normalised() RestoreOptions {
	if o.Mode == "" {
		o.Mode = ModeAuto
	}
	if o.Conflict == "" {
		o.Conflict = ConflictArchive
	}
	return o
}

// Validate rejects an unknown mode or conflict policy.
func (o RestoreOptions) Validate() error {
	o = o.normalised()
	if o.Mode != ModeAuto && o.Mode != ModeExact && o.Mode != ModeMerge {
		return fmt.Errorf("%w: mode %q", ErrInvalidArchive, o.Mode)
	}
	if o.Conflict != ConflictArchive && o.Conflict != ConflictSkip && o.Conflict != ConflictFail {
		return fmt.Errorf("%w: conflict %q", ErrInvalidArchive, o.Conflict)
	}
	return nil
}

func validateManifest(m Manifest) error {
	if m.Format != FormatName {
		return fmt.Errorf("%w: format %q", ErrInvalidArchive, m.Format)
	}
	if m.FormatVersion != FormatVersion {
		return fmt.Errorf("%w: format version %d", ErrInvalidArchive, m.FormatVersion)
	}
	if m.CreatedAt.IsZero() {
		return fmt.Errorf("%w: missing created_at", ErrInvalidArchive)
	}
	if m.Counts.Concepts < 0 || m.Counts.ACL < 0 || m.Counts.Fingerprints < 0 ||
		m.Counts.Cursors < 0 || m.Counts.Bodies < 0 {
		return fmt.Errorf("%w: negative counts", ErrInvalidArchive)
	}
	if len(m.Members) != 2 {
		return fmt.Errorf("%w: expected 2 members, got %d", ErrInvalidArchive, len(m.Members))
	}
	seen := map[string]bool{}
	for _, mem := range m.Members {
		if mem.Name != memberMetadata && mem.Name != memberBundle {
			return fmt.Errorf("%w: member %q", ErrInvalidArchive, mem.Name)
		}
		if seen[mem.Name] {
			return fmt.Errorf("%w: duplicate member %q", ErrInvalidArchive, mem.Name)
		}
		seen[mem.Name] = true
		if mem.Size < 0 {
			return fmt.Errorf("%w: negative size for %q", ErrInvalidArchive, mem.Name)
		}
		if len(mem.SHA256) != 64 {
			return fmt.Errorf("%w: bad digest for %q", ErrInvalidArchive, mem.Name)
		}
	}
	return nil
}

// validateState keeps a hand-edited archive from writing rows that the store
// could never read back. meta layers its own primary-key guard on top.
func validateState(state *meta.BackupState) error {
	if state.FormatVersion == 0 {
		state.FormatVersion = meta.BackupStateVersion
	}
	if state.FormatVersion != meta.BackupStateVersion {
		return fmt.Errorf("%w: metadata version %d", ErrInvalidArchive, state.FormatVersion)
	}
	for _, c := range state.Concepts {
		if _, err := okf.ValidateConceptID(c.ConceptID); err != nil {
			return fmt.Errorf("%w: concept %q", ErrInvalidArchive, c.ConceptID)
		}
		if len(c.ContentHash) > 64 || len(c.CommitSHA) > 64 || len(c.Owner) > 128 {
			return fmt.Errorf("%w: concept %q is too long", ErrInvalidArchive, c.ConceptID)
		}
		switch c.Visibility {
		case "private", "team", "public":
		default:
			return fmt.Errorf("%w: concept %q visibility %q", ErrInvalidArchive, c.ConceptID, c.Visibility)
		}
		if c.Status == "" {
			return fmt.Errorf("%w: concept %q has no status", ErrInvalidArchive, c.ConceptID)
		}
	}
	for _, a := range state.ACL {
		if a.Subject == "" || len(a.Subject) > 128 || len(a.ConceptID) > 512 {
			return fmt.Errorf("%w: acl entry", ErrInvalidArchive)
		}
		if _, err := okf.ValidateConceptID(a.ConceptID); err != nil {
			return fmt.Errorf("%w: acl concept %q", ErrInvalidArchive, a.ConceptID)
		}
	}
	for _, f := range state.Fingerprints {
		if f.Adapter == "" || len(f.Adapter) > 64 || len(f.Fingerprint) > 256 {
			return fmt.Errorf("%w: fingerprint entry", ErrInvalidArchive)
		}
	}
	for _, c := range state.Cursors {
		if c.Job == "" || len(c.Job) > 128 || len(c.LastConceptID) > 512 {
			return fmt.Errorf("%w: cursor entry", ErrInvalidArchive)
		}
	}
	return nil
}
