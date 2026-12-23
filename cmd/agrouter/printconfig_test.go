package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/svtlv/agrouter/pkg/classifier"
	"github.com/svtlv/agrouter/pkg/config"
	"github.com/svtlv/agrouter/pkg/config/defaults"
)

//nolint:gosec // synthetic test values
const (
	secretKey = "sk-print-config-secret"
	secretURL = "https://secret.example.test/route"
)

// printed runs --print-config (plus extra options) and decodes the one JSON object on stdout.
func printed(t *testing.T, e *env, extra ...string) (map[string]any, result) {
	t.Helper()
	r := e.runWithRunner(append([]string{"--print-config"}, extra...), nil, noChild(t))
	require.Equal(t, exitOK, r.code, r.stderr)
	assert.Empty(t, r.stderr)
	assert.Empty(t, e.jev.requests(), "no classifier request")
	var out map[string]any
	require.NoError(t, json.Unmarshal([]byte(r.stdout), &out), r.stdout)
	return out, r
}

// objects converts a decoded JSON array of objects.
func objects(t *testing.T, v any) []map[string]any {
	t.Helper()
	list, ok := v.([]any)
	require.True(t, ok, "%v is not an array", v)
	out := make([]map[string]any, 0, len(list))
	for _, item := range list {
		m, ok := item.(map[string]any)
		require.True(t, ok, "%v is not an object", item)
		out = append(out, m)
	}
	return out
}

// keysAt collects every object key at any depth.
func keysAt(v any, into map[string]bool) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			into[k] = true
			keysAt(child, into)
		}
	case []any:
		for _, child := range x {
			keysAt(child, into)
		}
	}
}

func TestPrintConfig_Catalog(t *testing.T) {
	e := newSyntheticEnv(t)
	out, _ := printed(t, e)

	assert.Equal(t, []string{"alpha", "beta"}, cliNames(t, out)[:2])
	clis := objects(t, out["clis"])
	assert.Equal(t, true, clis[0]["enabled"])
	assert.Equal(t, []any{
		map[string]any{"name": "fast-1", "aliases": []any{}, "efforts": []any{"low", "high"}},
		map[string]any{"name": "deep-1", "aliases": []any{"strong"}, "efforts": []any{"low", "high"}},
	}, clis[0]["models"])
	assert.Equal(t, []any{
		map[string]any{"name": "other-1", "aliases": []any{}, "efforts": []any{"low", "high"}},
	}, clis[1]["models"])
}

func cliNames(t *testing.T, out map[string]any) []string {
	t.Helper()
	clis := objects(t, out["clis"])
	names := make([]string, 0, len(clis))
	for _, c := range clis {
		names = append(names, c["name"].(string))
	}
	return names
}

func TestPrintConfig_TopLevelFields(t *testing.T) {
	e := newSyntheticEnv(t)
	out, _ := printed(t, e)

	cfg, err := config.Load(config.Sources{Embedded: defaults.Config})
	require.NoError(t, err)
	assert.Equal(t, cfg.Agrouter.ClassifierProvider, out["classifier_provider"])
	assert.Equal(t, cfg.Agrouter.Timeout.String(), out["timeout"])
	assert.Equal(t, cfg.Agrouter.RoutingPolicy, out["routing_policy"])
	assert.Equal(t, cfg.Agrouter.ComplexityPolicy, out["complexity_policy"])
	assert.Equal(t, cfg.Agrouter.LogDir, out["log_dir"])
	cl, ok := out["classifier"].(map[string]any)
	require.True(t, ok)
	assert.Equal(t, cfg.Classifier.Model, cl["model"])
	assert.EqualValues(t, cfg.Classifier.RequestTokens, cl["request_tokens"])
	assert.InDelta(t, cfg.Classifier.BytesPerToken, cl["bytes_per_token"], 0.0001)
	if classifier.SupportsLongContext(cfg.Classifier.Provider) {
		assert.Contains(t, cl, "long_context")
	} else {
		assert.NotContains(t, cl, "long_context")
	}
	assert.ElementsMatch(t, []string{"classifier_provider", "timeout", "routing_policy", "complexity_policy",
		"log_dir", "classifier", "api_key_set", "clis", "config_files"}, mapKeys(out))
}

func mapKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	return keys
}

func TestPrintConfig_LongContextOnlyWhereSupported(t *testing.T) {
	e := newSyntheticEnv(t)
	e.globalConfig(syntheticCLIs(t) + "[agrouter]\nclassifier_provider = openai\n")
	out, _ := printed(t, e)

	assert.Equal(t, "openai", out["classifier_provider"])
	cl, ok := out["classifier"].(map[string]any)
	require.True(t, ok)
	assert.NotContains(t, cl, "long_context")
}

func TestPrintConfig_ListOrder(t *testing.T) {
	e := newEnv(t)
	e.globalConfig(syntheticCLIs(t) + "[cli.gone]\nenabled = false\n[cli.also-gone]\nenabled = false\n")
	out, _ := printed(t, e)

	cfg, err := config.Load(config.Sources{Embedded: defaults.Config,
		GlobalPath: filepath.Join(e.configDir, "config")})
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cfg.DisabledCLIs), 2)
	assert.Equal(t, append([]string{"alpha", "beta"}, cfg.DisabledCLIs...), cliNames(t, out))
	assert.Equal(t, []string{"gone", "also-gone"}, cfg.DisabledCLIs[len(cfg.DisabledCLIs)-2:])

	for _, c := range objects(t, out["clis"]) {
		if name := c["name"].(string); name == "alpha" || name == "beta" {
			assert.Equal(t, true, c["enabled"], name)
			continue
		}
		assert.Equal(t, false, c["enabled"], c["name"])
		assert.Equal(t, []any{}, c["models"], "a disabled CLI has an empty models array")
	}
}

