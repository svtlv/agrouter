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
	"runtime"
	"slices"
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

	flagTokenPattern     = regexp.MustCompile(`--[a-z][a-z0-9-]*`)
	anchorLinkPattern    = regexp.MustCompile(`README\.md#([A-Za-z0-9_-]+)`)
	skillNamePattern     = regexp.MustCompile(`(?:^|[^A-Za-z0-9_./-])(agrouter-[a-z][a-z0-9-]*)`)
	referenceLinkPattern = regexp.MustCompile(`references/[A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)+`)
	headingPattern       = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*\s*$`)
	slugDropPattern      = regexp.MustCompile(`[^\p{L}\p{N}\s_-]`)
)

// maxSkillLines caps the skill file so long facts stay in references/.
const maxSkillLines = 150

// skillsRoot is the repository-relative folder that holds one folder per skill.
const skillsRoot = "plugin/skills"

// installerInfo is the fence info string of a block that holds installer commands.
const installerInfo = "installer"

// installerCommands are the only lines an installer block may hold: the Homebrew tap and install
// pair, the Linux and macOS script and the Windows script.
var installerCommands = []string{
	"brew tap svtlv/agrouter https://github.com/svtlv/agrouter.git",
	"brew install --cask agrouter",
	"curl -fsSL https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install.sh | sh",
	"irm https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install-windows.ps1 | iex",
}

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
	assert.Contains(t, readme, "/plugin marketplace add")
	assert.Contains(t, readme, "codex plugin marketplace add")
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

// skillFolder is one skill: its name, its repository-relative folder and the text of SKILL.md
// and of every file under references/, keyed by repository-relative slash path.
type skillFolder struct {
	name  string
	dir   string
	texts map[string]string
}

// skillFile is the repository-relative path of the skill's SKILL.md.
func (f skillFolder) skillFile() string { return f.dir + "/SKILL.md" }

// skillFolders lists every folder under plugin/skills/ with its SKILL.md and references/ files.
// The references folder may be absent.
func skillFolders(t *testing.T) []skillFolder {
	t.Helper()
	entries, err := os.ReadDir(repoPath(skillsRoot))
	require.NoError(t, err)
	var folders []skillFolder
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		dir := skillsRoot + "/" + entry.Name()
		folder := skillFolder{name: entry.Name(), dir: dir, texts: map[string]string{}}
		folder.texts[folder.skillFile()] = string(readRepoFile(t, folder.skillFile()))
		refs, err := os.ReadDir(repoPath(dir + "/references"))
		if err != nil && !os.IsNotExist(err) {
			require.NoError(t, err)
		}
		for _, ref := range refs {
			if ref.IsDir() {
				continue
			}
			rel := dir + "/references/" + ref.Name()
			folder.texts[rel] = string(readRepoFile(t, rel))
		}
		folders = append(folders, folder)
	}
	require.NotEmpty(t, folders)
	return folders
}

// splitInstallerBlocks removes every fenced block whose info string is installer (fences
// included) from text. It also returns the lines inside such blocks that are not a known
// installer command, so the exemption cannot hide other text.
func splitInstallerBlocks(text string) (string, []string) {
	var rest, bad []string
	inFence, inInstaller := false, false
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		isFence := strings.HasPrefix(trimmed, "```")
		switch {
		case !inFence && isFence:
			inFence = true
			inInstaller = strings.TrimSpace(strings.TrimLeft(trimmed, "`")) == installerInfo
			if !inInstaller {
				rest = append(rest, line)
			}
		case inFence && isFence:
			inFence = false
			if !inInstaller {
				rest = append(rest, line)
			}
			inInstaller = false
		case inInstaller:
			if trimmed != "" && !slices.Contains(installerCommands, trimmed) {
				bad = append(bad, trimmed)
			}
		default:
			rest = append(rest, line)
		}
	}
	return strings.Join(rest, "\n"), bad
}

// flagsMissingFromHelp returns the --flag tokens text puts in backticks that help does not list.
// Installer blocks are skipped.
func flagsMissingFromHelp(help, text string) []string {
	rest, _ := splitInstallerBlocks(text)
	var missing []string
	for _, flag := range codeSpanFlags(rest) {
		if !helpListsFlag(help, flag) {
			missing = append(missing, flag)
		}
	}
	return missing
}

