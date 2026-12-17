# Plugin skeleton and marketplaces (Story 2)

## Overview
Add a `plugin/` directory that Claude Code and Codex both read. It has two manifests and two placeholder skills. Add one marketplace file per host at the repository root. Add a Go check test that keeps all of it valid. Prove that release archives and packages stay unchanged.

Decisions for the open questions:
- Question 4: the plugin directory is `plugin/` at the root. It keeps skill files apart from Go code. The Go test lives in `cmd/agrouter`, so `plugin/` has no Go file.
- Question 5: the plugin version has no link to the release tag. The check test only requires both manifests to agree.

## Context
- Files involved: `plugin/.claude-plugin/plugin.json`, `plugin/.codex-plugin/plugin.json`, `plugin/skills/agrouter/SKILL.md`, `plugin/skills/agrouter-setup/SKILL.md`, `.claude-plugin/marketplace.json`, `.agents/plugins/marketplace.json`, `cmd/agrouter/plugin_test.go`, `.goreleaser.yml` (read only; `.gitattributes` stays unchanged because `* text=auto eol=lf` already covers the new files), `CLAUDE.md` and `AGENTS.md`, README.
- Related patterns: cc-stuff manifests (`~/Projects/cc-stuff/partner-agents/.codex-plugin/plugin.json` and the two root marketplace files). The Claude marketplace has top-level `name`, `owner` (`name`) and `plugins`, and each entry has `name`, `source` (a string) and `description`. The Codex marketplace has top-level `name`, `interface.displayName` and `plugins`, and each entry has `name`, `source` (an object with `source` and `path`), `policy` and `category`. `cmd/agrouter/guard_test.go` loads the embedded config through `config.Load(config.Sources{Embedded: defaults.Config})` and reads catalog names from it. The new test reuses that approach.
- Facts found: the Claude manifest in cc-stuff has no `skills` key (Claude finds `skills/` by itself). The Codex manifest has `"skills": "./skills/"`. The epic wants both manifests to hold the same name, version and `skills` path, so both get `"skills": "./skills/"`. The Codex marketplace uses `source: {source: "local", path: "./plugin"}` plus `policy` and `category`.
- Release files: `.goreleaser.yml` lists archive files (`LICENSE`, `README.md`) and nfpm contents (`LICENSE`) by name. `plugin/` is not included by default. The plan proves this with a snapshot compared to a baseline snapshot from `master`.
- Catalog-name rule: the embedded config has the CLI names `claude` and `codex`, the effort levels `low`, `medium`, `high`, `xhigh`, `max` and `ultra`, and the model aliases `fable`, `opus`, `sonnet` and `haiku`, besides the full model names. The test reads the list from the embedded config. It applies the whole-word, case-insensitive match to every file under `plugin/` and to both marketplace files. So the manifest `description` and `keywords`, the marketplace descriptions and the skill text must avoid all of these words, including "Claude Code", "Codex", "high" and "max". Directory names such as `.claude-plugin` are paths, not file text, and the test does not scan them.
- Dependencies: none new. Go standard library plus testify (vendored). `go.yaml.in/yaml/v3` is vendored only as an indirect dependency of testify, so the test does not import it. It reads the skill front matter by hand.
- Side findings: none yet. If a task finds an unrelated real issue, write one file in `docs/backlog/` and do not fix it here.

## Development Approach
- **Testing approach**: write the check test and the plugin files in the same task. The test is the spec: write it first inside the task and run it red, then add the files until it is green. The task ends green, so `make test` passes before the next task.
- Complete each task fully before moving to the next.
- **Test folder rule for every task**: a test uses its own new folder from `mktemp -d` (in Go, `t.TempDir()`). It never deletes or writes the autopilot state folder, a flow file or another worktree. Tests read the repository files only.
- Use `filepath` and `filepath.ToSlash` so the test passes on Linux, macOS and Windows.
- **CRITICAL: every task MUST include new/updated tests**
- **CRITICAL: all tests must pass before starting next task**

