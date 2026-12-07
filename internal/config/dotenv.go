package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

const (
	// EnvFileDefault is the .env path used when neither --env nor
	// AGENTMEM_ENV_FILE is supplied. Docker Compose reads the same file.
	EnvFileDefault = ".env"
	// EnvFileVar points at an alternate .env file.
	EnvFileVar = "AGENTMEM_ENV_FILE"
	// AdaptersVar carries the adapter list as a JSON array.
	AdaptersVar = "AGENTMEM_ADAPTERS"
	// exampleEnvFile is the canonical template loaded by `make validate` and
	// the config test. It documents values; it is not a runnable .env.
	exampleEnvFile = ".env.example"
	// exampleTokenDigest is the placeholder written in .env.example. It is
	// accepted only while validating that template, never as a credential.
	exampleTokenDigest = "<64 hex sha256>"
	authTokensVar      = "AGENTMEM_AUTH_TOKENS"
	authEnabledVar     = "AGENTMEM_AUTH_ENABLED"
)

type envSetter func(*Config, string) error

func strSetter(pick func(*Config) *string) envSetter {
	return func(c *Config, v string) error { *pick(c) = v; return nil }
}

func intSetter(pick func(*Config) *int) envSetter {
	return func(c *Config, v string) error {
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("expected an integer: %w", err)
		}
		*pick(c) = n
		return nil
	}
}

func boolSetter(pick func(*Config) *bool) envSetter {
	return func(c *Config, v string) error {
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			return fmt.Errorf("expected a boolean: %w", err)
		}
		*pick(c) = b
		return nil
	}
}

func floatSetter(pick func(*Config) *float64) envSetter {
	return func(c *Config, v string) error {
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			return fmt.Errorf("expected a number: %w", err)
		}
		*pick(c) = f
		return nil
	}
}

func adaptersSetter(c *Config, v string) error {
	dec := json.NewDecoder(strings.NewReader(v))
	dec.DisallowUnknownFields()
	var list []AdapterConfig
	if err := dec.Decode(&list); err != nil {
		return fmt.Errorf("expected a JSON array of adapters: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing data after the adapters array")
	}
	c.Adapters = list
	return nil
}

