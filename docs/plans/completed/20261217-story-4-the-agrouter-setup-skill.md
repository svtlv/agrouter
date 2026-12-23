# Story 4: The agrouter-setup skill

## Overview
Replace the placeholder `plugin/skills/agrouter-setup/SKILL.md` with a real skill. The skill detects the OS and an existing install. It picks an installer, asks, runs it and checks `agrouter --version`. It then asks which CLIs, models, efforts, classifier provider and request policies the repository needs, with lists from `agrouter --print-config`. It writes only non-secret keys to `.agrouter/config`, after it shows the diff. It tells the user how to place the key outside the chat. It runs a decision check only after the user agrees. New checks in the plugin check test gate the skill, its references and an example config.

Open question 7 (does the skill run the installer or print the command?): settled as "print the command first, ask, and run it only after the user says yes". Each installer command needs its own consent. The skill never runs a command the user has not seen. It also tells the user that they can run the command themselves. The plan records this answer in the epic table row 7.

Installer choice rule (the skill states it): Windows uses `install-windows.ps1`. macOS or Linux with `brew` on the path uses Homebrew. Other macOS or Linux uses `install.sh`. Linux packages, release archives and Go stay in the README; the skill links to them and does not run them.

Allowlist (the skill states it, one `section.key` entry per line in a fenced block with the info string `allowlist`; `*` stands for a user-chosen name):
- `agrouter.classifier_provider`, `agrouter.timeout`, `agrouter.routing_policy`, `agrouter.complexity_policy`
- `classifier.*.model`, `classifier.*.request_tokens`, `classifier.*.bytes_per_token`, `classifier.*.long_context`
- `cli.*.enabled`, `model.*.enabled`, `effort.*.enabled`

The allowlist has no `url` and no `api_key`. Enabling or disabling a catalog entry is the only catalog change the skill makes.

## Context
- Files involved: `plugin/skills/agrouter-setup/SKILL.md` (placeholder now), new `plugin/skills/agrouter-setup/references/*`, `cmd/agrouter/plugin_test.go`, `README.md` (the "Plugin" section says `agrouter-setup` is a placeholder), `CLAUDE.md` and `AGENTS.md` (full separate copies, update both), `docs/backlog/ship-skill-for-agrouter-install-and-use.md`, `docs/backlog/README.md`, the epic `docs/designs/completed/20261217-fix-the-claude-usage-probe-and-ship-an-agrouter-skill.md` (row 7).
- Related patterns: Story 3 helpers in `plugin_test.go` (`skillTexts`, `codeSpanFlags`, `helpListsFlag`, `readmeAnchors`, `namedSkills`, `requiredSkillHeadings`, `missingSkillSections`) are tied to the `agrouter` skill folder now. Task 1 generalizes them to every skill folder. `config.Load(config.Sources{Embedded, LocalPath})` loads a local layer over a base. `pkg/config/config_test.go` has a synthetic `baseConfig` fixture to copy in style (the test package differs, so write a small own copy).
- `--print-config` JSON (README "Print the config"): `classifier_provider`, `timeout`, policies, `classifier`, `api_key_set`, `clis[].models[].efforts`, `config_files[]`.
- Word rules for the writer (same as Story 3): `TestPlugin_NoCatalogNames` matches whole words, case-insensitively, including the CLI names, model aliases and the effort levels `low`, `medium`, `high`, `xhigh`, `max`, `ultra`. Do not use those words, even as prose. Use "strong", "small", "at most". Put a flag in backticks only when `--help` lists it.
- Key rule for the writer: `keyAssignPattern` matches `api_key` followed by `=` and any text, even `...`. Write the key name only in words, never as an assignment, in the skill, in references and in the example config. Do not write a url value.
- Dependencies: Stories 3 and 5 are merged. No new Go dependency.
- Side findings rule: fix a small issue in scope now. Record any other real issue as one file in `docs/backlog/` plus a line in `docs/backlog/README.md`. Do not fix it here.