## Safety rules for every task (autopilot)

- Run each test or smoke test with your own folder: make it with `mktemp -d`, keep it in a variable with a new name (for example `TMP_STATE`) and use it inside one shell call.
- Never delete or write the live autopilot state folder (`~/.local/state/autopilot`), a flow file, the state mirror or the worktree of another story.
- Never run `rm` on this worktree, the state root or the mirror, or on `AUTOPILOT_STATE_DIR` or another variable that the runner set.

## Implementation Steps

### Task 1: Plugin skeleton, marketplaces and check test

**Files:**
- Create: `cmd/agrouter/plugin_test.go`
- Create: `plugin/.claude-plugin/plugin.json`, `plugin/.codex-plugin/plugin.json`
- Create: `plugin/skills/agrouter/SKILL.md`, `plugin/skills/agrouter-setup/SKILL.md`
- Create: `.claude-plugin/marketplace.json`, `.agents/plugins/marketplace.json`

- [x] write `cmd/agrouter/plugin_test.go` first; add helpers that find the repository root (`../..`) and read JSON and text files
- [x] test: both manifests parse, and `name`, `version` and `skills` are equal and non-empty; `name` is `agrouter` (a synthetic literal, not a catalog name)
- [x] test: the Claude marketplace parses with two struct decoders ready: it has non-empty top-level `name`, an `owner.name` and `plugins`, with exactly one entry whose `name` equals the manifest `name` and whose `source` is a string path
- [x] test: the Codex marketplace parses with its own decoder: it has non-empty top-level `name`, `interface.displayName` and `plugins`, with exactly one entry whose `name` equals the manifest `name` and whose `source` is an object with `source` `local` and a `path`; the entry has `policy` and `category`
- [x] test: each marketplace path (`./plugin` in both) exists and holds the Claude and Codex manifest folders
- [x] test: the `skills` path in the manifest resolves under `plugin/`; each skill folder holds `SKILL.md` with front matter that has non-empty `name` equal to its folder name and a non-empty `description`; parse the front matter by hand (the first line is `---`, read `name:` and `description:` lines up to the closing `---`); do not import a YAML package and do not change `go.mod` or `vendor/modules.txt`
- [x] test: no file under `plugin/` and neither marketplace file holds a catalog name; build the name list from the embedded config as `guard_test.go` does (CLI names, model names, aliases, effort levels; whole-word match, case-insensitive); this covers the manifest `description` and `keywords` and the marketplace descriptions
- [x] test: no skill file holds a key-like string; key-like means `sk-` followed by letters or digits, `api_key =` with a value, or a token of 32 or more letters and digits with at least one letter and one digit and no `/`, `.` or `-` inside it; the check runs on the skill files only, so manifest URLs and paths cannot trigger it
- [x] test: no file under `plugin/` and neither marketplace file holds a CR byte (this guards the `* text=auto eol=lf` rule in `.gitattributes`, which stays unchanged)
- [x] test: unit tests of the matchers on strings: a bad synthetic text is rejected by the catalog-name and key-like matchers; a legitimate long path or URL (for example a 60-character path with `/` and `-`) is not flagged as key-like, and a 32-character token of letters and digits is flagged
- [x] run `go test ./cmd/agrouter -run TestPlugin`; expect red for the missing files (record this once)
- [x] write both manifests with the same `name` (`agrouter`), `version` (`0.1.0`), `description`, author, homepage, repository, license and `"skills": "./skills/"`; no hooks; the `description` and `keywords` hold no catalog name (write neutral text such as "Route a prompt to the best coding CLI, model and effort level" and keywords such as `routing`, `cli`, `agent`; check the words against the list in Context)
- [x] write the Claude marketplace with top-level `name`, `owner` (`name`), `description` and `plugins` with one `agrouter` entry (`"source": "./plugin"`, a neutral `description`)
- [x] write the Codex marketplace with top-level `name`, `interface.displayName` and `plugins` with one `agrouter` entry (`source: {source: "local", path: "./plugin"}`), and `policy` and `category` as in cc-stuff
- [x] write the two placeholder skills with valid front matter (`name`, `description`) and a one-line body that says the skill comes in Story 3 or Story 4; the text must pass the catalog-name rule, so avoid the words in Context (for example: "Placeholder skill. The full text comes in a later story.")
- [x] run `go test ./cmd/agrouter -run TestPlugin`; all pass
- [x] run `go test ./cmd/agrouter -run TestGuard`; the Go guard still passes (the walk skips dot folders and reads only `.go` files)
- [x] run `make test`; must pass before task 2

