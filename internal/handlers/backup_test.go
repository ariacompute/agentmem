package handlers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentmem/internal/auth"
	"agentmem/internal/backup"
	"agentmem/internal/meta"
	"agentmem/internal/okf"
	"agentmem/internal/service"
)

func backupServer(t *testing.T) (*httptest.Server, *service.KnowledgeService) {
	t.Helper()
	svc := newTestService(t)
	srv := httptest.NewServer(NewHandler(svc, openOptions()))
	t.Cleanup(srv.Close)
	return srv, svc
}

func doRequest(t *testing.T, method, url string, body io.Reader, headers map[string]string) *http.Response {
	t.Helper()
	req, err := http.NewRequest(method, url, body)
	if err != nil {
		t.Fatal(err)
	}
	for key, value := range headers {
		req.Header.Set(key, value)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

func decodeBody[T any](t *testing.T, resp *http.Response) T {
	t.Helper()
	defer resp.Body.Close()
	var out T
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatalf("decode: %v", err)
	}
	return out
}

func jsonBody(t *testing.T, v any) io.Reader {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.NewReader(data)
}

func TestBackupHealthRoutes(t *testing.T) {
	srv, _ := backupServer(t)

	resp := doRequest(t, http.MethodGet, srv.URL+"/v1/backup", nil, nil)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d", resp.StatusCode)
	}
	status := decodeBody[struct {
		Status   backup.Status   `json:"status"`
		Archives []backup.Record `json:"archives"`
	}](t, resp)
	if len(status.Archives) != 0 || status.Status.MaxUploadBytes != backup.MaxUploadBytes ||
		status.Status.IntervalMS != 21600000 {
		t.Fatalf("status = %+v", status)
	}

	create := doRequest(t, http.MethodPost, srv.URL+"/v1/backup", nil, nil)
	if create.StatusCode != http.StatusCreated {
		t.Fatalf("create = %d", create.StatusCode)
	}
	rec := decodeBody[backup.Record](t, create)
	if !backup.ValidName(rec.Name) || rec.Counts.Bodies == 0 {
		t.Fatalf("record = %+v", rec)
	}

	listed := doRequest(t, http.MethodGet, srv.URL+"/v1/backup", nil, nil)
	got := decodeBody[struct {
		Archives []backup.Record `json:"archives"`
	}](t, listed)
	if len(got.Archives) != 1 || got.Archives[0].Name != rec.Name {
		t.Fatalf("archives = %+v", got.Archives)
	}
	// The list reads each manifest: counts and git_head must match creation.
	if got.Archives[0].Counts != rec.Counts || got.Archives[0].GitHead != rec.GitHead {
		t.Fatalf("listed record = %+v, created = %+v", got.Archives[0], rec)
	}

	// Download streams the archive with its fixed content type.
	file := doRequest(t, http.MethodGet, srv.URL+"/v1/backup/archive?name="+rec.Name, nil, nil)
	defer file.Body.Close()
	if file.StatusCode != http.StatusOK || file.Header.Get("Content-Type") != "application/gzip" {
		t.Fatalf("download = %d %q", file.StatusCode, file.Header.Get("Content-Type"))
	}
	head := make([]byte, 2)
	if _, err := io.ReadFull(file.Body, head); err != nil || head[0] != 0x1f || head[1] != 0x8b {
		t.Fatalf("body is not gzip: %x (%v)", head, err)
	}
}