## Development Approach
- **Testing approach**: TDD for the check tests. Task 1 generalizes the checks so they pass on both existing skills. Task 2 adds the example config and its checks. Task 3 adds the skill, the headings and the allowlist check together. The suite is green at every task boundary.
- Complete each task fully before moving to the next.
- Skill text is plain and short. Long facts go in `references/`. The skill stays under the line limit.
- **CRITICAL: every task MUST include new/updated tests**
- **CRITICAL: all tests must pass before starting next task**
- **Rule for every task: a test uses its own new folder from `mktemp -d` (in Go, `t.TempDir()` or an equivalent new folder) and never deletes or writes the autopilot state folder, a flow file or another worktree.** Checks that read repository files only read them. The config load check copies the example into its own new folder and loads it from there. Tests set `AGROUTER_CONFIG_DIR` to their own new folder.

## Safety rules for every task (autopilot)
- Run each test or smoke test with your own folder: make it with `mktemp -d`, keep it in a variable with a new name (for example `TMP_STATE`) and use it inside one shell call.
- Never delete or write the live autopilot state folder (`~/.local/state/autopilot`), a flow file, the state mirror or the worktree of another story.
- Never run `rm` on this worktree, the state root or the mirror, or on `AUTOPILOT_STATE_DIR` or another variable that the runner set.

## Implementation Steps

### Task 1: Generalize the skill checks to every skill folder

**Files:**
- Modify: `cmd/agrouter/plugin_test.go`

- [x] note: `TestPlugin_SkillsResolveAndHaveFrontMatter` already covers both skills; leave it as is. Task 1 only generalizes the five checks named in the next item
- [x] replace the fixed `skillDir`/`skillFilePath` constants and the single `maxSkillLines` use: add a helper that lists each folder under `plugin/skills/` and returns, per skill, its `SKILL.md` and every file under its `references/` (the folder may be absent); keep the line limit per skill
- [x] run the flag check, the anchor check, the skill-name check, the reference-link check and the size check once per skill (table-driven over the skills, subtest per skill name); the no-catalog-name and no-key checks already walk all of `plugin/`
- [x] widen `referenceLinkPattern` so it matches every link into `references/` (not only `references/*.md`, for example `references/example-config.ini`); the check resolves each target file under the skill folder; add a synthetic test that a link to a missing `.ini` file fails
- [x] installer exemption for the flag check: the Homebrew command `brew install --cask agrouter` holds `--cask`, which `--help` does not list. The flag check skips only fenced blocks whose info string is `installer`; it still checks every other fence and every backtick span. Add synthetic tests: a flag in an `installer` block passes, the same flag in an `sh` block fails, and a block with the `installer` info string that holds a line other than the three known installer commands fails (so the exemption cannot hide other text)
- [x] make the required-headings table per skill: keep the `agrouter` rows; the `agrouter-setup` rows come in Task 3
- [x] confirm the checks pass on the placeholder `agrouter-setup` (no flags, links or headings required yet)
- [x] write tests: the existing synthetic matcher tests still pass; add a test that the helper finds both skills
- [x] run project test suite - must pass before task 2

### Task 2: Add the example config and its gating checks

**Files:**
- Create: `plugin/skills/agrouter-setup/references/example-config.ini`
- Modify: `cmd/agrouter/plugin_test.go`

- [x] write the example with synthetic names only (for example `alpha`, `alpha-large`, `lvl-one`), one entry per allowlist pattern: `[agrouter]` with the four keys, `[classifier.typesafe]` with `model`, `request_tokens`, `bytes_per_token`, `long_context`, `[cli.alpha]`, `[model.alpha-large]` and `[effort.alpha.lvl-one]` each with `enabled`; comments on their own lines; no `api_key` line, no url line, no catalog word
- [x] add a helper that parses INI text into the set of normalized keys (`agrouter.timeout`, `classifier.*.model`, `cli.*.enabled`, and so on), with the middle names replaced by `*`
- [x] add a helper that reads the allowlist from the skill text: the lines of the fenced block with the info string `allowlist`
- [x] add `TestPlugin_SetupExampleConfig`: copy the example into `<t.TempDir()>/.agrouter/config`; load it with `config.Load(config.Sources{Embedded: <synthetic base>, LocalPath: that path})`; require no error; assert no line starts with `api_key` or `url` (trimmed, case-insensitive)
- [x] the synthetic base in the test holds: `[agrouter]` timeout and both policies, `[classifier.typesafe]` url, model, request_tokens, bytes_per_token, and one CLI `alpha` with every key that `validate` requires (its `availability` or invocation keys, `exec_args`, `model_args`, `effort_args`, `prompt_args`; copy them from `baseConfig` in `pkg/config/config_test.go`). The base must define the catalog entries in full, because the example only sets `enabled`: a full `[model.alpha-large]` section (`cli`, `name`, and its `efforts` list) and a full `[effort.alpha.lvl-one]` section that matches that list. Do not rely on the example to create any entry
- [x] add a table-driven test of the two helpers with synthetic good and bad text (extra key, missing key, `url` line, `api_key` line, unknown section)
- [x] the key-set-equals-allowlist assertion needs the skill block, so it is added in Task 3
- [x] run project test suite - must pass before task 3

