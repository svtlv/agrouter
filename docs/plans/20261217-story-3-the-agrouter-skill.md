# Story 3: The agrouter skill

## Overview
Replace the placeholder `plugin/skills/agrouter/SKILL.md` with a real skill. The skill is a human input loop. It asks what the user wants. It then explains decision mode, exec mode, staged routing, readiness checks and exit codes. It reads facts from `agrouter --help` and the README, and it holds no catalog names. It shows the configured routing with `agrouter --print-config`. It runs a real decision only after the user agrees. It sends the user to `agrouter-setup` when agrouter is missing or has no config. New deterministic checks in the plugin check test gate the skill and its references.

Open question 6 (README or `--help`?): settled as "help for flags, README for policy text". The skill tells the agent to run `agrouter --help` for flag facts. The `references/` files carry README policy text through README anchors. Both sources are reached through references. The test checks both: each named flag must be in the `--help` output, and each README anchor must exist.

## Context
- Files involved: `plugin/skills/agrouter/SKILL.md` (placeholder now), new `plugin/skills/agrouter/references/*.md`, `cmd/agrouter/plugin_test.go`, `README.md` (the "Plugin" section says both skills are placeholders), `CLAUDE.md` (plugin check test line).
- Related patterns: `plugin_test.go` helpers (`pluginTextFiles`, `catalogNamePattern`, `keyLike`, `skillFrontMatter`, `repoPath`). `run([]string{"--help"}, ...)` in `cmd/agrouter/main.go` gives the help text in-process (see `main_test.go`). `--print-config` is in the README section "Print the config". Exit codes are in the README section "Exit codes". Staged routing, exec readiness and exec fallback have their own README sections.
- Dependencies: Stories 2 and 5 are merged (plugin skeleton, `--print-config`). No new Go dependency.
- Side findings rule: fix small in-scope issues now. Record any other real issue as one file in `docs/backlog/` and add its line to `docs/backlog/README.md`. Do not fix it here.

## Development Approach
- **Testing approach**: TDD for the check tests. Task 1 adds every check that the placeholder skill passes. The heading check fails on the placeholder, so Task 3 adds it together with the skill headings. The suite is green at every task boundary.
- Complete each task fully before moving to the next.
- Skill text is plain, short and has no catalog name, no key and no url value. Long facts go in `references/`.
- Word rule for the writer: the existing `TestPlugin_NoCatalogNames` matches whole words, case-insensitively. It matches the CLI names, the model aliases and the effort levels `low`, `medium`, `high`, `xhigh`, `max` and `ultra`. Do not use these words in the skill, the references or the front matter, not even as ordinary prose ("high", "low", "max"). Do not name the host CLIs. Use other words, for example "strong", "small", "at most".
- Flag rule for the writer: put a flag in backticks only when `--help` lists it. Name a flag that is not an agrouter option (`--model`, `--effort`) in plain words or not at all, never in backticks.
- **CRITICAL: every task MUST include new/updated tests**
- **CRITICAL: all tests must pass before starting next task**
- **Rule for every task: a test uses its own new folder from `mktemp -d` (in Go, `t.TempDir()` or an equivalent new folder) and never deletes or writes the autopilot state folder, a flow file or another worktree.** The checks in this plan only read repository files. Any test that needs a scratch folder makes its own.

## Safety rules for every task (autopilot)

- Run each test or smoke test with your own folder: make it with `mktemp -d`, keep it in a variable with a new name (for example `TMP_STATE`) and use it inside one shell call.
- Never delete or write the live autopilot state folder (`~/.local/state/autopilot`), a flow file, the state mirror or the worktree of another story.
- Never run `rm` on this worktree, the state root or the mirror, or on `AUTOPILOT_STATE_DIR` or another variable that the runner set.

## Implementation Steps

### Task 1: Add the gating checks to the plugin check test

**Files:**
- Modify: `cmd/agrouter/plugin_test.go`

- [x] add a helper that reads the skill `plugin/skills/agrouter/SKILL.md` and every file under `plugin/skills/agrouter/references/`
- [x] add a flag check: collect each `--flag` token the skill and references name inside backticks; the regex skips a bare `--` and takes the whole token (`--[a-z][a-z0-9-]*`); match each flag as a whole token in the help output, so `--print` does not pass inside `--print-config`; keep the rule simple (no other exceptions)
- [x] the flag check gets the help text with `run([]string{"--help"}, ...)` in-process; set `AGROUTER_CONFIG_DIR` to `t.TempDir()` and use the same safe pattern as `main_test.go`, so the test never touches the real config, the log or the working directory
- [x] add an anchor check: collect each `README.md#anchor` link in the skill and in the references (so a skill link cannot rot); build GitHub-style slugs from the README headings; the slug builder skips fenced code blocks (README has `#` comment lines inside fences, for example near lines 58, 269 and 503) and adds the `-1`, `-2` suffix for duplicate headings; require every anchor to exist
- [x] add a skill-name check: every skill name the skill text names (for example `agrouter-setup`) has a folder under `plugin/skills/`
- [x] add a reference-file check: each link from the skill to `references/<file>` resolves to an existing file
- [x] add a size check: the skill body stays under a fixed line limit so long facts stay in references
- [x] confirm the existing no-catalog-name and no-key checks already cover the new files (they walk all of `plugin/`); add a table-driven test for the new matchers with synthetic good and bad text
- [x] run `go test ./cmd/agrouter -run TestPlugin` - the new checks must pass on the placeholder (it has no flags, links or skill names); the heading check is added in Task 3
- [x] run project test suite - must pass before task 2