// unresolvedReferenceLinks returns the references/ links in text that name no file under skillRoot
// (an operating-system path).
func unresolvedReferenceLinks(skillRoot, text string) []string {
	var missing []string
	for _, link := range referenceLinkPattern.FindAllString(text, -1) {
		info, err := os.Stat(filepath.Join(skillRoot, filepath.FromSlash(link)))
		if err != nil || info.IsDir() {
			missing = append(missing, link)
		}
	}
	return missing
}

// codeSpanFlags returns every --flag token that appears inside backticks (inline spans and
// fenced blocks alike: splitting on a backtick puts code at the odd positions).
func codeSpanFlags(text string) []string {
	var flags []string
	seen := map[string]bool{}
	for i, part := range strings.Split(text, "`") {
		if i%2 == 0 {
			continue
		}
		for _, flag := range flagTokenPattern.FindAllString(part, -1) {
			if !seen[flag] {
				seen[flag] = true
				flags = append(flags, flag)
			}
		}
	}
	return flags
}

// helpListsFlag reports whether help names flag as a whole token, so --print does not match
// inside --print-config. On Windows go-flags prints long options with a slash.
func helpListsFlag(help, flag string) bool {
	names := []string{regexp.QuoteMeta(flag)}
	if runtime.GOOS == "windows" {
		names = append(names, regexp.QuoteMeta("/"+strings.TrimPrefix(flag, "--")))
	}
	re := regexp.MustCompile(`(?:^|[^A-Za-z0-9-])(?:` + strings.Join(names, "|") + `)(?:[^A-Za-z0-9-]|$)`)
	return re.MatchString(help)
}

// readmeAnchors builds the GitHub heading slugs of a markdown text: fenced code is skipped and
// a repeated heading gets a -1, -2 suffix.
func readmeAnchors(md string) map[string]bool {
	slugs := map[string]bool{}
	counts := map[string]int{}
	fenced := false
	for line := range strings.SplitSeq(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		m := headingPattern.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		slug := strings.ReplaceAll(slugDropPattern.ReplaceAllString(strings.ToLower(m[1]), ""), " ", "-")
		if n := counts[slug]; n > 0 {
			slugs[fmt.Sprintf("%s-%d", slug, n)] = true
		} else {
			slugs[slug] = true
		}
		counts[slug]++
	}
	return slugs
}

// readmeAnchorLinks returns the anchors of every README.md#anchor link in text.
func readmeAnchorLinks(text string) []string {
	matches := anchorLinkPattern.FindAllStringSubmatch(text, -1)
	anchors := make([]string, 0, len(matches))
	for _, m := range matches {
		anchors = append(anchors, m[1])
	}
	return anchors
}

// namedSkills returns the agrouter-* skill names a text mentions.
func namedSkills(text string) []string {
	matches := skillNamePattern.FindAllStringSubmatch(text, -1)
	names := make([]string, 0, len(matches))
	for _, m := range matches {
		names = append(names, m[1])
	}
	return names
}

func TestPlugin_SkillFlagsAreInHelp(t *testing.T) {
	t.Setenv("AGROUTER_CONFIG_DIR", t.TempDir())
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, run([]string{"--help"}, strings.NewReader(""), &stdout, &stderr), stderr.String())
	help := stdout.String()

	for _, folder := range skillFolders(t) {
		t.Run(folder.name, func(t *testing.T) {
			for path, text := range folder.texts {
				for _, flag := range flagsMissingFromHelp(help, text) {
					t.Errorf("%s names %s, which --help does not list", path, flag)
				}
			}
		})
	}
}

func TestPlugin_SkillInstallerBlocksHoldOnlyInstallerCommands(t *testing.T) {
	for _, folder := range skillFolders(t) {
		t.Run(folder.name, func(t *testing.T) {
			for path, text := range folder.texts {
				_, bad := splitInstallerBlocks(text)
				assert.Empty(t, bad, "%s holds a line in an installer block that is no installer command", path)
			}
		})
	}
}

