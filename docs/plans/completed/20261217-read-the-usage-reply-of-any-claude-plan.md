# Read the usage reply of any Claude plan

## Overview
Fix the Claude usage probe so a Max-shaped reply (five_hour null, seven_day set, a `limits` array) gives no `not_reported` warning. Keep every unproven reply as `not_reported`, which exits 2 under `unknown = block`. Fixtures are synthetic jsonl built by hand from the Max shape measured on 2026-12-17, with invented values.

## Settled open questions
- Q1 (limits kinds): map only the measured kinds. `weekly_all` maps to the weekly window. `weekly_scoped` maps to a model-scoped weekly window, labeled by the entry's `display_name`; an entry with no label (empty after trim) is ignored as unmapped. Any other kind is ignored and counts as an unmapped kind. An ignored entry never makes evidence, never fills a gap and never cross-checks a window, so it can never change a verdict. Pro, Team and Enterprise replies are unknown. No fixture and no README text claims their shape.
- Q2 (positive signal for "no windows"): none is known in the measured shape. Decision: ship WITHOUT the `no_subscription_windows` reason. Every reply with no readable window stays `not_reported`. A later story can add the reason when a real signal is captured.
- Q3 (block policy): moot now, because the reason does not ship. Record the rule: if the reason ships later, it is not_applicable for the quota only when proven. An unproven reply stays `not_reported` and blocks under `unknown = block`.
- Q9 (Ultra reply): unknown. A reply with `rate_limits` null and `rate_limits_available` true stays `not_reported`. A backlog item asks for a manual prompt-free Ultra capture.
- Assumption to record in the code comment and README: a `limits` entry carries `kind`, `group`, `utilization`, `resets_at` and, for scoped entries, `display_name`. Only `kind` and `group` were measured. A `limits` entry with a missing `utilization` fills its window as unknown `not_reported`, and it does not cross-check a fixed window.

## Settled rules for the control probe
- Source rule: the fixed windows `five_hour` and `seven_day` and the `model_scoped` array are authoritative. When a fixed window is present and not null, it gives the evidence for that window. `limits` is read in two ways only: (a) to fill a window whose fixed source is null or absent, and (b) to cross-check a window whose fixed source is present, when a mapped `limits` entry with a `utilization` describes the same window. Each window and scope gets one evidence entry, so a window is never counted twice.
- Agreement and conflict: compare statuses only (not reasons). Equal statuses are agreement, including unknown against unknown; the fixed evidence stays as the one entry. Different statuses make that window unknown with `evidence_invalid`: never a block and never available. Two `limits` entries for one window or scope are compared in the same way.
- Window rule: a fixed window that is null or absent, while the other FIXED window has a non-null utilization, gives `not_applicable` evidence that carries that window name. A window filled from `limits` never makes the other window `not_applicable`: the measured proof is the Max shape (five_hour null with seven_day set), so a reply with both fixed windows null stays unproven. The evidence has an empty `Reason`: no new reason constant and no new README table row. The README text describes the case in prose.
- `limits_weekly_only` outcome: both fixed windows are null, weekly comes from `limits`, and five_hour stays unknown `not_reported`. The option is unknown `not_reported` (warning under `allow`, exit 2 under `block`), never available. If the weekly entry from `limits` is exhausted, the block still wins.
- Scoped match rule: a `weekly_scoped` entry matches a `model_scoped` entry when `strings.EqualFold` of their trimmed labels is true. A match is a cross-check. No match is a gap and fills a new model-scoped weekly evidence entry scoped to the `limits` label. This holds when `model_scoped` is absent, null or present and empty: the fixed source has no entry for that scope, so it is a fill and not a conflict.
- Fixed-window error handling stays as it is: a missing `rate_limits_available`, `subscription_type` or `rate_limits` key is `probe_malformed`, not `not_reported`.

## Context
- Files involved: `pkg/readiness/control.go` (`usageEvidence`, reply types), `pkg/readiness/evaluate.go` (`quotaTally.add`, `quota`), `pkg/readiness/helper.go` and `pkg/readiness/rpc.go` (they share `quotaTally.add`), `pkg/readiness/control_test.go`, `pkg/readiness/evaluate_test.go`, `pkg/readiness/helper_test.go`, `pkg/readiness/testdata/control/*.jsonl`, `README.md` (reason table near line 358, helper schema note near line 599), `CLAUDE.md`, `docs/backlog/` (README plus two item files), `cmd/agrouter` end-to-end tests for the `unknown = block` exit code.
- Related patterns: fixtures are synthetic jsonl replayed by a fake peer; table-driven tests with testify; no real CLI starts; reason codes are constants in `readiness.go`; comments lowercase except godoc.
- Current behavior: a null `five_hour` gives window evidence `not_reported`. `Evaluate` needs both windows verified. Any account-scope `not_applicable` evidence sets the whole-quota shortcut. A window name other than five_hour or weekly gives `evidence_invalid` for the whole option. A missing `rate_limits_available` key gives `probe_malformed`.
- Dependencies: none. No new Go dependency.