### Task 2: Write the references

**Files:**
- Create: `plugin/skills/agrouter/references/modes-and-routing.md`
- Create: `plugin/skills/agrouter/references/readiness-and-exit-codes.md`
- Create: `plugin/skills/agrouter/references/configured-routing.md`

- [x] `modes-and-routing.md`: decision mode versus exec mode, the exec operand, staged routing (cli, model, effort), skipped stages; short text with links to the README sections "Usage", "Staged routing", "Exec fallback"
- [x] `readiness-and-exit-codes.md`: exec readiness checks (run only in exec, before routing, never in decision mode), the `unknown = block` policy, and the exit codes `0`, `2`, `127` and the child's code; link to the README sections "Exec readiness", "Availability checks", "Exit codes"
- [x] `configured-routing.md`: how to read the `--print-config` JSON fields (CLIs, models, efforts, policies, `api_key_set`), and that it shows what is configured, not a routing decision; link to "Print the config"
- [x] flags appear only in backticks and only when `--help` lists them; no catalog name, no key, no url value
- [x] run the plugin check test - reference checks (flags, anchors, names, keys) must pass
- [x] run project test suite - must pass before task 3

### Task 3: Write the skill

**Files:**
- Modify: `plugin/skills/agrouter/SKILL.md`

- [x] front matter: `name: agrouter`, a description that says when to use it (explain agrouter, show configured routing, run a routing decision)
- [x] section "When to use": start by asking the user what they want (explain, show configured routing, run a decision, or run exec)
- [x] sections "Decision mode and exec mode", "Staged routing", "Readiness", "Exit codes": each is short and points to its reference file; tell the agent to run `agrouter --help` for flags and not to copy flag tables
- [x] section "Configured routing": run `agrouter --print-config` when agrouter is installed; it costs nothing and needs no key; show enabled CLIs, models, efforts, policies and whether a key is set; say it is not a routing decision
- [x] rule inside the skill: run `agrouter "<prompt>"` or `--verbose` only when the user asks and agrees; say first that it needs a non-empty prompt and a classifier key and sends one classifier request; never run exec without the user's request; never ask for or print the key
- [x] section "Missing install": when `agrouter` is not on the path or `--print-config` shows no config, send the user to the `agrouter-setup` skill
- [x] add the heading check to `cmd/agrouter/plugin_test.go`: the skill holds headings for when to use, decision mode and exec mode, staged routing, readiness, exit codes, configured routing and missing install (case-insensitive match on a fixed list of heading words; table-driven, one row per required section, plus a synthetic bad text that must fail)
- [x] run the plugin check test - all checks must pass
- [x] run project test suite - must pass before task 4

### Task 4: Verify acceptance criteria

- [x] run `make test` and confirm it passes (make test passes, total coverage 97.3%)
- [x] run `make lint` (golangci-lint v2.14.0) and confirm it passes; `plugin_test.go` has no build tags, so also run lint with `GOOS=linux` and `GOOS=darwin` and with `--build-tags=eval` as CLAUDE.md asks, and record the results (0 issues for default, GOOS=linux, GOOS=darwin and --build-tags=eval)
- [x] verify the plugin check test covers: valid front matter, required headings, no catalog name, no key-like text, every named flag in `--help`, every README anchor present (skill and references), every named skill has a folder
- [x] verify coverage stays at 80%+ for `cmd/agrouter` (cmd/agrouter 97.4%)

### Task 5: Update documentation

- [ ] `README.md` "Plugin" section: change "The two skills in the plugin are placeholders" to say that `agrouter` explains and shows configured routing, and that `agrouter-setup` is still a placeholder
- [ ] `CLAUDE.md` and `AGENTS.md`: `AGENTS.md` is a separate full copy, so update both files; extend the plugin check test sentence (line 23 in each) with the new checks (headings, flags against `--help`, README anchors, skill names)
- [ ] the two copies have drifted: the `pkg/readiness/` layout line in `AGENTS.md` lacks the `not_applicable` and `get_usage` text that `CLAUDE.md` has; copy the `CLAUDE.md` line into `AGENTS.md` now (one line, small, in scope); if other drift shows in `diff CLAUDE.md AGENTS.md`, record it as a file in `docs/backlog/` and add its line to `docs/backlog/README.md`
- [ ] record the answer to open question 6 in the plan progress file and in the epic's open question table row 6 (Settled: help for flags, README for policy text, both through references)
- [ ] move this plan to `docs/plans/completed/`

## Post-Completion
Manual check, not gating and not part of Done-when: run the skill in Claude Code and in Codex, ask "what does exec do", and record the result in the plan progress file.