func TestPlugin_SkillReadmeAnchorsExist(t *testing.T) {
	slugs := readmeAnchors(string(readRepoFile(t, "README.md")))
	require.NotEmpty(t, slugs)

	for _, folder := range skillFolders(t) {
		t.Run(folder.name, func(t *testing.T) {
			for path, text := range folder.texts {
				for _, anchor := range readmeAnchorLinks(text) {
					assert.True(t, slugs[anchor], "%s links README.md#%s, which is not a heading", path, anchor)
				}
			}
		})
	}
}

func TestPlugin_SkillNamesHaveFolders(t *testing.T) {
	for _, folder := range skillFolders(t) {
		t.Run(folder.name, func(t *testing.T) {
			for path, text := range folder.texts {
				for _, name := range namedSkills(text) {
					info, err := os.Stat(repoPath(skillsRoot + "/" + name))
					if assert.NoError(t, err, "%s names skill %s without a folder", path, name) {
						assert.True(t, info.IsDir(), name)
					}
				}
			}
		})
	}
}

func TestPlugin_SkillReferenceLinksResolve(t *testing.T) {
	for _, folder := range skillFolders(t) {
		t.Run(folder.name, func(t *testing.T) {
			for path, text := range folder.texts {
				for _, link := range unresolvedReferenceLinks(repoPath(folder.dir), text) {
					t.Errorf("%s links %s, which is missing", path, link)
				}
			}
		})
	}
}

func TestPlugin_SkillSizeLimit(t *testing.T) {
	for _, folder := range skillFolders(t) {
		t.Run(folder.name, func(t *testing.T) {
			lines := strings.Count(folder.texts[folder.skillFile()], "\n")
			assert.LessOrEqual(t, lines, maxSkillLines, "keep long facts in references/")
		})
	}
}

func TestPlugin_SkillFoldersFound(t *testing.T) {
	byName := map[string]skillFolder{}
	for _, folder := range skillFolders(t) {
		byName[folder.name] = folder
		assert.Contains(t, folder.texts, folder.skillFile())
	}
	require.Contains(t, byName, "agrouter")
	require.Contains(t, byName, "agrouter-setup")
	assert.Greater(t, len(byName["agrouter"].texts), 1, "the agrouter skill has reference files")
}

func TestPlugin_ReferenceLinkResolver(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, os.MkdirAll(filepath.Join(root, "references", "sub.d"), 0o750))
	for _, name := range []string{"ok.md", "example-config.ini"} {
		require.NoError(t, os.WriteFile(filepath.Join(root, "references", name), []byte("x"), 0o600))
	}
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"existing md", "see references/ok.md.", nil},
		{"existing ini", "see [x](references/example-config.ini)", nil},
		{"missing ini", "see references/missing.ini", []string{"references/missing.ini"}},
		{"missing md", "see references/gone.md", []string{"references/gone.md"}},
		{"folder is no file", "see references/sub.d", []string{"references/sub.d"}},
		{"folder word without file", "keep long facts in references/ only", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, unresolvedReferenceLinks(root, tt.text))
		})
	}
}

func TestPlugin_InstallerBlocks(t *testing.T) {
	help := "Options:\n  --version\n"
	cask := "brew install --cask agrouter"
	tests := []struct {
		name        string
		text        string
		wantMissing []string
		wantBad     []string
	}{
		{"flag in an installer block passes", "```installer\n" + cask + "\n```\n", nil, nil},
		{"same flag in an sh block fails", "```sh\n" + cask + "\n```\n", []string{"--cask"}, nil},
		{"same flag in a span fails", "run `" + cask + "`", []string{"--cask"}, nil},
		{"unknown line in an installer block", "```installer\nrm -rf x\n```\n", nil, []string{"rm -rf x"}},
		{"extra flag line in an installer block", "```installer\nbrew install --other agrouter\n```\n", nil, []string{"brew install --other agrouter"}},
		{"blank lines are fine", "```installer\n\n" + cask + "\n\n```\n", nil, nil},
		{"flags after the block are still checked", "```installer\n" + cask + "\n```\nuse `--nope`", []string{"--nope"}, nil},
		{"listed flag passes", "use `--version`", nil, nil},
		{"other fences around an installer block are checked", "```sh\nx\n```\n```installer\n" + cask + "\n```\n```sh\n--bad\n```\n", []string{"--bad"}, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.wantMissing, flagsMissingFromHelp(help, tt.text))
			_, bad := splitInstallerBlocks(tt.text)
			assert.Equal(t, tt.wantBad, bad)
		})
	}
}

