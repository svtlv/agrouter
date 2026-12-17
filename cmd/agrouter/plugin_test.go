package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/svtlv/agrouter/pkg/config"
	"github.com/svtlv/agrouter/pkg/config/defaults"
)

// pluginManifest is the part of a plugin manifest both hosts share.
type pluginManifest struct {
	Name        string `json:"name"`
	Version     string `json:"version"`
	Description string `json:"description"`
	Skills      string `json:"skills"`
}

// claudeMarketplace is the Claude Code marketplace file.
type claudeMarketplace struct {
	Name  string `json:"name"`
	Owner struct {
		Name string `json:"name"`
	} `json:"owner"`
	Plugins []struct {
		Name        string `json:"name"`
		Source      string `json:"source"`
		Description string `json:"description"`
	} `json:"plugins"`
}

// codexMarketplace is the Codex marketplace file.
type codexMarketplace struct {
	Name      string `json:"name"`
	Interface struct {
		DisplayName string `json:"displayName"`
	} `json:"interface"`
	Plugins []struct {
		Name   string `json:"name"`
		Source struct {
			Source string `json:"source"`
			Path   string `json:"path"`
		} `json:"source"`
		Policy   map[string]any `json:"policy"`
		Category string         `json:"category"`
	} `json:"plugins"`
}

const (
	claudeManifestPath = "plugin/.claude-plugin/plugin.json"
	codexManifestPath  = "plugin/.codex-plugin/plugin.json"
	claudeMarketPath   = ".claude-plugin/marketplace.json"
	codexMarketPath    = ".agents/plugins/marketplace.json"
)

var (
	keySkPattern     = regexp.MustCompile(`\bsk-[A-Za-z0-9]+`)
	keyAssignPattern = regexp.MustCompile(`(?i)api_key\s*=\s*\S+`)
	tokenRunPattern  = regexp.MustCompile(`[A-Za-z0-9]{32,}`)
	hasLetterPattern = regexp.MustCompile(`[A-Za-z]`)
	hasDigitPattern  = regexp.MustCompile(`\d`)
)

func repoPath(rel string) string {
	return filepath.Join("..", "..", filepath.FromSlash(rel))
}

func readRepoFile(t *testing.T, rel string) []byte {
	t.Helper()
	data, err := os.ReadFile(repoPath(rel))
	require.NoError(t, err, rel)
	return data
}

func readRepoJSON(t *testing.T, rel string, out any) {
	t.Helper()
	require.NoError(t, json.Unmarshal(readRepoFile(t, rel), out), rel)
}

// pluginFiles lists the repository-relative slash paths of every file under plugin/.
func pluginFiles(t *testing.T) []string {
	t.Helper()
	root := repoPath("plugin")
	var files []string
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(repoPath("."), path)
		if err != nil {
			return fmt.Errorf("relative path of %s: %w", path, err)
		}
		files = append(files, filepath.ToSlash(rel))
		return nil
	})
	require.NoError(t, err)
	sort.Strings(files)
	return files
}

// pluginTextFiles are the files the text rules cover: everything under plugin/ and both marketplaces.
func pluginTextFiles(t *testing.T) []string {
	t.Helper()
	files := append(pluginFiles(t), claudeMarketPath, codexMarketPath)
	require.NotEmpty(t, files)
	return files
}

// catalogNamePattern builds a whole-word, case-insensitive matcher for every catalog name in cfg.
func catalogNamePattern(t *testing.T, cfg *config.Config) *regexp.Regexp {
	t.Helper()
	set := map[string]bool{}
	for _, cli := range cfg.CLIs {
		set[cli.Name] = true
	}
	for _, model := range cfg.Models {
		set[model.Section], set[model.Name] = true, true
		for _, alias := range model.Aliases {
			set[alias] = true
		}
		for _, effort := range model.Efforts {
			set[effort] = true
		}
	}
	for _, effort := range cfg.Efforts {
		set[effort.Level] = true
	}
	delete(set, "")
	require.NotEmpty(t, set)
	names := make([]string, 0, len(set))
	for name := range set {
		names = append(names, regexp.QuoteMeta(name))
	}
	// longest first so a full model name wins over a shorter alias
	sort.Slice(names, func(i, j int) bool { return len(names[i]) > len(names[j]) })
	return regexp.MustCompile(`(?i)(?:^|[^A-Za-z0-9])(?:` + strings.Join(names, "|") + `)(?:[^A-Za-z0-9]|$)`)
}