func TestBackupRouteRejections(t *testing.T) {
	srv, svc := backupServer(t)
	name := "agentmem-backup-20261202T101500000Z.tar.gz"

	cases := []struct {
		name   string
		method string
		url    string
		body   io.Reader
		header map[string]string
		status int
	}{
		{"download missing", http.MethodGet, "/v1/backup/archive?name=" + name, nil, nil, http.StatusNotFound},
		{"download bad name", http.MethodGet, "/v1/backup/archive?name=../x.tar.gz", nil, nil, http.StatusBadRequest},
		{"download no name", http.MethodGet, "/v1/backup/archive", nil, nil, http.StatusBadRequest},
		{"upload wrong type", http.MethodPut, "/v1/backup/archive?name=" + name,
			strings.NewReader("x"), map[string]string{"Content-Type": "application/json"}, http.StatusUnsupportedMediaType},
		{"upload bad name", http.MethodPut, "/v1/backup/archive?name=../x.tar.gz",
			strings.NewReader("x"), map[string]string{"Content-Type": "application/gzip"}, http.StatusBadRequest},
		{"upload junk", http.MethodPut, "/v1/backup/archive?name=" + name,
			strings.NewReader("junk"), map[string]string{"Content-Type": "application/gzip"}, http.StatusBadRequest},
		{"restore missing name", http.MethodPost, "/v1/backup/restore", jsonBody(t, map[string]any{}), map[string]string{"Content-Type": "application/json"}, http.StatusBadRequest},
		{"restore bad json", http.MethodPost, "/v1/backup/restore", strings.NewReader("{"), map[string]string{"Content-Type": "application/json"}, http.StatusBadRequest},
		{"restore bad mode", http.MethodPost, "/v1/backup/restore", jsonBody(t, map[string]any{"name": name, "mode": "bogus"}), map[string]string{"Content-Type": "application/json"}, http.StatusBadRequest},
		{"restore bad conflict", http.MethodPost, "/v1/backup/restore", jsonBody(t, map[string]any{"name": name, "conflict": "bogus"}), map[string]string{"Content-Type": "application/json"}, http.StatusBadRequest},
		{"restore missing archive", http.MethodPost, "/v1/backup/restore", jsonBody(t, map[string]any{"name": name}), map[string]string{"Content-Type": "application/json"}, http.StatusNotFound},
		{"backup method", http.MethodPatch, "/v1/backup", nil, nil, http.StatusMethodNotAllowed},
		{"archive method", http.MethodPatch, "/v1/backup/archive", nil, nil, http.StatusMethodNotAllowed},
		{"restore method", http.MethodGet, "/v1/backup/restore", nil, nil, http.StatusMethodNotAllowed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			resp := doRequest(t, tc.method, srv.URL+tc.url, tc.body, tc.header)
			defer resp.Body.Close()
			if resp.StatusCode != tc.status {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.status)
			}
		})
	}

	// A path is never a canonical name, and the refusal precedes any filesystem
	// access: an existing file and a missing one answer identically, so the
	// endpoint is not an existence oracle.
	someFile := filepath.Join(t.TempDir(), "present.tar.gz")
	if err := os.WriteFile(someFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, source := range []string{someFile, filepath.Join(t.TempDir(), name)} {
		resp := doRequest(t, http.MethodPost, srv.URL+"/v1/backup/restore",
			jsonBody(t, map[string]any{"name": source}),
			map[string]string{"Content-Type": "application/json"})
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("restore %q = %d", source, resp.StatusCode)
		}
		body := decodeBody[map[string]string](t, resp)
		if body["error"] != "name must be a canonical archive name" {
			t.Fatalf("restore %q error = %q", source, body["error"])
		}
	}

	// Restore needs a real archive for the non-empty/conflict branches.
	rec := doRequest(t, http.MethodPost, srv.URL+"/v1/backup", nil, nil)
	created := decodeBody[backup.Record](t, rec)

	resp := doRequest(t, http.MethodPost, srv.URL+"/v1/backup/restore",
		jsonBody(t, map[string]any{"name": created.Name, "mode": "exact"}),
		map[string]string{"Content-Type": "application/json"})
	if resp.StatusCode != http.StatusBadRequest {
		t.Fatalf("exact on a non-empty bundle = %d", resp.StatusCode)
	}
	resp.Body.Close()

	dry := doRequest(t, http.MethodPost, srv.URL+"/v1/backup/restore",
		jsonBody(t, map[string]any{"name": created.Name, "dry_run": true}),
		map[string]string{"Content-Type": "application/json"})
	if dry.StatusCode != http.StatusOK {
		t.Fatalf("dry run = %d", dry.StatusCode)
	}
	report := decodeBody[backup.RestoreReport](t, dry)
	if !report.DryRun || report.Mode != backup.ModeMerge {
		t.Fatalf("report = %+v", report)
	}

	// Change a body so the merge hits a real conflict, then choose "fail".
	if _, err := svc.Store.Put(context.Background(), "computations/revenue", &okf.Document{
		Type: "Attested Computation", Body: "# changed\n",
	}); err != nil {
		t.Fatal(err)
	}
	conflict := doRequest(t, http.MethodPost, srv.URL+"/v1/backup/restore",
		jsonBody(t, map[string]any{"name": created.Name, "mode": "merge", "conflict": "fail"}),
		map[string]string{"Content-Type": "application/json"})
	if conflict.StatusCode != http.StatusBadRequest {
		t.Fatalf("conflict = %d", conflict.StatusCode)
	}
	conflict.Body.Close()
}