// skillSection is one required section: its name and the words its heading must hold (all of
// them, case-insensitive).
type skillSection struct {
	section string
	words   []string
}

// requiredSkillHeadings lists the required sections per skill folder name.
var requiredSkillHeadings = map[string][]skillSection{
	"agrouter": {
		{"when to use", []string{"when", "use"}},
		{"decision mode and exec mode", []string{"decision", "exec"}},
		{"staged routing", []string{"staged", "routing"}},
		{"readiness", []string{"readiness"}},
		{"exit codes", []string{"exit", "codes"}},
		{"configured routing", []string{"configured", "routing"}},
		{"missing install", []string{"missing", "install"}},
	},
	"agrouter-setup": {
		{"install and consent", []string{"install", "consent"}},
		{"catalog and --print-config", []string{"catalog", "print-config"}},
		{"key and chat", []string{"key", "chat"}},
		{"diff and write", []string{"diff", "write"}},
		{"final and check", []string{"final", "check"}},
	},
}

// skillHeadings returns the lowercase text of every heading outside fenced code.
func skillHeadings(md string) []string {
	var headings []string
	fenced := false
	for line := range strings.SplitSeq(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			fenced = !fenced
			continue
		}
		if fenced {
			continue
		}
		if m := headingPattern.FindStringSubmatch(line); m != nil {
			headings = append(headings, strings.ToLower(m[1]))
		}
	}
	return headings
}

// missingSkillSections returns the sections in required that no heading in md covers.
func missingSkillSections(md string, required []skillSection) []string {
	headings := skillHeadings(md)
	var missing []string
	for _, req := range required {
		found := false
		for _, heading := range headings {
			all := true
			for _, word := range req.words {
				if !strings.Contains(heading, word) {
					all = false
					break
				}
			}
			if all {
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, req.section)
		}
	}
	return missing
}

func TestPlugin_SkillHasRequiredHeadings(t *testing.T) {
	for _, folder := range skillFolders(t) {
		t.Run(folder.name, func(t *testing.T) {
			required, ok := requiredSkillHeadings[folder.name]
			require.True(t, ok, "add a requiredSkillHeadings entry for the %s skill", folder.name)
			assert.Empty(t, missingSkillSections(folder.texts[folder.skillFile()], required), "the skill lacks these sections")
		})
	}
}

// the agrouter skill checks the install before it asks anything, and hands over to agrouter-setup.
func TestPlugin_SkillStartsSetup(t *testing.T) {
	text := string(readRepoFile(t, skillsRoot+"/agrouter/SKILL.md"))
	_, rest, ok := strings.Cut(text, "\n## Missing install\n")
	require.True(t, ok, "the skill has no missing install section")
	section, rest, ok := strings.Cut(rest, "\n## Update check\n")
	require.True(t, ok, "the skill has no update check section")
	assert.Contains(t, section, "--print-config")
	assert.Contains(t, section, "`api_key_set` is `false`", "a missing key means not configured")
	assert.Contains(t, section, "reconfigure", "a configured install starts setup only for a reconfigure")
	assert.Contains(t, section, "(../agrouter-setup/SKILL.md)")
	assert.FileExists(t, repoPath(setupSkillDir+"/SKILL.md"))

	const latestRelease = "https://api.github.com/repos/svtlv/agrouter/releases/latest"
	update, menu, ok := strings.Cut(rest, "\n## ")
	require.True(t, ok)
	assert.Contains(t, update, "`agrouter --version`")
	assert.Contains(t, update, latestRelease)
	assert.Contains(t, update, "`agrouter-setup`", "an accepted update starts setup")
	setup := string(readRepoFile(t, setupSkillDir+"/SKILL.md"))
	assert.Contains(t, setup, latestRelease)
	assert.Contains(t, setup, "(references/install.md#update)")
	assert.Contains(t, string(readRepoFile(t, setupSkillDir+"/references/install.md")), "\n## Update\n")

	assert.True(t, strings.HasPrefix(menu, "When to use\n"), "the checks come right before the menu")
	menu, _, _ = strings.Cut(menu, "\n## ")
	assert.Contains(t, menu, "`agrouter-setup`", "the menu offers setup")
	assert.Contains(t, menu, "Reconfigure", "the menu offers a reconfigure")
}