// keyLike reports a key-like string in text: an sk- token, an api_key assignment with a value,
// or a run of 32+ letters and digits with at least one of each, whatever surrounds it.
func keyLike(text string) (string, bool) {
	if m := keySkPattern.FindString(text); m != "" {
		return m, true
	}
	if m := keyAssignPattern.FindString(text); m != "" {
		return m, true
	}
	for _, run := range tokenRunPattern.FindAllString(text, -1) {
		if hasLetterPattern.MatchString(run) && hasDigitPattern.MatchString(run) {
			return run, true
		}
	}
	return "", false
}

// skillFrontMatter reads name and description from the front matter at the top of a skill file.
func skillFrontMatter(t *testing.T, data []byte) map[string]string {
	t.Helper()
	sc := bufio.NewScanner(bytes.NewReader(data))
	require.True(t, sc.Scan(), "empty skill file")
	require.Equal(t, "---", strings.TrimSpace(sc.Text()), "front matter must start on the first line")
	fields := map[string]string{}
	closed := false
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if strings.TrimSpace(line) == "---" {
			closed = true
			break
		}
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch strings.TrimSpace(key) {
		case "name", "description":
			fields[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"'`)
		}
	}
	require.True(t, closed, "front matter must end with ---")
	return fields
}

func TestPlugin_ManifestsAgree(t *testing.T) {
	var claude, codex pluginManifest
	readRepoJSON(t, claudeManifestPath, &claude)
	readRepoJSON(t, codexManifestPath, &codex)

	assert.Equal(t, "agrouter", claude.Name)
	assert.NotEmpty(t, claude.Version)
	assert.NotEmpty(t, claude.Skills)
	assert.NotEmpty(t, claude.Description)
	assert.Equal(t, claude.Name, codex.Name)
	assert.Equal(t, claude.Version, codex.Version)
	assert.Equal(t, claude.Skills, codex.Skills)
	assert.NotEmpty(t, codex.Description)
}

func TestPlugin_ClaudeMarketplace(t *testing.T) {
	var manifest pluginManifest
	readRepoJSON(t, claudeManifestPath, &manifest)
	var market claudeMarketplace
	readRepoJSON(t, claudeMarketPath, &market)

	assert.NotEmpty(t, market.Name)
	assert.NotEmpty(t, market.Owner.Name)
	require.Len(t, market.Plugins, 1)
	entry := market.Plugins[0]
	assert.Equal(t, manifest.Name, entry.Name)
	assert.NotEmpty(t, entry.Source)
	assert.NotEmpty(t, entry.Description)
	assertPluginDir(t, entry.Source)
}

func TestPlugin_CodexMarketplace(t *testing.T) {
	var manifest pluginManifest
	readRepoJSON(t, codexManifestPath, &manifest)
	var market codexMarketplace
	readRepoJSON(t, codexMarketPath, &market)

	assert.NotEmpty(t, market.Name)
	assert.NotEmpty(t, market.Interface.DisplayName)
	require.Len(t, market.Plugins, 1)
	entry := market.Plugins[0]
	assert.Equal(t, manifest.Name, entry.Name)
	assert.Equal(t, "local", entry.Source.Source)
	assert.NotEmpty(t, entry.Source.Path)
	assert.NotEmpty(t, entry.Policy)
	assert.NotEmpty(t, entry.Category)
	assertPluginDir(t, entry.Source.Path)
}

// assertPluginDir checks a marketplace path resolves to a folder with both host manifests.
func assertPluginDir(t *testing.T, path string) {
	t.Helper()
	dir := repoPath(path)
	info, err := os.Stat(dir)
	require.NoError(t, err, path)
	require.True(t, info.IsDir(), path)
	for _, host := range []string{".claude-plugin", ".codex-plugin"} {
		manifest, err := os.Stat(filepath.Join(dir, host, "plugin.json"))
		require.NoError(t, err, "%s/%s", path, host)
		assert.False(t, manifest.IsDir())
	}
}

func TestPlugin_SkillsResolveAndHaveFrontMatter(t *testing.T) {
	var manifest pluginManifest
	readRepoJSON(t, claudeManifestPath, &manifest)
	skillsDir := filepath.Join(repoPath("plugin"), filepath.FromSlash(manifest.Skills))
	rel, err := filepath.Rel(repoPath("plugin"), skillsDir)
	require.NoError(t, err)
	require.False(t, strings.HasPrefix(filepath.ToSlash(rel), ".."), "skills path leaves plugin/")

	entries, err := os.ReadDir(skillsDir)
	require.NoError(t, err)
	checked := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		data, err := os.ReadFile(filepath.Join(skillsDir, entry.Name(), "SKILL.md")) //nolint:gosec // reads repository skill files
		require.NoError(t, err, entry.Name())
		fm := skillFrontMatter(t, data)
		assert.Equal(t, entry.Name(), fm["name"], "skill name must equal its folder name")
		assert.NotEmpty(t, fm["description"], entry.Name())
		checked++
	}
	assert.Positive(t, checked)
}

