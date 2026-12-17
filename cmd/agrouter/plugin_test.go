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
	referenceLinkPattern = regexp.MustCompile(`references/[A-Za-z0-9_.-]+\.md`)
	headingPattern       = regexp.MustCompile(`^#{1,6}\s+(.*?)\s*#*\s*$`)
	slugDropPattern      = regexp.MustCompile(`[^\p{L}\p{N}\s_-]`)
)

// maxSkillLines caps the skill file so long facts stay in references/.
const maxSkillLines = 150

const (
	skillDir      = "plugin/skills/agrouter"
	skillFilePath = skillDir + "/SKILL.md"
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

// skillTexts reads the agrouter skill and every file under its references/ folder, keyed by
// repository-relative slash path. The references folder may be absent.
func skillTexts(t *testing.T) map[string]string {
	t.Helper()
	texts := map[string]string{skillFilePath: string(readRepoFile(t, skillFilePath))}
	refDir := repoPath(skillDir + "/references")
	entries, err := os.ReadDir(refDir)
	if os.IsNotExist(err) {
		return texts
	}
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		rel := skillDir + "/references/" + entry.Name()
		texts[rel] = string(readRepoFile(t, rel))
	}
	return texts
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

	for path, text := range skillTexts(t) {
		for _, flag := range codeSpanFlags(text) {
			assert.True(t, helpListsFlag(help, flag), "%s names %s, which --help does not list", path, flag)
		}
	}
}

func TestPlugin_SkillReadmeAnchorsExist(t *testing.T) {
	slugs := readmeAnchors(string(readRepoFile(t, "README.md")))
	require.NotEmpty(t, slugs)

	for path, text := range skillTexts(t) {
		for _, anchor := range readmeAnchorLinks(text) {
			assert.True(t, slugs[anchor], "%s links README.md#%s, which is not a heading", path, anchor)
		}
	}
}

func TestPlugin_SkillNamesHaveFolders(t *testing.T) {
	for path, text := range skillTexts(t) {
		for _, name := range namedSkills(text) {
			info, err := os.Stat(repoPath("plugin/skills/" + name))
			if assert.NoError(t, err, "%s names skill %s without a folder", path, name) {
				assert.True(t, info.IsDir(), name)
			}
		}
	}
}

func TestPlugin_SkillReferenceLinksResolve(t *testing.T) {
	text := skillTexts(t)[skillFilePath]
	for _, link := range referenceLinkPattern.FindAllString(text, -1) {
		info, err := os.Stat(repoPath(skillDir + "/" + link))
		if assert.NoError(t, err, "skill links %s, which is missing", link) {
			assert.False(t, info.IsDir(), link)
		}
	}
}

func TestPlugin_SkillSizeLimit(t *testing.T) {
	text := skillTexts(t)[skillFilePath]
	lines := strings.Count(text, "\n")
	assert.LessOrEqual(t, lines, maxSkillLines, "keep long facts in references/")
}

// requiredSkillHeadings lists, per required section, words its heading must hold (all of them,
// case-insensitive).
var requiredSkillHeadings = []struct {
	section string
	words   []string
}{
	{"when to use", []string{"when", "use"}},
	{"decision mode and exec mode", []string{"decision", "exec"}},
	{"staged routing", []string{"staged", "routing"}},
	{"readiness", []string{"readiness"}},
	{"exit codes", []string{"exit", "codes"}},
	{"configured routing", []string{"configured", "routing"}},
	{"missing install", []string{"missing", "install"}},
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

// missingSkillSections returns the required sections that no heading in md covers.
func missingSkillSections(md string) []string {
	headings := skillHeadings(md)
	var missing []string
	for _, req := range requiredSkillHeadings {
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
	text := skillTexts(t)[skillFilePath]
	assert.Empty(t, missingSkillSections(text), "the skill lacks these sections")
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
			assert.Equal(t, tt.want, missingSkillSections(tt.text))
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