### Task 3: Write the setup skill and its references

**Files:**
- Modify: `plugin/skills/agrouter-setup/SKILL.md`
- Create: `plugin/skills/agrouter-setup/references/install.md`
- Create: `plugin/skills/agrouter-setup/references/config-keys.md`
- Modify: `cmd/agrouter/plugin_test.go`

- [x] front matter: `name: agrouter-setup`, a description that says when to use it (install agrouter, configure it for this repository, place the key)
- [x] section "Install with consent": detect the OS and an existing install (`agrouter --version`); apply the installer choice rule from the Overview; print the exact command from the README; tell the user they may read the script first (link to the script path in the repository); ask; run it only after a clear yes; then run `agrouter --version`; if it is not found, tell the user to open a new terminal or add the install directory to `PATH`; `references/install.md` holds the three commands, the pin and install-directory variables, and links to the README Install anchors
- [x] put the three installer commands only in fenced blocks with the info string `installer` (in `SKILL.md` or `install.md`), so the Task 1 exemption covers `--cask`; never put an installer command in a backtick span or another fence
- [x] section "Catalog from `--print-config`": run `agrouter --print-config`; list enabled CLIs, models, efforts and the selected provider from the JSON; ask the user which CLIs, models and efforts the repository needs; the skill holds no catalog name; ask about the classifier provider and the request policies (`timeout`, `request_tokens`, `bytes_per_token`, `routing_policy`, `complexity_policy`); `references/config-keys.md` explains each allowed key and links to README "Classifier", "Request size" and "Configuration"
- [x] section "Key placement outside the chat": the key never enters the chat and never goes into `.agrouter/config` (that file is committed); tell the user to set `AGROUTER_CLASSIFIER_API_KEY` in their shell or to add the key to the global config `~/.config/agrouter/config` in their own editor; wording rule: name the key in words only ("the classifier key", "the key setting of the selected classifier section"); never write the assignment form `api_key` followed by `=`. For the global config, link to the README "Classifier" anchor, which shows the section and key, and do not copy its lines. The skill text may say `[classifier.<provider>]` next to the words "key setting", because that header holds no assignment and `keyAssignPattern` does not match it; it must not put the key name and `=` on one line. Add a synthetic test that this wording passes and that the assignment form fails; the skill checks only `api_key_set` from `--print-config`; if the user pastes a key, the skill stops, does not repeat or store it, and tells the user to rotate it
- [x] section "Diff before write": state the allowlist as the fenced `allowlist` block; write only those keys; build the new `.agrouter/config` text in a temp file (made with `mktemp`, never in the repository), run `diff` between the current `.agrouter/config` (or an empty file when none exists) and the temp file, show that diff and write only after the user agrees; the diff step writes nothing to the repository; the skill writes only to the path `.agrouter/config` and refuses any other target path; keep the user's other lines; never write `url` or the key; `references/config-keys.md` links to `references/example-config.ini`
- [x] section "Final check": run it only after the user agrees, because it needs the key and sends one classifier request; check `api_key_set` first; run `agrouter "<short prompt>"` in decision mode (never exec); show the JSON and explain it; point to the `agrouter` skill for next steps
- [x] flags only in backticks and only when `--help` lists them (`--version`, `--print-config`); no catalog word, no key assignment, no url value; skill under the line limit
- [x] add the required headings for `agrouter-setup` to the table: install and consent, catalog and `--print-config`, key and chat, diff and write, final and check (word sets, case-insensitive)
- [x] add the allowlist test: the skill text holds exactly one `allowlist` block and its set equals the normalized key set of the example config
- [x] add negative synthetic cases for the allowlist helper and test: an entry for `url` in any section, an entry for `api_key` in any section, a skill text with two `allowlist` blocks and a skill text with none must each fail
- [x] add a test that the skill text names `agrouter --version`, `agrouter --print-config` and the three installers (`brew`, `install.sh`, `install-windows.ps1`)
- [x] write tests for the new rows with a synthetic bad skill text that must fail
- [x] run the plugin check test - all checks pass
- [x] run project test suite - must pass before task 4