// computeSidecarsSetter decodes the outbound executor list with the same strict
// JSON discipline as adaptersSetter. An empty value means "no sidecars", so an
// unconfigured deployment keeps the fail-closed Unsupported behaviour.
func computeSidecarsSetter(c *Config, v string) error {
	if strings.TrimSpace(v) == "" {
		c.Compute.Sidecars = nil
		return nil
	}
	dec := json.NewDecoder(strings.NewReader(v))
	dec.DisallowUnknownFields()
	var list []ComputeSidecarConfig
	if err := dec.Decode(&list); err != nil {
		return fmt.Errorf("expected a JSON array of compute sidecars: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return errors.New("unexpected trailing data after the compute sidecars array")
	}
	c.Compute.Sidecars = list
	return nil
}

// tokensSetter uses the same strict JSON discipline as adaptersSetter: unknown
// fields and trailing data are hard errors, and an empty value means "no
// tokens" so an operator can disable authentication explicitly.
func tokensSetter(c *Config, v string) error {
	if strings.TrimSpace(v) == "" {
		c.Auth.Tokens = nil
		return nil
	}
	list, err := decodeTokens(v)
	if err != nil {
		return err
	}
	c.Auth.Tokens = list
	return nil
}

// decodeTokens is shared by runtime loading and template normalisation so both
// paths reject unknown fields and trailing data before validation.
func decodeTokens(v string) ([]AuthTokenSpec, error) {
	dec := json.NewDecoder(strings.NewReader(v))
	dec.DisallowUnknownFields()
	var list []AuthTokenSpec
	if err := dec.Decode(&list); err != nil {
		return nil, fmt.Errorf("expected a JSON array of auth tokens: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return nil, errors.New("unexpected trailing data after the tokens array")
	}
	return list, nil
}

// isExampleEnvPath recognises the canonical template name. File values from
// that template may carry documented placeholders; process env overrides never
// get this treatment.
func isExampleEnvPath(path string) bool {
	return filepath.Base(path) == exampleEnvFile
}

// exampleSafeFileValues strips the documented token placeholder from the
// canonical template before validation. The template is a schema sample, not a
// credential set: a placeholder digest would otherwise become a publicly known
// bearer token. A real .env copied from the template stays fail-closed and must
// be edited before the service can start.
func exampleSafeFileValues(path string, values map[string]string) error {
	raw, ok := values[authTokensVar]
	if !ok || strings.TrimSpace(raw) == "" {
		return nil
	}
	tokens, err := decodeTokens(raw)
	if err != nil {
		return fmt.Errorf("config: %s: %s: %w", path, authTokensVar, err)
	}
	kept := make([]AuthTokenSpec, 0, len(tokens))
	for _, token := range tokens {
		if strings.TrimSpace(token.TokenSHA256) != exampleTokenDigest {
			kept = append(kept, token)
		}
	}
	if len(kept) == len(tokens) {
		return nil
	}
	// AuthTokenSpec only holds strings and a string slice, so marshalling the
	// filtered list cannot fail; no defensive branch is needed here.
	encoded, _ := json.Marshal(kept)
	values[authTokensVar] = string(encoded)
	if len(kept) == 0 {
		values[authEnabledVar] = "false"
	}
	return nil
}

func listSetter(pick func(*Config) *[]string) envSetter {
	return func(c *Config, v string) error {
		if strings.TrimSpace(v) == "" {
			*pick(c) = nil
			return nil
		}
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p == "" {
				return errors.New("empty list entry")
			}
			out = append(out, p)
		}
		*pick(c) = out
		return nil
	}
}

// envSpecs is the closed whitelist of AGENTMEM_* keys. An unknown key in a
// .env file is a hard error — the dotenv equivalent of KnownFields(true).
var envSpecs = []struct {
	key string
	set envSetter
}{
	{EnvFileVar, func(*Config, string) error { return nil }}, // selects the file itself
	{"AGENTMEM_ADDR", strSetter(func(c *Config) *string { return &c.Server.Addr })},
	{"AGENTMEM_MODE", strSetter(func(c *Config) *string { return &c.Server.Mode })},
	{"AGENTMEM_CONSOLE_ENABLED", boolSetter(func(c *Config) *bool { return &c.Console.Enabled })},
	{"AGENTMEM_GIT_ROOT", strSetter(func(c *Config) *string { return &c.Git.Root })},
	{"AGENTMEM_GIT_AUTHOR_NAME", strSetter(func(c *Config) *string { return &c.Git.AuthorName })},
	{"AGENTMEM_GIT_AUTHOR_EMAIL", strSetter(func(c *Config) *string { return &c.Git.AuthorEmail })},
	{"AGENTMEM_PG_DSN", strSetter(func(c *Config) *string { return &c.Postgres.DSN })},
	{"AGENTMEM_VECTOR_DSN", strSetter(func(c *Config) *string { return &c.Postgres.VectorDSN })},
	{"AGENTMEM_PG_MAX_OPEN_CONNS", intSetter(func(c *Config) *int { return &c.Postgres.MaxOpenConns })},
	{"AGENTMEM_PG_MAX_IDLE_CONNS", intSetter(func(c *Config) *int { return &c.Postgres.MaxIdleConns })},
	{"AGENTMEM_PG_CONN_MAX_LIFETIME", strSetter(func(c *Config) *string { return &c.Postgres.ConnMaxLifetime })},
	{"AGENTMEM_PG_LOG_LEVEL", strSetter(func(c *Config) *string { return &c.Postgres.LogLevel })},
	{"AGENTMEM_CONFLICT_POLICY", strSetter(func(c *Config) *string { return &c.Router.ConflictPolicy })},
	{"AGENTMEM_SYSTEMONE_ENDPOINT", strSetter(func(c *Config) *string { return &c.Router.SystemOne.Endpoint })},
	{"AGENTMEM_SYSTEMONE_TIMEOUT_MS", intSetter(func(c *Config) *int { return &c.Router.SystemOne.TimeoutMS })},
	{"AGENTMEM_SYSTEMONE_CACHE_CAPACITY", intSetter(func(c *Config) *int { return &c.Router.SystemOne.CacheCapacity })},
	{"AGENTMEM_SYSTEMONE_MAX_CHOICES", intSetter(func(c *Config) *int { return &c.Router.SystemOne.MaxChoices })},
	{"AGENTMEM_SYSTEMONE_MIN_CONFIDENCE", floatSetter(func(c *Config) *float64 { return &c.Router.SystemOne.MinConfidence })},
	{"AGENTMEM_SYSTEMONE_FALLBACK", strSetter(func(c *Config) *string { return &c.Router.SystemOne.Fallback })},
	{"AGENTMEM_COMPUTE_TIMEOUT_MS", intSetter(func(c *Config) *int { return &c.Compute.TimeoutMS })},
	{"AGENTMEM_COMPUTE_MAX_ROWS", intSetter(func(c *Config) *int { return &c.Compute.MaxRows })},
	{"AGENTMEM_COMPUTE_SIDECARS", computeSidecarsSetter},
	{"AGENTMEM_GRAPH_ENABLED", boolSetter(func(c *Config) *bool { return &c.Graph.Enabled })},
	{"AGENTMEM_GRAPH_BACKEND", strSetter(func(c *Config) *string { return &c.Graph.Backend })},
	{"AGENTMEM_GRAPH_REMOTE_URL", strSetter(func(c *Config) *string { return &c.Graph.RemoteURL })},
	{"AGENTMEM_GRAPH_REMOTE_TOKEN_ENV", strSetter(func(c *Config) *string { return &c.Graph.RemoteTokenEnv })},
	{"AGENTMEM_GRAPH_REMOTE_TIMEOUT_MS", intSetter(func(c *Config) *int { return &c.Graph.RemoteTimeoutMS })},
	{"AGENTMEM_GRAPH_MAX_DEPTH", intSetter(func(c *Config) *int { return &c.Graph.MaxDepth })},
	{"AGENTMEM_GRAPH_MAX_NODES", intSetter(func(c *Config) *int { return &c.Graph.MaxNodes })},
	{"AGENTMEM_GRAPH_MAX_EDGES", intSetter(func(c *Config) *int { return &c.Graph.MaxEdges })},
	{"AGENTMEM_GRAPH_COVERAGE_MIN", floatSetter(func(c *Config) *float64 { return &c.Graph.CoverageMin })},
	{"AGENTMEM_GRAPH_RRF_K", intSetter(func(c *Config) *int { return &c.Graph.RRFK })},
	{"AGENTMEM_MCP_WRITE", boolSetter(func(c *Config) *bool { return &c.MCP.Write })},
	{"AGENTMEM_MCP_SESSION_TTL_MS", intSetter(func(c *Config) *int { return &c.MCP.SessionTTLMS })},
	{"AGENTMEM_MCP_MAX_SESSIONS", intSetter(func(c *Config) *int { return &c.MCP.MaxSessions })},
	{"AGENTMEM_BACKUP_ENABLED", boolSetter(func(c *Config) *bool { return &c.Backup.Enabled })},
	{"AGENTMEM_BACKUP_INTERVAL_MS", intSetter(func(c *Config) *int { return &c.Backup.IntervalMS })},
	{"AGENTMEM_BACKUP_DIR", strSetter(func(c *Config) *string { return &c.Backup.Dir })},
	{"AGENTMEM_BACKUP_KEEP", intSetter(func(c *Config) *int { return &c.Backup.Keep })},
	{AdaptersVar, adaptersSetter},
	{"AGENTMEM_ACL_DEFAULT_VISIBILITY", strSetter(func(c *Config) *string { return &c.ACL.DefaultVisibility })},
	{"AGENTMEM_ACL_DEFAULT_OWNER", strSetter(func(c *Config) *string { return &c.ACL.DefaultOwner })},
	{authEnabledVar, boolSetter(func(c *Config) *bool { return &c.Auth.Enabled })},
	{authTokensVar, tokensSetter},
	{"AGENTMEM_ALLOWED_ORIGINS", listSetter(func(c *Config) *[]string { return &c.Auth.AllowedOrigins })},
	{"AGENTMEM_EGRESS_ALLOWED_HOSTS", listSetter(func(c *Config) *[]string { return &c.Egress.AllowedHosts })},
	{"AGENTMEM_RATE_RPS", intSetter(func(c *Config) *int { return &c.RateLimit.RPS })},
	{"AGENTMEM_RATE_BURST", intSetter(func(c *Config) *int { return &c.RateLimit.Burst })},
	// Read directly by the stdio MCP transport (`agentmem mcp`), which resolves
	// it into a bearer token without ever storing it in Config. It is declared
	// so the closed whitelist also covers process-environment keys; a value in
	// a .env file is deliberately ignored (no credentials in files), and Load
	// only records that the file declared it (MCP.TokenInEnvFile) so the CLI can
	// explain the refusal.
	{"AGENTMEM_MCP_TOKEN", func(*Config, string) error { return nil }},
	// Read directly by the optional Postgres integration test; declared so the
	// closed whitelist also covers process-environment keys.
	{"AGENTMEM_TEST_PG_DSN", func(*Config, string) error { return nil }},
}

var envSetterByKey = func() map[string]envSetter {
	m := make(map[string]envSetter, len(envSpecs))
	for _, s := range envSpecs {
		m[s.key] = s.set
	}
	return m
}()

// KnownEnvKeys returns the sorted, closed set of supported AGENTMEM_* keys.
func KnownEnvKeys() []string {
	out := make([]string, 0, len(envSetterByKey))
	for k := range envSetterByKey {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Load reads the .env file, layers process environment variables on top and
// validates. A missing file falls back to Default() so the binary runs out of
// the box in dev mode; malformed content and unknown keys always fail closed.
func Load(path string) (*Config, error) {
	if path == "" {
		path = os.Getenv(EnvFileVar)
	}
	if path == "" {
		path = EnvFileDefault
	}
	// The closed whitelist covers the process environment too: a typo in an
	// injected AGENTMEM_* variable must not be silently ignored.
	if err := rejectUnknownProcessEnvKeys(); err != nil {
		return nil, err
	}
	fileValues, err := readEnvFile(path)
	if err != nil {
		return nil, err
	}
	if err := rejectUnknownEnvKeys(path, fileValues); err != nil {
		return nil, err
	}
	// Only the canonical template may carry documented placeholders. Normalise
	// its file values before process env overrides are layered on top, so an
	// injected AGENTMEM_AUTH_TOKENS is always held to the strict digest rule.
	if isExampleEnvPath(path) {
		if err := exampleSafeFileValues(path, fileValues); err != nil {
			return nil, err
		}
	}
	values := make(map[string]string, len(fileValues)+len(envSetterByKey))
	for k, v := range fileValues {
		values[k] = v
	}
	for _, k := range KnownEnvKeys() {
		if v := os.Getenv(k); v != "" {
			values[k] = v
		}
	}
	cfg := Default()
	// A token in a .env file is deliberately ignored (see the AGENTMEM_MCP_TOKEN
	// entry in envSpecs). Remember that the operator tried, so the stdio
	// transport can say why it refuses to start; the value itself is dropped.
	cfg.MCP.TokenInEnvFile = strings.TrimSpace(fileValues["AGENTMEM_MCP_TOKEN"]) != ""
	keys := make([]string, 0, len(values))
	for k := range values {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		set, ok := envSetterByKey[k]
		if !ok {
			continue // non-AGENTMEM_* keys belong to Docker Compose
		}
		if err := set(cfg, values[k]); err != nil {
			return nil, fmt.Errorf("config: %s: %w", k, err)
		}
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return cfg, nil
}

func rejectUnknownProcessEnvKeys() error {
	var unknown []string
	for _, entry := range os.Environ() {
		key := entry
		if i := strings.IndexByte(entry, '='); i >= 0 {
			key = entry[:i]
		}
		if !strings.HasPrefix(key, EnvPrefix) {
			continue
		}
		if _, ok := envSetterByKey[key]; !ok {
			unknown = append(unknown, key)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("config: unknown process environment keys %s", strings.Join(unknown, ", "))
	}
	return nil
}

func rejectUnknownEnvKeys(path string, values map[string]string) error {
	var unknown []string
	for k := range values {
		if !strings.HasPrefix(k, EnvPrefix) {
			continue // POSTGRES_* and other compose variables are not ours
		}
		if _, ok := envSetterByKey[k]; !ok {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return fmt.Errorf("config: %s: unknown keys %s", path, strings.Join(unknown, ", "))
	}
	return nil
}

func readEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return map[string]string{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: read %s: %w", path, err)
	}
	return parseEnvFile(data, path)
}

// parseEnvFile implements the dotenv subset agentmem needs: KEY=VALUE,
// optional `export`, # comments, single/double quotes and ` #` inline
// comments. Duplicate keys are rejected rather than silently overwritten.
func parseEnvFile(data []byte, path string) (map[string]string, error) {
	out := map[string]string{}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	for i, line := range lines {
		lineNo := i + 1
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if strings.HasPrefix(trimmed, "export ") {
			trimmed = strings.TrimSpace(strings.TrimPrefix(trimmed, "export "))
		}
		eq := strings.IndexByte(trimmed, '=')
		if eq <= 0 {
			return nil, fmt.Errorf("config: %s:%d: expected KEY=VALUE", path, lineNo)
		}
		key := strings.TrimSpace(trimmed[:eq])
		if !validEnvKey(key) {
			return nil, fmt.Errorf("config: %s:%d: invalid key %q", path, lineNo, key)
		}
		if _, exists := out[key]; exists {
			return nil, fmt.Errorf("config: %s:%d: duplicate key %q", path, lineNo, key)
		}
		value, err := parseEnvValue(trimmed[eq+1:])
		if err != nil {
			return nil, fmt.Errorf("config: %s:%d: %w", path, lineNo, err)
		}
		out[key] = value
	}
	return out, nil
}

func validEnvKey(key string) bool {
	if key == "" {
		return false
	}
	for i, r := range key {
		if r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' {
			continue
		}
		if i > 0 && r >= '0' && r <= '9' {
			continue
		}
		return false
	}
	return true
}

func parseEnvValue(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", nil
	}
	switch s[0] {
	case '\'':
		end := strings.IndexByte(s[1:], '\'')
		if end < 0 {
			return "", errors.New("unterminated single-quoted value")
		}
		tail := strings.TrimSpace(s[2+end:])
		if tail != "" && !strings.HasPrefix(tail, "#") {
			return "", errors.New("unexpected text after quoted value")
		}
		return s[1 : 1+end], nil
	case '"':
		i := 1
		for i < len(s) {
			if s[i] == '\\' {
				i += 2
				continue
			}
			if s[i] == '"' {
				break
			}
			i++
		}
		if i >= len(s) {
			return "", errors.New("unterminated double-quoted value")
		}
		value, err := strconv.Unquote(s[:i+1])
		if err != nil {
			return "", fmt.Errorf("invalid quoted value: %w", err)
		}
		tail := strings.TrimSpace(s[i+1:])
		if tail != "" && !strings.HasPrefix(tail, "#") {
			return "", errors.New("unexpected text after quoted value")
		}
		return value, nil
	default:
		if idx := strings.Index(s, " #"); idx >= 0 {
			s = strings.TrimSpace(s[:idx])
		}
		return s, nil
	}
}
