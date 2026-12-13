package handlers

import (
	"errors"
	"log/slog"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"agentmem/internal/backup"
	"agentmem/internal/service"
)

// restoreRequest is the restore form. An empty mode/conflict means auto/archive.
type restoreRequest struct {
	Name     string `json:"name"`
	Mode     string `json:"mode"`
	Conflict string `json:"conflict"`
	DryRun   bool   `json:"dry_run"`
	Force    bool   `json:"force"`
}

const backupArchiveLimit = 100

// backupFailure maps the backup package's stable errors onto the fixed status
// codes. The response body never echoes paths, archive contents or DB details.
func backupFailure(w http.ResponseWriter, class string, err error) {
	var maxBytes *http.MaxBytesError
	switch {
	case errors.As(err, &maxBytes), errors.Is(err, backup.ErrTooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "archive exceeds the upload or extraction limit")
	case errors.Is(err, backup.ErrBusy), errors.Is(err, backup.ErrArchiveExists):
		writeError(w, http.StatusConflict, "backup is busy or the archive already exists")
	case errors.Is(err, backup.ErrInvalidArchive), errors.Is(err, backup.ErrTargetNotEmpty),
		errors.Is(err, backup.ErrConflict), errors.Is(err, service.ErrBackupUnavailable):
		writeError(w, http.StatusBadRequest, "backup request rejected")
	case errors.Is(err, os.ErrNotExist):
		writeError(w, http.StatusNotFound, "archive not found")
	case errors.Is(err, backup.ErrNameExhausted):
		// A bounded name search ran out: the directory or the clock is not what
		// this process expects. The answer stays a fixed string (no paths, no
		// timestamps) but names the cause, so an operator does not have to
		// guess from a bare "internal error".
		slog.Warn("request failed", "class", class, "error_type", "backup.ErrNameExhausted")
		writeError(w, http.StatusInternalServerError, "no free archive name in the backup directory")
	default:
		serverError(w, class, err)
	}
}

// clearReadTimeout and clearWriteTimeout disable the server-wide deadlines for
// one request; a multi-gigabyte archive must not be cut at 15s/30s. The
// ResponseController is the supported way to reach them through middleware.
func clearReadTimeout(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetReadDeadline(time.Time{})
}

func clearWriteTimeout(w http.ResponseWriter) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Time{})
}

func handleBackupStatus(w http.ResponseWriter, r *http.Request, svc *service.KnowledgeService) {
	records, err := svc.ListBackups(r.Context())
	if err != nil {
		backupFailure(w, "backup status", err)
		return
	}
	if len(records) > backupArchiveLimit {
		records = records[:backupArchiveLimit]
	}
	writeJSON(w, http.StatusOK, struct {
		Status   backup.Status   `json:"status"`
		Archives []backup.Record `json:"archives"`
	}{Status: svc.BackupStatus(), Archives: records})
}

func handleBackupCreate(w http.ResponseWriter, r *http.Request, svc *service.KnowledgeService) {
	clearWriteTimeout(w)
	rec, err := svc.CreateBackup(r.Context(), backup.CreateOptions{})
	if err != nil {
		backupFailure(w, "backup create", err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func handleBackupDownload(w http.ResponseWriter, r *http.Request, svc *service.KnowledgeService) {
	name, ok := backupArchiveName(w, r)
	if !ok {
		return
	}
	path, err := svc.ArchiveFile(name)
	if err != nil {
		backupFailure(w, "backup download", err)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		backupFailure(w, "backup download", err)
		return
	}
	defer f.Close()
	clearWriteTimeout(w)
	w.Header().Set("Content-Type", "application/gzip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	// ServeContent seeks for the size; the archive name already carries the
	// timestamp, so a Last-Modified header would add nothing.
	http.ServeContent(w, r, name, time.Time{}, f)
}

func handleBackupUpload(w http.ResponseWriter, r *http.Request, svc *service.KnowledgeService) {
	name, ok := backupArchiveName(w, r)
	if !ok {
		return
	}
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/gzip" {
		writeError(w, http.StatusUnsupportedMediaType, "Content-Type must be application/gzip")
		return
	}
	clearReadTimeout(w)
	clearWriteTimeout(w)
	r.Body = http.MaxBytesReader(w, r.Body, backup.MaxUploadBytes)
	rec, err := svc.ImportArchive(r.Context(), name, r.Body)
	if err != nil {
		backupFailure(w, "backup upload", err)
		return
	}
	writeJSON(w, http.StatusCreated, rec)
}

func handleBackupRestore(w http.ResponseWriter, r *http.Request, svc *service.KnowledgeService) {
	var req restoreRequest
	if !decode(w, r, &req) {
		return
	}
	if req.Name == "" {
		writeError(w, http.StatusBadRequest, "name is required")
		return
	}
	// The CLI may restore from an explicit path, but the HTTP surface must not:
	// only a canonical name inside AGENTMEM_BACKUP_DIR is accepted. The check
	// runs before any filesystem access, so a non-canonical name answers the
	// same 400 whether or not the path exists.
	if !canonicalArchiveName(req.Name) {
		writeError(w, http.StatusBadRequest, "name must be a canonical archive name")
		return
	}
	mode, err := backup.ParseMode(req.Mode)
	if err != nil {
		writeError(w, http.StatusBadRequest, "mode must be auto, exact or merge")
		return
	}
	conflict, err := backup.ParseConflict(req.Conflict)
	if err != nil {
		writeError(w, http.StatusBadRequest, "conflict must be archive, skip or fail")
		return
	}
	clearWriteTimeout(w)
	report, err := svc.RestoreBackup(r.Context(), req.Name, backup.RestoreOptions{
		Mode: mode, Conflict: conflict, DryRun: req.DryRun, Force: req.Force,
	})
	if err != nil {
		backupFailure(w, "backup restore", err)
		return
	}
	writeJSON(w, http.StatusOK, report)
}

// canonicalArchiveName reports whether name is a canonical archive name with no
// path component. The canonical form has no separators, and the explicit Base
// check keeps a future format change from silently widening the path surface.
func canonicalArchiveName(name string) bool {
	return backup.ValidName(name) && filepath.Base(name) == name
}

// backupArchiveName validates the query name against the canonical shape.
func backupArchiveName(w http.ResponseWriter, r *http.Request) (string, bool) {
	name := r.URL.Query().Get("name")
	if !canonicalArchiveName(name) {
		writeError(w, http.StatusBadRequest, "name must be a canonical archive name")
		return "", false
	}
	return name, true
}