### Task 4: Backlog removal, README and project notes

**Files:**
- Delete: `docs/backlog/ship-skill-for-agrouter-install-and-use.md`
- Modify: `docs/backlog/README.md`, `README.md`, `CLAUDE.md`, `AGENTS.md`, `docs/designs/completed/20261217-fix-the-claude-usage-probe-and-ship-an-agrouter-skill.md`, `cmd/agrouter/plugin_test.go`

- [x] remove the backlog file and its line in `docs/backlog/README.md`; keep the other item
- [x] `README.md` "Plugin" section: the marketplace commands for both hosts are already there; keep them. The main change is the sentence near line 161 that calls `agrouter-setup` a placeholder: replace it with text that says `agrouter-setup` installs agrouter with consent, writes non-secret keys to `.agrouter/config` after a diff and never takes the key in chat
- [x] `CLAUDE.md` and `AGENTS.md`: add one note: when the install scripts, archive names, the README "Install" section or the config keys change, update `plugin/skills/agrouter-setup` and its example config in the same change; extend the plugin check test sentence with the new checks (setup headings, the allowlist, the example config loading); run `diff CLAUDE.md AGENTS.md` and keep both files equal for these lines; if other drift shows, record it as a backlog file and line, and do not fix it
- [x] the epic: record the answer to open question 7 in table row 7 (settled: print the command first, run it only after the user agrees)
- [x] `TestPlugin_ReadmeInstallCommandNamesMarketplace` already checks `/plugin install`; extend it (do not add a duplicate) so it also requires `/plugin marketplace add` and `codex plugin marketplace add`, and add a test that the README no longer calls `agrouter-setup` a placeholder; add a test that the backlog file is gone and `docs/backlog/README.md` has no link to it
- [x] run project test suite - must pass before task 5

### Task 5: Verify acceptance criteria

- [x] run `make test`; confirm it passes and `cmd/agrouter` coverage stays at 80%+
- [x] run `make lint` (golangci-lint v2.14.0); also run lint with `GOOS=linux`, `GOOS=darwin` and `--build-tags=eval`, as CLAUDE.md asks
- [x] verify the plugin check test covers: valid front matter, the five required headings, no catalog name, no key-like text, every named flag in `--help`, README anchors, the allowlist block, the example config load over a synthetic base, no `api_key` line and no url line, key set equal to the allowlist
- [x] scripted smoke check: run `make build`; make a new folder with `mktemp -d` (variable `TMP_REPO`), copy `plugin/skills/agrouter-setup/references/example-config.ini` to `$TMP_REPO/.agrouter/config` and set `AGROUTER_CONFIG_DIR` to another new `mktemp -d` folder; the example names synthetic entries, so first confirm what `agrouter --print-config` does with them (a config error exit 2 for names outside the real catalog is expected and is not a defect of the skill; record the real result). If it exits `0`, check the output has no key value. Record the result in the progress file as the first pass of the manual check (result: exit 2 for synthetic names, as expected; recorded in the progress file)
- [x] verify the backlog file and its README line are gone
- [x] move this plan to `docs/plans/completed/`

## Post-Completion
Manual check, not gating and not part of Done-when: run `agrouter-setup` in a clean `mktemp -d` repository in Claude Code and in Codex. Check that the written `.agrouter/config` is valid (`agrouter --print-config` exits `0`) and has no `api_key` line. Record the result in the plan progress file.