func TestPrintConfig_APIKeySet(t *testing.T) {
	tests := []struct {
		name   string
		config string
		env    string
		flag   []string
		want   bool
	}{
		{name: "no key", want: false},
		{name: "key in config", config: "[classifier.typesafe]\napi_key = " + secretKey + "\n", want: true},
		{name: "key in env", env: secretKey, want: true},
		{name: "key from the flag", flag: []string{"--api-key", secretKey}, want: true},
		{name: "empty flag clears a config key", config: "[classifier.typesafe]\napi_key = " + secretKey + "\n",
			flag: []string{"--api-key="}, want: false},
		{name: "empty flag clears the env key", env: secretKey, flag: []string{"--api-key="}, want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newEnv(t)
			t.Setenv(config.EnvAPIKey, tc.env)
			e.globalConfig(syntheticCLIs(t) + tc.config)
			out, r := printed(t, e, tc.flag...)
			assert.Equal(t, tc.want, out["api_key_set"])
			assert.NotContains(t, r.stdout, secretKey)
		})
	}
}

func TestPrintConfig_NeverPrintsKeyOrURL(t *testing.T) {
	e := newEnv(t)
	t.Setenv(config.EnvAPIKey, secretKey)
	e.globalConfig(syntheticCLIs(t) + "[classifier.typesafe]\napi_key = " + secretKey + "\nurl = " + secretURL + "\n")
	out, r := printed(t, e, "--api-key", secretKey)

	assert.NotContains(t, r.stdout, secretKey)
	assert.NotContains(t, r.stdout, secretURL)
	assert.NotContains(t, r.stdout, "secret.example")
	keys := map[string]bool{}
	keysAt(out, keys)
	assert.False(t, keys["url"], "no url key at any depth")
	assert.False(t, keys["api_key"], "no api_key key at any depth")
	assert.Equal(t, true, out["api_key_set"])
}

func TestPrintConfig_ConfigFiles(t *testing.T) {
	t.Run("neither file exists", func(t *testing.T) {
		e := newSyntheticEnv(t)
		require.NoError(t, os.Remove(filepath.Join(e.configDir, "config")))
		out, _ := printed(t, e)
		assert.Equal(t, []map[string]any{
			{"layer": config.LayerGlobal, "path": filepath.Join(e.configDir, "config"), "found": false},
			{"layer": config.LayerLocal, "path": filepath.Join(e.workDir, ".agrouter", "config"), "found": false},
		}, objects(t, out["config_files"]))
	})
	t.Run("both files exist", func(t *testing.T) {
		e := newSyntheticEnv(t)
		localDir := filepath.Join(e.workDir, ".agrouter")
		require.NoError(t, os.MkdirAll(localDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(localDir, "config"), []byte("[agrouter]\nlog_dir = custom-logs\n"), 0o600))
		out, _ := printed(t, e)
		assert.Equal(t, []map[string]any{
			{"layer": config.LayerGlobal, "path": filepath.Join(e.configDir, "config"), "found": true},
			{"layer": config.LayerLocal, "path": filepath.Join(localDir, "config"), "found": true},
		}, objects(t, out["config_files"]))
		assert.Equal(t, "custom-logs", out["log_dir"], "the local layer is merged")
	})
	t.Run("only the local file exists", func(t *testing.T) {
		e := newEnv(t)
		localDir := filepath.Join(e.workDir, ".agrouter")
		require.NoError(t, os.MkdirAll(localDir, 0o750))
		require.NoError(t, os.WriteFile(filepath.Join(localDir, "config"), []byte("[agrouter]\nlog_dir = custom-logs\n"), 0o600))
		out, _ := printed(t, e)
		files := objects(t, out["config_files"])
		assert.Equal(t, false, files[0]["found"])
		assert.Equal(t, true, files[1]["found"])
	})
}

func TestPrintConfig_ReadOnly(t *testing.T) {
	e := newEnv(t)
	printed(t, e)

	entries, err := os.ReadDir(e.configDir)
	require.NoError(t, err)
	assert.Empty(t, entries, "the global config folder stays empty")
	assert.NoDirExists(t, filepath.Join(e.workDir, ".agrouter"), "no log or local folder is created")
}

func TestPrintConfig_ConfigError(t *testing.T) {
	e := newEnv(t)
	e.globalConfig("[agrouter]\nno_such_key = 1\n")
	var stdout, stderr bytes.Buffer
	code := e.app(nil, &stdout, &stderr, noChild(t)).run([]string{"--print-config"})

	assert.Equal(t, exitUsage, code)
	assert.Empty(t, stdout.String())
	assert.True(t, strings.HasPrefix(stderr.String(), "agrouter: config: "), stderr.String())
	assert.Empty(t, e.jev.requests())
}

func TestPrintConfig_ConflictsGiveUsageError(t *testing.T) {
	tests := []struct {
		name string
		argv []string
	}{
		{"prompt", []string{"--print-config", "do it"}},
		{"exec", []string{"exec", "--print-config"}},
		{"separator", []string{"--print-config", "--", "x"}},
		{"-p", []string{"--print-config", "-p", "x"}},
		{"--doc", []string{"--print-config", "--doc", "f"}},
		{"--cli", []string{"--print-config", "--cli", "alpha"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			e := newSyntheticEnv(t)
			r := e.runWithRunner(tc.argv, nil, noChild(t))
			assert.Equal(t, exitUsage, r.code)
			assert.Empty(t, r.stdout)
			assert.Contains(t, r.stderr, "--print-config")
			assert.Empty(t, e.jev.requests())
		})
	}
}