### Task 2: Prove the release output does not change

**Files:**
- none changed (the proof is a command check; `.goreleaser.yml` stays read only)

- [x] do not add a text test for `.goreleaser.yml`; the snapshot below proves the result
- [x] run `make test` first, to show that Task 1 leaves the suite green
- [x] build a baseline snapshot: in a new folder from `mktemp -d`, make a worktree-free export of `master` (`git archive master | tar -x -C <folder>`), and run `go run github.com/goreleaser/goreleaser/v2@v2.20.3 release --snapshot --clean` there; list the archive and package names and file lists
- [x] run the same command in this worktree with output in the ignored `dist/`; the command needs network access and a module download; if it is not available, record the reason in the progress file and use a cached `goreleaser` binary if one exists, or skip the snapshot and rely on the read of `.goreleaser.yml` (archive `files` and nfpm `contents` list names only, with no glob) and write that in the progress file
- [x] list the contents with tools that exist on macOS and Linux: `tar -tzf` for the tar.gz archives, `unzip -l` for the zip, and for the deb run `ar x <file>.deb` inside a new `mktemp -d` folder and then `tar -tf data.tar.*` (do not use `dpkg-deb`); for the rpm use `bsdtar -tf` or `rpm -qpl` if present
- [x] compare the file lists with the baseline from `master`: they must be identical; confirm no `plugin` path appears in any archive or package
- [x] remove `dist/` and the baseline folders after the check (`dist/` is gitignored; delete only folders you made with `mktemp -d`)
- [x] run `make test` and `make lint`; must pass

### Task 3: Verify acceptance criteria

- [x] run `make test` and `make lint`; check `GOOS=linux` and `GOOS=darwin` lint, and `GOOS=windows go vet ./cmd/agrouter` for the new test file
- [x] confirm that the `make test` coverage output still passes the 80% rule per package (the change adds test code only, so do not add a separate coverage target for `cmd/agrouter`)
- [x] confirm the CI matrix in `.github/workflows/ci.yml` runs `make test` on the three systems, so the check test runs there with no CI change
- [x] run `claude plugin validate ./plugin` and `claude plugin validate .` if the `claude` CLI is present; record the output, or the reason it was skipped, in the progress file (both validations passed; only advice about icon and README install line)
- [x] confirm `git status` shows only the files listed in this plan (`.gitattributes` is not changed)

### Task 4: Update documentation

- [x] add a short README section "Plugin (Claude Code and Codex)" with the marketplace add commands for both hosts; give the local clone form first (`/plugin marketplace add <path to a local clone>` for Claude Code), then `/plugin marketplace add svtlv/agrouter`; state in the text that the `svtlv/agrouter` form works only after this change is on public `master`; say the skills are placeholders until Story 3 and Story 4
- [x] add `plugin/` and `.claude-plugin`, `.agents` to the Layout block in `CLAUDE.md` and `AGENTS.md` (keep the two files in sync), with one rule: the plugin check test guards manifests, marketplaces and skill text; plugin files hold no catalog names or keys; the version has no link to the release tag
- [x] run `make test`

## Post-Completion
Manual checks, not gating:
- run `/plugin marketplace add <local clone path>` in Claude Code and confirm the `agrouter` plugin is listed
- do the same with `codex plugin marketplace add` (or the current Codex command) and confirm the listing
- the plugin is live for users only when the repository is public and the change is on `master`