func TestPlugin_SkillHeadingMatcher(t *testing.T) {
	full := "# Title\n## When to use\n## Decision mode and exec mode\n## Staged routing\n## Readiness\n## Exit codes\n## Configured routing\n## Missing install\n"
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"all sections", full, nil},
		{"case-insensitive", strings.ToUpper(full), nil},
		{"placeholder", "---\nname: x\n---\nPlaceholder skill.\n", []string{
			"when to use", "decision mode and exec mode", "staged routing", "readiness", "exit codes",
			"configured routing", "missing install",
		}},
		{"one section absent", strings.Replace(full, "## Readiness\n", "", 1), []string{"readiness"}},
		{"heading only inside a fence", "```\n## Readiness\n```\n" + strings.Replace(full, "## Readiness\n", "", 1), []string{"readiness"}},
		{"words in plain text are no heading", strings.Replace(full, "## Exit codes\n", "exit codes\n", 1), []string{"exit codes"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, missingSkillSections(tt.text, requiredSkillHeadings["agrouter"]))
		})
	}
}

func TestPlugin_CodeSpanFlags(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"inline flag", "run `agrouter --help` now", []string{"--help"}},
		{"flag with value", "use `--print-config=x`", []string{"--print-config"}},
		{"flag outside backticks", "plain --help text", nil},
		{"bare separator", "pass `--` then args", nil},
		{"two flags in one span", "`a --one --two`", []string{"--one", "--two"}},
		{"duplicate flag", "`--one` and `--one`", []string{"--one"}},
		{"fenced block", "```\nagrouter --verbose\n```\n", []string{"--verbose"}},
		{"text after fence is outside", "```\nx\n```\n--late", nil},
		{"uppercase is no flag", "`--Help`", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, codeSpanFlags(tt.text))
		})
	}
}

func TestPlugin_HelpListsFlag(t *testing.T) {
	help := "Options:\n  --print-config  print it\n  --verbose\n  --api-key=KEY\n"
	tests := []struct {
		name string
		flag string
		want bool
	}{
		{"listed", "--verbose", true},
		{"listed with value", "--api-key", true},
		{"prefix of a longer flag", "--print", false},
		{"suffix of a longer flag", "--config", false},
		{"missing", "--nope", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, helpListsFlag(help, tt.flag))
		})
	}
}

func TestPlugin_ReadmeAnchors(t *testing.T) {
	md := "# Title\n\n## Exit codes\n\n```sh\n# a comment, not a heading\n```\n\n## Usage\n### Print the config\n## Usage\n## What's new? (v2)\n"
	slugs := readmeAnchors(md)
	for _, want := range []string{"title", "exit-codes", "usage", "usage-1", "print-the-config", "whats-new-v2"} {
		assert.True(t, slugs[want], want)
	}
	assert.False(t, slugs["a-comment-not-a-heading"])
	assert.False(t, slugs["usage-2"])
}

func TestPlugin_ReadmeAnchorLinks(t *testing.T) {
	text := "see [x](../../../../README.md#exit-codes) and README.md#usage, not README.md and not other.md#usage"
	assert.Equal(t, []string{"exit-codes", "usage"}, readmeAnchorLinks(text))
}