func TestPlugin_NoCatalogNames(t *testing.T) {
	cfg, err := config.Load(config.Sources{Embedded: defaults.Config})
	require.NoError(t, err)
	re := catalogNamePattern(t, cfg)
	for _, f := range pluginTextFiles(t) {
		text := string(readRepoFile(t, f))
		if hit := re.FindString(text); hit != "" {
			t.Errorf("%s holds a catalog name: %q", f, strings.TrimSpace(hit))
		}
	}
}

func TestPlugin_NoKeys(t *testing.T) {
	for _, f := range pluginTextFiles(t) {
		if hit, ok := keyLike(string(readRepoFile(t, f))); ok {
			t.Errorf("%s holds a key-like string: %q", f, hit)
		}
	}
}

func TestPlugin_NoCarriageReturns(t *testing.T) {
	for _, f := range pluginTextFiles(t) {
		assert.NotContains(t, string(readRepoFile(t, f)), "\r", f)
	}
}

func TestPlugin_ReadmeInstallCommandNamesMarketplace(t *testing.T) {
	var manifest pluginManifest
	readRepoJSON(t, claudeManifestPath, &manifest)
	var market claudeMarketplace
	readRepoJSON(t, claudeMarketPath, &market)
	readme := string(readRepoFile(t, "README.md"))
	assert.Contains(t, readme, "/plugin install "+manifest.Name+"@"+market.Name)
}

func TestPlugin_CatalogNameMatcher(t *testing.T) {
	cfg := &config.Config{
		CLIs:    []config.CLI{{Name: "acme"}},
		Models:  []config.Model{{Section: "zed", Name: "zed-pro-2", Aliases: []string{"zp"}, Efforts: []string{"deep"}}},
		Efforts: map[string]config.Effort{"acme.turbo": {CLI: "acme", Level: "turbo"}},
	}
	re := catalogNamePattern(t, cfg)
	tests := []struct {
		name string
		text string
		hit  bool
	}{
		{"cli name", "run Acme now", true},
		{"cli name at start", "acme", true},
		{"cli name in path segment", "dir/.acme-plugin/x", true},
		{"model name", "uses zed-pro-2 here", true},
		{"alias", "pick zp", true},
		{"effort level", `"deep"`, true},
		{"second effort", "TURBO mode", true},
		{"embedded in a longer word", "acmeville and turbocharged", false},
		{"clean text", "Route a prompt to the best coding tool", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.hit, re.MatchString(tt.text))
		})
	}
}

func TestPlugin_KeyLikeMatcher(t *testing.T) {
	tests := []struct {
		name string
		text string
		hit  bool
	}{
		{"sk token", "use sk-abc123XYZ now", true},
		{"api key assignment", "api_key = secretvalue", true},
		{"api key assignment upper", "API_KEY=secretvalue", true},
		{"32 char token", "token " + strings.Repeat("a1", 16) + " end", true},
		{"31 char token", "token " + strings.Repeat("a1", 15) + "b end", false},
		{"32 letters only", strings.Repeat("a", 32), false},
		{"32 digits only", strings.Repeat("1", 32), false},
		{"long path", "https://example.com/" + strings.Repeat("ab1/", 15), false},
		{"long dashed name", strings.Repeat("ab1-", 15) + "x", false},
		{"token next to a slash", "path/" + strings.Repeat("a1", 16) + "/end", true},
		{"token next to a dash", "key-" + strings.Repeat("a1", 16) + "-end", true},
		{"sk inside a word", "a task-based, risk-free disk-usage plan", false},
		{"api key without value", "set the api_key option", false},
		{"plain text", "Placeholder skill. The full text comes in a later story.", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, ok := keyLike(tt.text)
			assert.Equal(t, tt.hit, ok)
		})
	}
}

func TestPlugin_FrontMatterParser(t *testing.T) {
	fm := skillFrontMatter(t, []byte("---\nname: demo\ndescription: \"Does a thing\"\n---\nbody\n"))
	assert.Equal(t, map[string]string{"name": "demo", "description": "Does a thing"}, fm)
}
