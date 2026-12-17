# Fix the Claude usage probe and ship an agrouter skill

| | |
|---|---|
| Status | Not started. |
| Date | 2026-12-17 |
| Scope | `pkg/readiness` (Claude usage probe and quota evaluation), README readiness table, a read-only `--print-config` flag in `cmd/agrouter`, a new `plugin/` directory with two skills, two marketplace manifests at the repository root, and a CI check of the plugin files. |
| How it was made | The task came from the two items in `docs/backlog/`. ralphex --design ran in autopilot, so the agent made every decision without a user question. It read the code and the cc-stuff marketplace, and it ran one prompt-free `get_usage` read on a real Max account. |
| Next step | Each story in [Implementation stories](#6-implementation-stories) becomes its own plan in `docs/plans/`. The plan of a story settles its open questions. This file is in `docs/designs/` because the runner treats every file in `docs/plans/` as a plan. |

<!-- autopilot:steps -->
| Story | Title | Depends on | State | Plan | Branch | PR |
|---|---|---|---|---|---|---|
| 1 | Read the usage reply of any Claude plan | none | done | `docs/plans/20261217-read-the-usage-reply-of-any-claude-plan.md` | `feature/fix-the-claude-usage-probe-and-ship-an-agrouter-skill-1-read-the-usage-reply-of-any-claude-plan` | [#22](https://github.com/svtlv/agrouter/pull/22) |
| 2 | Plugin skeleton and marketplaces | none | done | `docs/plans/20261217-plugin-skeleton-and-marketplaces.md` | `feature/fix-the-claude-usage-probe-and-ship-an-agrouter-skill-2-plugin-skeleton-and-marketplaces` | [#21](https://github.com/svtlv/agrouter/pull/21) |
| 3 | The agrouter skill | 2, 5 | done | `docs/plans/20261217-story-3-the-agrouter-skill.md` | `feature/fix-the-claude-usage-probe-and-ship-an-agrouter-skill-3-the-agrouter-skill` | [#23](https://github.com/svtlv/agrouter/pull/23) |
| 4 | The agrouter-setup skill | 3, 5 | done | `docs/plans/20261217-story-4-the-agrouter-setup-skill.md` | `feature/fix-the-claude-usage-probe-and-ship-an-agrouter-skill-4-the-agrouter-setup-skill` | [#24](https://github.com/svtlv/agrouter/pull/24) |
| 5 | Print the configured catalog | none | done | `docs/plans/20261217-print-config-flag.md` | `feature/fix-the-claude-usage-probe-and-ship-an-agrouter-skill-5-print-the-configured-catalog` | [#20](https://github.com/svtlv/agrouter/pull/20) |
<!-- /autopilot:steps -->

## 1. Goal

Two backlog items become code. First, the Claude usage probe reads the quota reply of any subscription plan, so `exec claude` stops warning `availability unknown: not_reported` on plans that have no five-hour window. Second, the repository ships an agrouter plugin for the Claude Code and Codex marketplaces. Its skills explain agrouter, install it and write a repository config. The skills need a source for the configured catalog, so a small read-only `--print-config` flag is part of the work. Both backlog items remove their file and README line from `docs/backlog/` in the commit that implements them.

Every task of every story follows one rule: a test uses its own new folder from `mktemp -d`. It never deletes or writes the autopilot state folder, a flow file or another worktree.

### Non-goals

- No change to the classifier, to routing or to the Codex probe.
- The probe does not send a prompt and does not spend tokens.
- `--print-config` sends no classifier request, runs no probe, needs no key and never prints the key or the classifier url.
- No story needs a live Claude account. Fixtures are synthetic.
- The skills do not hardcode CLI, model or effort names; config owns them.
- The skills never ask for, print or write a real classifier API key.
- No generated skill copies: one skill file serves both hosts.
- No new Go dependency.

## 2. Today

**Probe.** `[cli.claude.availability.usage]` uses `transport = sdk-control-usage-v1` (`pkg/config/defaults/config`). `usageEvidence` in `pkg/readiness/control.go` reads a `get_usage` reply. It reports `not_reported` for the whole quota when `rate_limits` is null. It also reports `not_reported` for each of `five_hour` and `seven_day` that is missing or null, and it reads only `five_hour`, `seven_day` and `model_scoped`. `Evaluate` in `pkg/readiness/evaluate.go` needs both windows verified. Two rules there matter for this work. First, any `not_applicable` quota evidence with an account scope sets `quotaTally.notApplicable`, and then the whole quota is Available, even when another window is unknown. The code does not check the window name. Second, quota evidence with a window name other than `five_hour` or `weekly` gives `evidence_invalid`, which makes the whole option unknown.

**Measured reply.** On 2026-12-17 a prompt-free `get_usage` read on a Max account gave a non-null `rate_limits`. Its `five_hour` was null, its `seven_day` had a value, and its new `limits` array listed the active windows with `kind` and `group` (`weekly_all`, `weekly_scoped`). So the backlog guess is wrong for this account: `rate_limits` is not null. The cause is a null `five_hour`, which agrouter reads as "not reported". The reply has many other unnamed keys, so the code must not depend on them. The Ultra reply is not captured yet, and no story waits for it (see Story 1).

**Skill.** The repository has no skill, plugin or marketplace file. Install paths are Homebrew, `scripts/install.sh`, `scripts/install-windows.ps1`, packages, archives and `go install` (README). The config has layers: embedded, global `~/.config/agrouter/config`, local `.agrouter/config`, environment. `.agrouter/config` is committed in this repository, so a key must never go there. No agrouter command prints the configured catalog or the effective config today: `--help` lists flags only, the embedded catalog lives inside the binary, and the global config is a commented template. A decision run (`agrouter --verbose "<prompt>"`) needs a non-empty prompt and a classifier key, and it sends a real classifier request. The sibling repository cc-stuff already ships one plugin to both hosts: skills in `skills/`, two manifests (`.claude-plugin/plugin.json`, `.codex-plugin/plugin.json`), and two marketplace files (`.claude-plugin/marketplace.json`, `.agents/plugins/marketplace.json`).

## 3. Target architecture

```
get_usage reply ──▶ usageEvidence ──▶ window evidence ──▶ Evaluate ──▶ exec warning / block
 (any plan)          fixed windows =    available | unknown
                     authoritative;     | not_applicable (one window,
                     limits[] fills     or whole quota only with a
                     gaps; unmapped     positive signal)
                     kinds ignored

user ──▶ marketplace add ──▶ plugin/ ──▶ skill agrouter        (explain, decision vs exec)
 (Claude Code or Codex)                └▶ skill agrouter-setup  (install, write .agrouter/config)
                                              │
                                              ├─▶ install.sh / install-windows.ps1 / brew
                                              ├─▶ agrouter --print-config  (configured catalog, no key, no request)
                                              └─▶ agrouter --help, README (flags and policy text)
```
**Note:** The top row is the probe fix. Fixed windows come first, `limits` fills gaps, and a reply that cannot prove "no windows" stays "not reported". The bottom rows are the skill: one plugin directory serves both hosts. It calls the existing installers and reads the configured catalog from `--print-config`, which costs nothing.

## 4. Components

| Component | Change | Owns |
|---|---|---|
| `pkg/readiness/control.go` | Changed: read the fixed windows and `limits` with the precedence rule of Story 1. A null fixed window that the reply shows as absent for the plan is `not_applicable` for that window only. An unmapped `limits` kind is ignored, so it never makes evidence with a new window name. | The mapping from a Claude reply to evidence |
| `pkg/readiness/readiness.go`, `evaluate.go` | Changed: no new reason (a reply with no readable window stays `not_reported`; a later story can add `no_subscription_windows` when a real signal is captured). `not_applicable` evidence with a window name verifies that window only; only evidence with no window name sets the whole-quota shortcut. | Reason codes and window rules |
| `pkg/readiness/testdata/control/` | New synthetic fixtures built from the measured Max shape: five-hour null, weekly only, `limits` only, conflict between sources, unmapped kind, unproven no windows, `rate_limits` null with `rate_limits_available` true | Probe fixtures |
| `README.md` readiness table | Changed: a prose table of each new case, with its meaning for `unknown = allow` and `unknown = block`; no new reason row | User-facing reason list |
| `cmd/agrouter` (`--print-config`) | New: a read-only flag that loads and validates the config layers and prints the configured catalog and policies as JSON on stdout | The skills' source for CLI, model and effort lists |
| `plugin/` | New: `.claude-plugin/plugin.json`, `.codex-plugin/plugin.json`, `skills/agrouter/`, `skills/agrouter-setup/` | The skill text and its references |
| `.claude-plugin/marketplace.json`, `.agents/plugins/marketplace.json` | New: one entry each, pointing to `./plugin` | Marketplace listing |
| Plugin check test | New: a Go test (and a CI step if needed) that validates the manifests, the skill front matter, the required sections of each skill, that both manifests agree, that skill text holds no catalog names or keys, that each flag a skill names exists in `--help`, and that the example config loads through `pkg/config` | The plugin file rules and the deterministic skill checks |
| `docs/backlog/` | Each of the two files and its README line is removed in the commit that implements it | Backlog index |

## 5. Security

The probe stays prompt-free: it sends only control reads. Evidence keeps controlled reason codes, never raw reply text. New reason codes are fixed strings. The probe fails closed: a reply that cannot prove "this plan has no subscription windows" is `not_reported`, never `not_applicable`, so a partial or truncated reply cannot pass `unknown = block` as unlimited.

`--print-config` prints only whether a key is set (`api_key_set`), never the key and never the classifier url. A test sets a synthetic key and url and checks that neither appears in the output.

The skills touch secrets, so they follow strict rules. They never ask the user to paste the classifier key into the chat. They tell the user to set `AGROUTER_CLASSIFIER_API_KEY` or edit the global config, which agrouter creates with user-only permissions. They write only non-secret keys to `.agrouter/config`, and they check that no `api_key` line is present before they finish. The install step uses only the existing installers, which verify SHA-256 checksums. The skill shows the install command and runs it only after the user agrees. A test scans the skill files for key-like text and for catalog names.

Test rule for all stories: a test uses its own new folder from `mktemp -d`. It never deletes or writes the autopilot state folder, a flow file or another worktree.

## 6. Implementation stories

Story 1 ships alone and turns the probe fix on at once. Story 5 adds the read-only `--print-config` flag that the skills use. Stories 2, 3 and 4 ship the plugin in order: the skeleton, then the use skill, then the setup skill. The plugin is live for users only when the repository is public on the default branch and a user adds the marketplace. Only Stories 1 and 5 change agrouter's runtime.

```
1 probe reads any plan

2 plugin skeleton ──▶ 3 agrouter skill ──▶ 4 agrouter-setup skill
                          ▲                      ▲
5 print-config flag ──────┴──────────────────────┘
```
**Note:** Story 1 runs in parallel with the rest. Stories 2 and 5 run in parallel. Story 3 needs both of them, and Story 4 needs Story 3 and Story 5. Story 4 comes last and removes the skill backlog item.

### Story 1 — Read the usage reply of any Claude plan
**Depends on:** none

- Do not wait for a live account. Build every fixture by hand as synthetic jsonl, from the Max reply shape measured on 2026-12-17, with invented values and no account data. A capture of the Ultra reply is an optional manual step that does not gate this story (see open question 9).
- Source rule. The fixed windows `five_hour` and `seven_day` and the `model_scoped` array stay the authoritative source: when a fixed window is present and not null, it gives the evidence for that window. `limits` is read only for a window whose fixed source is null or absent. A `limits` entry that maps to a window (by its measured `kind` and `group`, for example `weekly_all` to the weekly window and `weekly_scoped` to a model-scoped weekly window) fills that gap. Each window and scope gets one evidence entry, so one window is never counted twice. If both sources describe the same window and their statuses differ, that window is unknown with `evidence_invalid`: never a block and never available.
- Unmapped kinds. A `limits` kind that the code does not map is ignored, as the code ignores all other reply keys today. It never makes evidence with a new window name, because `Evaluate` would turn that into `evidence_invalid` for the whole option. A reply with an unmapped kind never proves "no windows" (see the next rule), so a new kind from Claude cannot make a plan look unlimited.
- Window rule. A fixed window that is null while another window of the reply has a value is `not_applicable` for that window only. `Evaluate` is changed so that this evidence verifies only its own window. Only `not_applicable` evidence with no window name sets the whole-quota shortcut.
- Fail-closed rule for `no_subscription_windows`. The reply gives the whole-quota `not_applicable` evidence with this reason only when all of these hold: `subscription_type` is not null, `rate_limits_available` is true, `rate_limits` is not null, both fixed windows are null, `limits` is present as an empty array (absent or null does not count), `model_scoped` is present and empty, no unmapped kind exists, and the reply carries the positive signal that open question 2 settles. Any other reply with no readable window, including a `rate_limits` of null with `rate_limits_available` true (the case the original backlog item suspects for Ultra), is `not_reported`, so it warns under `unknown = allow` and exits `2` under `unknown = block`. If the plan finds no positive signal in the measured shape, it ships without the `no_subscription_windows` reason, and this rule leaves every such reply as `not_reported`.
- Add synthetic fixtures for: the Max shape (five-hour null, weekly set), weekly only in `limits`, a conflict between the two sources, an unmapped kind beside verified fixed windows, an unmapped kind with no readable window, a proven no-windows reply, an unproven no-windows reply (`limits` absent, `limits` null and a missing marker key, one case each), and `rate_limits` null with `rate_limits_available` true. Keep the existing fixtures passing, including those with `"limits":[]`.
- Update the README reason table with each case and its effect under `unknown = allow` and `unknown = block`. Remove `docs/backlog/claude-usage-probe-not-reported-on-some-plans.md` and its README line. If the Ultra reply is still not captured, add one backlog item in `docs/backlog/` (with its README line) that asks for the capture, so the Ultra part of the old item is not lost.
- **Done when:** the Max-shaped fixture gives no `not_reported` warning, every unproven fixture still gives `not_reported` and exits `2` under `unknown = block`, the conflict and unmapped-kind fixtures behave as the rules above say, `make test` and `make lint` pass, and the old backlog file and its README line are gone.

### Story 2 — Plugin skeleton and marketplaces
**Depends on:** none

- Add `plugin/` with a Claude manifest and a Codex manifest. Both use the same name, version and `skills` path, as in cc-stuff.
- Add the two marketplace files at the repository root, each with one `agrouter` entry that points to `./plugin`.
- Add two placeholder skill folders with valid front matter (`name`, `description`).
- Add a plugin check test: both manifests parse and agree, the marketplace paths exist, each skill has front matter, and no skill file holds a catalog name from the embedded config or a key-like string.
- Make sure release archives and packages do not include `plugin/` by accident, and that `.gitattributes` keeps LF.
- **Done when:** `/plugin marketplace add` on a local clone lists the agrouter plugin, the check test passes on all three CI systems, and the release snapshot is unchanged.

### Story 3 — The agrouter skill
**Depends on:** 2, 5

- Write `agrouter` as a human input loop. It first asks what the user wants, then explains decision mode and exec mode, staged routing, the readiness checks and the exit codes.
- It reads the installed `agrouter --help` and the README for facts and does not copy catalog names. It shows the user's configured routing (enabled CLIs, models, efforts, policies, and whether a key is set) with `agrouter --print-config` when agrouter is installed. This costs nothing and needs no key. It shows what is configured, not a routing decision.
- A real decision (`agrouter "<prompt>"` or `--verbose`) needs a non-empty prompt and a classifier key, and it sends one classifier request. The skill runs it only when the user asks for it and agrees, and it says so first.
- It sends the user to `agrouter-setup` when agrouter is missing or has no config.
- Keep long facts in `references/` files that point to README sections, so the skill stays short.
- Gating checks, all in the plugin check test and all deterministic: the skill front matter is valid; the skill holds the required section headings (when to use, decision mode and exec mode, staged routing, readiness, exit codes, configured routing, missing install); no catalog name and no key-like text appears in the skill or its references; each agrouter flag that the skill or its references name is present in the `--help` output; each README anchor the references point to exists.
- Manual check, not gating and not part of Done-when: run the skill in Claude Code and in Codex and ask "what does exec do". Record the result in the plan progress file.
- **Done when:** the plugin check test passes with the checks above, and `make test` and `make lint` pass.

### Story 4 — The agrouter-setup skill
**Depends on:** 3, 5

- Write `agrouter-setup`: detect the OS and an existing install, pick the right installer (Homebrew, `install.sh`, `install-windows.ps1`), ask before it runs one, then check `agrouter --version`.
- Ask the user which CLIs, models, efforts, classifier provider and request policies the repository needs. The lists of CLIs, models and efforts come from `agrouter --print-config` (Story 5), which reads the merged config, so the skill holds no catalog name. The skill writes only non-secret keys to `.agrouter/config` and shows the diff before it writes.
- Tell the user how to place the key (environment variable or global config) without the key passing through the chat. Run a decision-mode check at the end only after the user agrees, because it needs the key and sends one classifier request.
- Add README text that names the marketplace commands for both hosts, and a CLAUDE.md and AGENTS.md note on keeping skills and install docs in sync.
- Keep an example `.agrouter/config` in `references/`. It lists the only keys the skill may write, with synthetic names (explicit fixture values, not catalog names), and it has no `api_key` line.
- Remove `docs/backlog/ship-skill-for-agrouter-install-and-use.md` and its README line.
- Gating checks, all in the plugin check test, in its own new folder from `mktemp -d`: the front matter is valid; the skill holds the required section headings (install with consent, catalog from `--print-config`, key placement outside the chat, diff before write, final check); no catalog name and no key-like text appears in the skill or its references; each flag the skill names is present in the `--help` output; the example config loads through `pkg/config` as a local layer over a synthetic base catalog without error, holds no `api_key` line and no url line, and its key set equals the allowlist that the skill text states.
- Manual check, not gating and not part of Done-when: run the skill in a clean `mktemp -d` repository in Claude Code and in Codex, and check that the written `.agrouter/config` is valid and has no `api_key` line. Record the result in the plan progress file.
- **Done when:** the plugin check test passes with the checks above, `make test` and `make lint` pass, and the backlog file and its README line are gone.

### Story 5 — Print the configured catalog
**Depends on:** none

- Add a flag `--print-config` (the plan settles the final name, see open question 8). It works like `--help` and `--version`: it prints one JSON object on stdout and exits `0`. It rejects a prompt, `exec` and `--` with a usage error (exit `2`).
- It loads and validates the config layers like any other mode, so a config error is exit `2` with the usual line. It sends no classifier request, runs no probe and needs no key.
- The JSON holds: the selected `classifier_provider`, `timeout`, `routing_policy`, `complexity_policy`, `log_dir`, the selected classifier section's non-secret request keys, `api_key_set` (a boolean), each CLI with its enabled state, its models (name and aliases) and their efforts, and the config files found per layer. It never holds the key or the url value.
- Names come only from the loaded config. Production code outside `pkg/config/defaults` adds no catalog name, and `cmd/agrouter/guard_test.go` keeps passing.
- Table-driven tests use a synthetic config: the output lists the synthetic catalog, a disabled CLI shows as disabled, a missing key shows `api_key_set` false, a set key and a set url never appear in the output, and the flag with a prompt, `exec` or `--` is exit `2`. Each test uses its own new folder from `mktemp -d`.
- Document the flag in the README, and add its stdout to the CLAUDE.md rule that lists what stdout may carry.
- **Done when:** the tests above pass, `make test` and `make lint` pass, and the README and CLAUDE.md name the flag.

## 7. Open questions, settled per story

The plan of each story settles the questions of its rows and records the answer. The defaults are proposals, not decisions.

| # | Story | Question | Proposed default |
|---|---|---|---|
| 1 | 1 | Which `limits` kind values map to the five-hour and weekly windows, and what do Pro, Team and Enterprise replies look like? | Map only the kinds measured on Max (`weekly_all`, `weekly_scoped`). An unmapped kind is ignored and blocks the `no_subscription_windows` claim. Use synthetic fixtures. |
| 2 | 1 | What positive signal in a reply proves "this plan has no subscription windows", beyond empty windows and an empty `limits` array? | None is known. If the measured shape shows none, ship without `no_subscription_windows`, and every such reply stays `not_reported`. |
| 3 | 1 | Does `no_subscription_windows` block under `unknown = block`? | No, when it is proven by the fail-closed rule: it is `not_applicable` for the quota. An unproven reply is `not_reported` and does block. |
| 4 | 2 | Is the plugin directory `plugin/` or `skills/` at the root? | `plugin/`, to keep Go and skill files apart. |
| 5 | 2 | Does the plugin version follow the release tag? | No automatic link yet; the check test only requires both manifests to agree. |
| 6 | 3 | Should the skills read facts from the README or from `agrouter --help`? | Settled in Story 3: help for flags, README for policy text; both through references. The check test verifies each named flag against `--help` and each README anchor. |
| 7 | 4 | Does the skill run the installer itself or print the command? | Settled in Story 4: print the command first, run it only after the user agrees. |
| 8 | 5 | What are the final flag name and JSON field names of `--print-config`? | `--print-config`; fields as listed in Story 5; the plan documents them in the README. |
| 9 | 1 | What does the real Ultra `get_usage` reply look like (is `rate_limits` null with `rate_limits_available` true)? | Unknown. A manual prompt-free read on an Ultra account may answer it later. It does not gate any story; until then that shape is `not_reported`. |

## 8. Decision log

| Decision | Alternatives considered | Why | Decided by |
|---|---|---|---|
| Treat a null window as "not applicable" when the plan has other windows, not as unknown | Keep `not_reported`; ignore the window | The Max reply has a null `five_hour` and a valid weekly window. Unknown there gave a warning on every call. | agent |
| Read the `limits` array as well as the fixed windows | Fixed windows only | The real reply lists active windows there; fixed names may change by plan. | agent |
| New reason `no_subscription_windows` | Reuse `not_reported` | The backlog asks for a separate reason with README meaning. | agent |
| One plugin, two skills (`agrouter`, `agrouter-setup`) | One skill with a setup branch | The backlog names both entry points. Setup has side effects, use does not. | agent |
| One shared skill file for both hosts, two manifests | Per-host copies generated in CI | cc-stuff proves one `skills/` folder works for both hosts. No generator to maintain. | agent |
| The skill never receives the classifier key; it writes no secret to `.agrouter/config` | Ask for the key and write it | `.agrouter/config` is committed here, and chat text goes to a model provider. | agent |
| Five stories: probe, skeleton, use skill, setup skill, `--print-config` flag | One story per backlog item | Each story fits one plan and one pull request. The probe is independent of the skill. The flag gives the skills a catalog source and is independent of both. | agent |
| Fixed windows are authoritative; `limits` fills only gaps; a conflict is unknown | Prefer `limits`; sum both; take the stricter source | The fixed windows are what fixtures pin today. Summing double-counts one window. A wrong block is an exit `127`, so a conflict must not block. | agent |
| Ignore unmapped `limits` kinds, and never let one prove "no windows" | Treat each as an unknown window | `Evaluate` makes any new window name `evidence_invalid` for the whole option, so a new kind would warn on every call. Ignoring matches how the code treats all other reply keys. | agent |
| `no_subscription_windows` only with a proven shape; otherwise `not_reported` | Treat any reply with no windows as unlimited | A partial or truncated reply would pass `unknown = block` as unlimited. Fail closed keeps the old safe result. | agent |
| `not_applicable` with a window name verifies only that window | Keep the whole-quota shortcut for any `not_applicable` | The shortcut would hide an unknown weekly window behind a null five-hour window on Max. | agent |
| Fixtures are synthetic, built from the Max shape; the Ultra capture does not gate | Capture the Ultra reply first | Capture needs a live Ultra account and CLAUDE.md allows only synthetic jsonl. The unknown shape stays `not_reported`, which is safe. | agent |
| Add a read-only `--print-config` flag | Read the README; run a decision with `--verbose` | No command prints the catalog. A decision run needs a key and spends a classifier request. The embedded catalog is only in the binary. | agent |
| Done-when for skill stories uses deterministic checks; manual runs do not gate | Gate on manual runs of the skill | No autopilot plan, CI job or Go test can check an LLM run. File checks, a `--help` flag check and a config load check are repeatable. | agent |