func TestPlugin_NamedSkills(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"plain mention", "use the agrouter-setup skill", []string{"agrouter-setup"}},
		{"in backticks", "`agrouter-setup`", []string{"agrouter-setup"}},
		{"path segment is no name", "plugin/skills/agrouter-setup/SKILL.md", nil},
		{"no hyphen", "the agrouter skill", nil},
		{"flag lookalike", "--agrouter-x", nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.ElementsMatch(t, tt.want, namedSkills(tt.text))
		})
	}
}

const (
	setupSkillDir      = skillsRoot + "/agrouter-setup"
	setupExamplePath   = setupSkillDir + "/references/example-config.ini"
	allowlistInfo      = "allowlist"
	setupExampleSource = "example config"
)

// setupBaseConfig is a synthetic base for the example config: it defines every catalog entry in
// full, because the example only sets enabled.
const setupBaseConfig = `
[agrouter]
timeout           = 10s
routing_policy    = Prefer the cheapest option.
complexity_policy = Judge the whole codebase.
log_dir           = .agrouter/logs

[classifier.typesafe]
url             = https://classifier.example.test/v1
model           = base-classifier
request_tokens  = 20000
bytes_per_token = 3

[cli.alpha]
command     = alpha
exec_args   = ["-p"]
model_args  = ["--model", "{model}"]
effort_args = ["-c", "effort=\"{effort}\""]
prompt_args = ["--", "{prompt}"]

[cli.alpha.availability]
checks = usage

[cli.alpha.availability.usage]
transport = json-helper

[model.alpha-large]
cli     = alpha
name    = alpha-large-1
efforts = lvl-one

[effort.alpha.lvl-one]
description = Fast.
`

// iniKeySet parses INI text into the sorted set of normalized keys: the middle names of a
// classifier, cli, model or effort section become "*" (for example classifier.*.model). A section
// outside those kinds, a key outside a section or a section with a missing name is an error.
func iniKeySet(text string) ([]string, error) {
	var prefix string
	set := map[string]bool{}
	for line := range strings.SplitSeq(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";"):
		case strings.HasPrefix(line, "["):
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, "["), "]"))
			kind, rest, hasRest := strings.Cut(name, ".")
			switch {
			case name == "agrouter":
				prefix = "agrouter"
			case (kind == "classifier" || kind == "cli" || kind == "model") && hasRest && rest != "":
				prefix = kind + ".*"
			case kind == "effort" && strings.Count(rest, ".") == 1 && !strings.HasPrefix(rest, ".") && !strings.HasSuffix(rest, "."):
				prefix = "effort.*"
			default:
				return nil, fmt.Errorf("unknown section [%s]", name)
			}
		default:
			key, _, ok := strings.Cut(line, "=")
			if !ok {
				return nil, fmt.Errorf("line without a key: %q", line)
			}
			if prefix == "" {
				return nil, fmt.Errorf("key %q outside any section", strings.TrimSpace(key))
			}
			set[prefix+"."+strings.ToLower(strings.TrimSpace(key))] = true
		}
	}
	keys := make([]string, 0, len(set))
	for key := range set {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys, nil
}

// forbiddenConfigLines returns the lines of INI text that start with the url or the key setting.
func forbiddenConfigLines(text string) []string {
	var bad []string
	for line := range strings.SplitSeq(text, "\n") {
		lower := strings.ToLower(strings.TrimSpace(line))
		if strings.HasPrefix(lower, "api_key") || strings.HasPrefix(lower, "url") {
			bad = append(bad, strings.TrimSpace(line))
		}
	}
	return bad
}

// allowlistFromSkill returns the sorted entries of the one fenced block with the allowlist info
// string. No block or more than one block is an error.
func allowlistFromSkill(text string) ([]string, error) {
	var entries []string
	blocks := 0
	inFence, inAllowlist := false, false
	for line := range strings.SplitSeq(text, "\n") {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```") && !inFence:
			inFence = true
			inAllowlist = strings.TrimSpace(strings.TrimLeft(trimmed, "`")) == allowlistInfo
			if inAllowlist {
				blocks++
			}
		case strings.HasPrefix(trimmed, "```"):
			inFence, inAllowlist = false, false
		case inAllowlist && trimmed != "":
			entries = append(entries, trimmed)
		}
	}
	if blocks != 1 {
		return nil, fmt.Errorf("want one %s block, found %d", allowlistInfo, blocks)
	}
	sort.Strings(entries)
	return entries, nil
}