## Development Approach
- **Testing approach**: Regular (code first, then tests), with fixtures written together with each code change
- Complete each task fully before moving to the next
- Rule for every task: a test uses its own new folder from `mktemp -d` (in Go, `t.TempDir()` is allowed only where it creates a new folder, never a shared path). A test never deletes or writes the autopilot state folder, a flow file or another worktree.
- The settled rules above (source, agreement and conflict, window, scoped match) are the contract for Task 2 and Task 3.
- **CRITICAL: every task MUST include new/updated tests**
- **CRITICAL: all tests must pass before starting next task**

## Safety rules for every task (autopilot)

- Run each test or smoke test with your own folder: make it with `mktemp -d`, keep it in a variable with a new name (for example `TMP_STATE`) and use it inside one shell call.
- Never delete or write the live autopilot state folder (`~/.local/state/autopilot`), a flow file, the state mirror or the worktree of another story.
- Never run `rm` on this worktree, the state root or the mirror, or on `AUTOPILOT_STATE_DIR` or another variable that the runner set.

## Implementation Steps

### Task 1: Window-scoped not_applicable in Evaluate

`quotaTally.add` is shared by the control probe, the json-helper evidence and the rpc evidence. This task changes a contract: a `not_applicable` evidence that has a window name used to take the whole-quota shortcut (a helper entry with a `window` and no `models` is account-scope, so it set `notApplicable`) and now verifies only its own window.

**Files:**
- Modify: `pkg/readiness/evaluate.go`
- Modify: `pkg/readiness/evaluate_test.go`
- Modify: `pkg/readiness/helper_test.go`
- Modify: `README.md` (helper schema note near line 599)

- [x] in `quotaTally.add`, treat `not_applicable` evidence that has a window name as verifying only that window (`verified[window] = true`); keep `notApplicable = true` only for account-scope evidence with no window name
- [x] keep a not_applicable evidence with an unknown window name as `evidence_invalid` (existing branch in `quota`)
- [x] add table cases in `evaluate_test.go`: five_hour not_applicable plus weekly available gives Available; five_hour not_applicable plus weekly unknown gives unknown (no shortcut); no-window account not_applicable still gives Available; window-named not_applicable beside an exhausted weekly still blocks
- [x] add a json-helper test in `helper_test.go`: a quota entry `{"window": "five_hour", "status": "not_applicable"}` beside a weekly `unknown` entry no longer gives Available, and beside a weekly `available` entry gives Available; add one rpc-evidence case only if `rpc.go` can emit a window-named `not_applicable` (it emits account-scope `not_applicable` only, so assert that it still gives Available)
- [x] update the README helper schema note (near line 599): say that `not_applicable` with a `window` verifies that window only, and that `not_applicable` with no `window` means the whole quota does not apply
- [x] run `go test ./pkg/readiness` - must pass before task 2

### Task 2: Read `limits` and null windows in the control probe

**Files:**
- Modify: `pkg/readiness/control.go`
- Modify: `pkg/readiness/control_test.go`
- Create: synthetic fixtures in `pkg/readiness/testdata/control/` (each with invented values): `max_shape.jsonl` (five_hour null, seven_day set, `limits` lists weekly_all with the same status), `limits_weekly_only.jsonl` (both fixed windows null or absent, weekly from `limits`), `limits_conflict.jsonl` (fixed weekly available, `limits` weekly_all exhausted), `limits_unmapped_kind.jsonl` (unmapped kind beside verified fixed windows), `scoped_limits.jsonl` (weekly_scoped fills a model-scoped window, with `model_scoped` present and empty), `rate_limits_null_available.jsonl` (`rate_limits` null with `rate_limits_available` true), `no_windows_marker_missing.jsonl` (a missing `rate_limits_available` key)

**Files not created:** no separate jsonl for `limits` empty, absent, null or unmapped-only. They give the same result as `missing_windows.jsonl`, so one table-driven case builds each reply inline.