func TestBackupUpload(t *testing.T) {
	srv, _ := backupServer(t)
	created := decodeBody[backup.Record](t, doRequest(t, http.MethodPost, srv.URL+"/v1/backup", nil, nil))
	file := doRequest(t, http.MethodGet, srv.URL+"/v1/backup/archive?name="+created.Name, nil, nil)
	raw, err := io.ReadAll(file.Body)
	file.Body.Close()
	if err != nil {
		t.Fatal(err)
	}

	name := "agentmem-backup-20200101T000000000Z.tar.gz"
	upload := func(body []byte) *http.Response {
		return doRequest(t, http.MethodPut, srv.URL+"/v1/backup/archive?name="+name,
			bytes.NewReader(body), map[string]string{"Content-Type": "application/gzip"})
	}
	resp := upload(raw)
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("upload = %d", resp.StatusCode)
	}
	rec := decodeBody[backup.Record](t, resp)
	if rec.Name != name || rec.SizeBytes != int64(len(raw)) {
		t.Fatalf("record = %+v", rec)
	}
	dup := upload(raw)
	if dup.StatusCode != http.StatusConflict {
		t.Fatalf("duplicate = %d", dup.StatusCode)
	}
	dup.Body.Close()

	old := backup.MaxUploadBytes
	backup.MaxUploadBytes = 8
	t.Cleanup(func() { backup.MaxUploadBytes = old })
	other := "agentmem-backup-20200101T000000001Z.tar.gz"
	resp = doRequest(t, http.MethodPut, srv.URL+"/v1/backup/archive?name="+other,
		bytes.NewReader(raw), map[string]string{"Content-Type": "application/gzip"})
	if resp.StatusCode != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized = %d", resp.StatusCode)
	}
	resp.Body.Close()
}