func TestPlugin_SetupExampleConfig(t *testing.T) {
	example := string(readRepoFile(t, setupExamplePath))
	assert.Empty(t, forbiddenConfigLines(example), "the "+setupExampleSource+" must not hold a url or key line")

	keys, err := iniKeySet(example)
	require.NoError(t, err)
	assert.NotEmpty(t, keys)

	dir := filepath.Join(t.TempDir(), ".agrouter")
	require.NoError(t, os.MkdirAll(dir, 0o750))
	local := filepath.Join(dir, "config")
	require.NoError(t, os.WriteFile(local, []byte(example), 0o600))

	cfg, err := config.Load(config.Sources{Embedded: []byte(setupBaseConfig), LocalPath: local})
	require.NoError(t, err)
	assert.Equal(t, "typesafe", cfg.Agrouter.ClassifierProvider)
	assert.Equal(t, "example-classifier", cfg.Classifier.Model)
	assert.Equal(t, "https://classifier.example.test/v1", cfg.Classifier.URL, "the url comes from the base")
	assert.Empty(t, cfg.Classifier.APIKey)
	_, ok := cfg.CLIByName("alpha")
	assert.True(t, ok)
}

func TestPlugin_IniKeySet(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		want    []string
		wantErr string
	}{
		{
			name: "every kind normalizes",
			text: "# note\n[agrouter]\ntimeout = 1s\n[classifier.p]\nModel = x\n[cli.a]\nenabled = true\n" +
				"[model.m]\nenabled = true\n[effort.a.l]\nenabled = true\n",
			want: []string{"agrouter.timeout", "classifier.*.model", "cli.*.enabled", "effort.*.enabled", "model.*.enabled"},
		},
		{
			name: "two sections of one kind give one key",
			text: "[cli.a]\nenabled = true\n[cli.b]\nenabled = false\n",
			want: []string{"cli.*.enabled"},
		},
		{name: "unknown section", text: "[log]\nx = 1\n", wantErr: "unknown section"},
		{name: "classifier without a name", text: "[classifier]\nmodel = x\n", wantErr: "unknown section"},
		{name: "effort needs two names", text: "[effort.a]\nenabled = true\n", wantErr: "unknown section"},
		{name: "key outside a section", text: "timeout = 1s\n", wantErr: "outside any section"},
		{name: "line without a key", text: "[agrouter]\njunk\n", wantErr: "without a key"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := iniKeySet(tt.text)
			if tt.wantErr != "" {
				require.Error(t, err)
				assert.Contains(t, err.Error(), tt.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPlugin_ForbiddenConfigLines(t *testing.T) {
	tests := []struct {
		name string
		text string
		want []string
	}{
		{"clean", "[agrouter]\ntimeout = 1s\n# url in a comment is fine\n", nil},
		{"url line", "[classifier.p]\n  URL = https://x.test\n", []string{"URL = https://x.test"}},
		{"key line", "[classifier.p]\nApi_Key =\n", []string{"Api_Key ="}},
		{"both", "url = a\napi_key = b\n", []string{"url = a", "api_key = b"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, forbiddenConfigLines(tt.text))
		})
	}
}

func TestPlugin_AllowlistFromSkill(t *testing.T) {
	block := "```allowlist\nb.key\n\na.key\n```\n"
	tests := []struct {
		name    string
		text    string
		want    []string
		wantErr bool
	}{
		{"one block, sorted", "intro\n" + block + "outro\n", []string{"a.key", "b.key"}, false},
		{"other fences are ignored", "```sh\nx.y\n```\n" + block, []string{"a.key", "b.key"}, false},
		{"no block", "```sh\nx.y\n```\n", nil, true},
		{"two blocks", block + block, nil, true},
		{"info string must match", "```allowlist-extra\nx.y\n```\n", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := allowlistFromSkill(tt.text)
			if tt.wantErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

// setupSkillText is the text of the setup skill.
func setupSkillText(t *testing.T) string {
	t.Helper()
	return string(readRepoFile(t, setupSkillDir+"/SKILL.md"))
}

// allowlistProblems returns what is wrong with a skill text's allowlist against the key set of an
// example config: a url or key entry, a key set that differs, or a block count other than one.
func allowlistProblems(skill, example string) []string {
	entries, err := allowlistFromSkill(skill)
	if err != nil {
		return []string{err.Error()}
	}
	var problems []string
	for _, entry := range entries {
		key := entry[strings.LastIndex(entry, ".")+1:]
		if key == "url" || key == "api_key" {
			problems = append(problems, "forbidden entry "+entry)
		}
	}
	keys, err := iniKeySet(example)
	if err != nil {
		return append(problems, err.Error())
	}
	if !slices.Equal(entries, keys) {
		problems = append(problems, fmt.Sprintf("allowlist %v differs from the example key set %v", entries, keys))
	}
	return problems
}

// missingSetupNames returns the facts the setup skill text must name that text lacks.
func missingSetupNames(text string) []string {
	var missing []string
	for _, want := range []string{"agrouter --version", "agrouter --print-config", "brew", "install.sh", "install-windows.ps1"} {
		if !strings.Contains(text, want) {
			missing = append(missing, want)
		}
	}
	return missing
}

func TestPlugin_SetupAllowlistMatchesExample(t *testing.T) {
	assert.Empty(t, allowlistProblems(setupSkillText(t), string(readRepoFile(t, setupExamplePath))))
}

func TestPlugin_SetupAllowlistProblems(t *testing.T) {
	example := "[agrouter]\ntimeout = 1s\n[classifier.p]\nmodel = x\n"
	block := func(entries ...string) string { return "```allowlist\n" + strings.Join(entries, "\n") + "\n```\n" }
	tests := []struct {
		name  string
		skill string
		want  string
	}{
		{"matching", block("agrouter.timeout", "classifier.*.model"), ""},
		{"url entry", block("agrouter.timeout", "classifier.*.model", "classifier.*.url"), "forbidden entry classifier.*.url"},
		{"key entry", block("agrouter.timeout", "classifier.*.model", "classifier.*.api_key"), "forbidden entry classifier.*.api_key"},
		{"extra entry", block("agrouter.timeout", "classifier.*.model", "cli.*.enabled"), "differs"},
		{"missing entry", block("agrouter.timeout"), "differs"},
		{"two blocks", block("agrouter.timeout") + block("classifier.*.model"), "found 2"},
		{"no block", "text only\n", "found 0"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			problems := strings.Join(allowlistProblems(tt.skill, example), "; ")
			if tt.want == "" {
				assert.Empty(t, problems)
				return
			}
			assert.Contains(t, problems, tt.want)
		})
	}
}

func TestPlugin_SetupSkillNamesCommands(t *testing.T) {
	assert.Empty(t, missingSetupNames(setupSkillText(t)))
	assert.Equal(t, []string{"agrouter --version", "brew"}, missingSetupNames("agrouter --print-config install.sh install-windows.ps1"))
}

func TestPlugin_SetupSkillHeadingsGate(t *testing.T) {
	bad := "---\nname: agrouter-setup\n---\nPlaceholder skill.\n"
	assert.Len(t, missingSkillSections(bad, requiredSkillHeadings["agrouter-setup"]), 5)
	assert.Empty(t, missingSkillSections(setupSkillText(t), requiredSkillHeadings["agrouter-setup"]))
}

func TestPlugin_SetupKeyWording(t *testing.T) {
	tests := []struct {
		name    string
		text    string
		wantHit bool
	}{
		{"words only", "Add the key setting of the selected [classifier.<provider>] section to the global config.", false},
		{"section header beside the words", "[classifier.<provider>]\nthe classifier key goes here\n", false},
		{"assignment form", "api_key = abc", true},
		{"assignment form with dots", "api_key = ...", true},
		{"assignment without spaces", "API_KEY=x", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, hit := keyLike(tt.text)
			assert.Equal(t, tt.wantHit, hit)
		})
	}
}