- [x] add `Limits []limitEntry` to `rateLimits` (fields `kind`, `group`, `utilization`, `resets_at`, `display_name`); read only these; ignore every other key. Unmapped entries are dropped before any evidence is built
- [x] window rule: apply the settled window rule (empty `Reason`, window name set, only a non-null fixed utilization on the other window proves it)
- [x] source rule: fill a null or absent window from the mapped `limits` entry (`weekly_all` to weekly; `weekly_scoped` to a model-scoped weekly entry). Never add a second evidence entry for one window or scope
- [x] agreement and conflict: cross-check a present fixed window against a mapped `limits` entry with the settled status comparison; a difference gives that window unknown with `evidence_invalid`
- [x] scoped match: compare trimmed labels with `strings.EqualFold`; no match fills a new scoped entry, also when `model_scoped` is empty
- [x] unmapped kinds: ignore them; they make no evidence. A reply with only unmapped kinds and no readable window stays `not_reported`
- [x] do NOT add a `no_subscription_windows` reason; every reply with no readable window stays `not_reported` (Q2)
- [x] add `TestControl_Evidence` cases: `max_shape` (five_hour `not_applicable` with empty reason, weekly available, auth available), `limits_unmapped_kind`, `scoped_limits`, and `limits_weekly_only` (five_hour unknown `not_reported`, weekly available from `limits`)
- [x] add `TestControl_Unknown` cases: `limits_conflict` (`evidence_invalid`), `rate_limits_null_available` (`not_reported`), `no_windows_marker_missing` (`probe_malformed`, because `usageEvidence` rejects a missing `rate_limits_available` key), and one table-driven case that builds the `missing_windows` reply inline with `limits` empty, absent, null and holding only an unmapped kind (all `not_reported`); write each inline reply into a new `t.TempDir()` folder (note: `limits_conflict` and `rate_limits_null_available` sit in `TestControl_Evidence`, because their quota evidence is not a single entry or their defaults are verified; the inline no-readable-window cases sit in `TestControl_NoReadableWindow`)
- [x] add a case with `model_scoped` present and non-empty plus a case-different `weekly_scoped` label to prove the cross-check path (agreement keeps one entry; a different status gives `evidence_invalid`)
- [x] confirm the existing fixtures (including `"limits":[]`, `missing_windows`, `model_scoped`) still pass unchanged
- [x] run `go test ./pkg/readiness` - must pass before task 3

### Task 3: End-to-end exit codes for the new fixtures

**Files:**
- Modify: `cmd/agrouter/app_test.go` (or the existing readiness end-to-end test file)

- [x] add a case where the Max-shaped reply gives no `not_reported` warning on stderr under `unknown = allow`
- [x] add cases where each unproven reply (`rate_limits_null_available`, `limits_weekly_only`, and one inline `missing_windows` reply with `limits` absent) gives the `not_reported` warning under `allow` and exit 2 with `availability unverified` under `unknown = block`
- [x] add a case for `no_windows_marker_missing`: it gives the `probe_malformed` warning under `allow` (not `not_reported`) and exit 2 under `block`
- [x] add a case where the conflict fixture gives unknown `evidence_invalid`: a warning under `allow` and the run continues, exit 2 with `availability unverified` under `block`; assert that it is not exit 127 and not available
- [x] add a case where `limits_unmapped_kind` gives no warning (the fixed windows verify the option), to prove an unmapped kind changes nothing
- [x] run `make test` - must pass before task 4

### Task 4: README, backlog cleanup and Ultra backlog item

**Files:**
- Modify: `README.md`
- Delete: `docs/backlog/claude-usage-probe-not-reported-on-some-plans.md`
- Create: `docs/backlog/capture-the-ultra-usage-reply.md`
- Modify: `docs/backlog/README.md`

- [x] README reason table and prose: describe each case and its effect under `unknown = allow` and `unknown = block`: a null window beside a valid window (not applicable for that window, empty reason, no new table row), `limits` filling a gap, a source conflict (`evidence_invalid`), an unmapped kind (ignored), and a reply with no readable window (`not_reported`, blocks under `block`). The README must describe only the measured Max shape and the rules; it must not claim Pro, Team or Enterprise behavior
- [x] remove the old backlog file and its README line
- [x] add one backlog item that follows the `workflow:backlog` format: front matter `worth: yes`, `where: pkg/readiness/control.go`, `added: 2026-12-17`, then a title and body. It asks for a manual prompt-free read of the Ultra `get_usage` reply and says to add `no_subscription_windows` only if a real positive signal appears; it must not hold account data
- [x] add its README line under the `## worth: yes` heading of `docs/backlog/README.md`, in the same format as the other lines
- [x] run `make test` - must pass before task 5

### Task 5: Verify acceptance criteria

- [x] run `make test`
- [x] run `make lint` (golangci-lint v2.14.0); also check `GOOS=linux` and `GOOS=darwin`, and run `golangci-lint run --build-tags=eval` (CLAUDE.md asks for it)
- [x] verify coverage of `pkg/readiness` stays at 80%+
- [x] confirm `cmd/agrouter/guard_test.go` still passes (no catalog names in production code)
- [x] confirm the old backlog file and its README line are gone

### Task 6: Update documentation

- [x] update CLAUDE.md unconditionally: the readiness text must say that `not_applicable` evidence with a window name verifies only that window and that only account-scope `not_applicable` evidence (no window name) skips the windows. CLAUDE.md has no such sentence today, so add it to the `pkg/readiness` layout line or to the readiness rule. Also state that the Claude `get_usage` reply reads `limits` as a gap filler and cross-check
- [x] do not hand-edit the epic's Story 1 state row in `docs/designs/completed/20261217-fix-the-claude-usage-probe-and-ship-an-agrouter-skill.md`: it is a row of the `<!-- autopilot:steps -->` table and the runner manages it. The settled answers to questions 1, 2, 3 and 9 stay recorded in this plan

## Post-Completion
- Manual, not gating: a prompt-free `get_usage` read on an Ultra account, and Pro, Team and Enterprise reads, to learn their real shapes. Do not commit account data.