func TestBackupStatusListsAtMostOneHundred(t *testing.T) {
	srv, svc := backupServer(t)
	base := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	if err := os.MkdirAll(svc.Config.Backup.Dir, 0o700); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < backupArchiveLimit+1; i++ {
		name := backup.ArchiveName(base.Add(time.Duration(i) * time.Millisecond))
		if err := os.WriteFile(filepath.Join(svc.Config.Backup.Dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	resp := doRequest(t, http.MethodGet, srv.URL+"/v1/backup", nil, nil)
	got := decodeBody[struct {
		Archives []backup.Record `json:"archives"`
	}](t, resp)
	if len(got.Archives) != backupArchiveLimit {
		t.Fatalf("archives = %d", len(got.Archives))
	}
}

func TestBackupServerError(t *testing.T) {
	svc := newTestService(t)
	file := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	svc.Config.Backup.Dir = file
	srv := httptest.NewServer(NewHandler(svc, openOptions()))
	defer srv.Close()
	resp := doRequest(t, http.MethodGet, srv.URL+"/v1/backup", nil, nil)
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("status = %d", resp.StatusCode)
	}
}

// plainMeta hides the BackupStore methods without losing MetaStore.
type plainMeta struct{ meta.MetaStore }

func TestBackupUnavailableIsRejected(t *testing.T) {
	svc := newTestService(t)
	svc.Store.Meta = plainMeta{MetaStore: svc.Store.Meta}
	srv := httptest.NewServer(NewHandler(svc, openOptions()))
	defer srv.Close()

	name := "agentmem-backup-20261202T101500000Z.tar.gz"
	cases := []struct {
		method string
		url    string
		body   io.Reader
		header map[string]string
	}{
		{http.MethodGet, "/v1/backup", nil, nil},
		{http.MethodPost, "/v1/backup", nil, nil},
		{http.MethodGet, "/v1/backup/archive?name=" + name, nil, nil},
		{http.MethodPut, "/v1/backup/archive?name=" + name, strings.NewReader("x"), map[string]string{"Content-Type": "application/gzip"}},
		{http.MethodPost, "/v1/backup/restore", jsonBody(t, map[string]any{"name": name}), map[string]string{"Content-Type": "application/json"}},
	}
	for _, tc := range cases {
		resp := doRequest(t, tc.method, srv.URL+tc.url, tc.body, tc.header)
		if resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%s %s = %d", tc.method, tc.url, resp.StatusCode)
		}
		resp.Body.Close()
	}
}

func TestBackupFailureMapping(t *testing.T) {
	cases := map[string]struct {
		err    error
		status int
		body   string
	}{
		"busy":        {backup.ErrBusy, http.StatusConflict, ""},
		"exists":      {backup.ErrArchiveExists, http.StatusConflict, ""},
		"exhausted":   {fmt.Errorf("%w: 1000 milliseconds occupied", backup.ErrNameExhausted), http.StatusInternalServerError, "no free archive name in the backup directory"},
		"too large":   {backup.ErrTooLarge, http.StatusRequestEntityTooLarge, ""},
		"max bytes":   {&http.MaxBytesError{Limit: 1}, http.StatusRequestEntityTooLarge, ""},
		"invalid":     {backup.ErrInvalidArchive, http.StatusBadRequest, ""},
		"not empty":   {backup.ErrTargetNotEmpty, http.StatusBadRequest, ""},
		"conflict":    {backup.ErrConflict, http.StatusBadRequest, ""},
		"unavailable": {service.ErrBackupUnavailable, http.StatusBadRequest, ""},
		"missing":     {os.ErrNotExist, http.StatusNotFound, ""},
		"internal":    {errors.New("boom"), http.StatusInternalServerError, "internal error"},
	}
	for name, tc := range cases {
		rec := httptest.NewRecorder()
		backupFailure(rec, "test", tc.err)
		if rec.Code != tc.status {
			t.Fatalf("%s = %d, want %d", name, rec.Code, tc.status)
		}
		if tc.body == "" {
			continue
		}
		// A 500 still has to be actionable: the body names the cause and never
		// carries a path, a timestamp or the wrapped store text.
		body := rec.Body.String()
		if !strings.Contains(body, tc.body) {
			t.Fatalf("%s body = %q, want %q", name, body, tc.body)
		}
		if strings.Contains(body, "/") || strings.Contains(body, "milliseconds") {
			t.Fatalf("%s body leaks diagnostics: %q", name, body)
		}
	}
}

func TestBackupRoutesEnforceScopes(t *testing.T) {
	svc := newTestService(t)
	readToken := "backup-read"
	authenticator := mustAuth(t, []auth.TokenSpec{{
		TokenSHA256: auth.Digest(readToken), Subject: "reader",
		Scopes: []auth.Permission{auth.PermHealthRead, auth.PermAuditRead},
	}}, true)
	srv := httptest.NewServer(NewHandler(svc, Options{
		Auth: authenticator, LocalSubject: "system", RateRPS: 100000, RateBurst: 100000,
	}))
	defer srv.Close()

	name := "agentmem-backup-20261202T101500000Z.tar.gz"
	// Missing credentials: 401 before any permission check.
	for _, tc := range []struct{ method, url string }{
		{http.MethodGet, "/v1/backup"},
		{http.MethodGet, "/v1/backup/archive?name=" + name},
		{http.MethodPost, "/v1/backup/restore"},
	} {
		resp := doRequest(t, tc.method, srv.URL+tc.url, nil, nil)
		if resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("%s %s = %d", tc.method, tc.url, resp.StatusCode)
		}
		resp.Body.Close()
	}

	// The audit scope reads status but cannot create, upload or restore.
	resp := doRequest(t, http.MethodGet, srv.URL+"/v1/backup", nil,
		map[string]string{"Authorization": "Bearer " + readToken})
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("read status = %d", resp.StatusCode)
	}
	resp.Body.Close()

	for _, tc := range []struct {
		name   string
		method string
		url    string
		body   io.Reader
		header map[string]string
	}{
		{"create", http.MethodPost, "/v1/backup", nil, nil},
		{"upload", http.MethodPut, "/v1/backup/archive?name=" + name, strings.NewReader("x"), map[string]string{"Content-Type": "application/gzip"}},
		{"restore", http.MethodPost, "/v1/backup/restore", jsonBody(t, map[string]any{"name": name}), map[string]string{"Content-Type": "application/json"}},
	} {
		header := map[string]string{"Authorization": "Bearer " + readToken}
		for key, value := range tc.header {
			header[key] = value
		}
		resp := doRequest(t, tc.method, srv.URL+tc.url, tc.body, header)
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%s = %d", tc.name, resp.StatusCode)
		}
		resp.Body.Close()
	}
}
