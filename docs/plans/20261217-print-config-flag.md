# Print the configured catalog: the --print-config flag

## Overview
Add the flag `--print-config`. It works like `--version`: it prints one JSON object on stdout and exits 0. The JSON shows the merged config: classifier provider, policies, log dir, non-secret classifier keys, `api_key_set`, each CLI with its models and efforts, and the config files per layer. It never prints the key or the url. It sends no classifier request, runs no probe and needs no key.

## Settled open question 8
- Flag name: `--print-config`.
- Top-level JSON fields: `classifier_provider`, `timeout`, `routing_policy`, `complexity_policy`, `log_dir`, `classifier`, `api_key_set`, `clis`, `config_files`.
- `timeout` is a duration string, for example "30s".
- `classifier` holds `model`, `request_tokens`, `bytes_per_token` and `long_context`. `long_context` appears only where the provider supports it. It has no `url` and no `api_key`.
- `api_key_set` is true when the key resolves non-empty through the normal order: `--api-key`, then the env var, then config.
- `clis` is an array: enabled CLIs first in config order, then disabled CLIs in section order. Each item has `name`, `enabled`, and `models`. A model has `name`, `aliases` and `efforts`. A disabled CLI has `enabled` false and an empty `models` array.
- `config_files` is an array of `{layer, path, found}` for the global and local layers. The embedded layer has no file.
- The README documents these names.

## Context
- Files involved: `cmd/agrouter/flags.go` (flags, `command`, `parseArgs`), `cmd/agrouter/app.go` (`run`, `setup`), new `cmd/agrouter/printconfig.go`, `cmd/agrouter/app_test.go` (env helpers, `syntheticCLIs`), `cmd/agrouter/guard_test.go`, `pkg/config/config.go` (Config, Model, `DisabledCLIs`), `pkg/config/load.go` (`DefaultPaths`, `ResolveAPIKey`), `README.md` (usage option table near line 158, exit code table near line 742), `CLAUDE.md` and `AGENTS.md`.
- Related patterns: `--help` and `--version` return from `run` before any routing; config errors use `configError`; JSON structs live in `app.go`.
- Dependencies: none new.
- `AGENTS.md` and `CLAUDE.md` are separate files with the same content today. Update both.

## Development Approach
- **Testing approach**: Regular (code first, then tests)
- Complete each task fully before moving to the next.
- Names come only from the loaded config. Production code outside `pkg/config/defaults` adds no catalog name.
- Test rule for every task: a test uses its own new folder (`t.TempDir()`, the same as a fresh `mktemp -d`; manual checks use `mktemp -d`). A test never deletes or writes the autopilot state folder, a flow file or another worktree. Tests set `AGROUTER_CONFIG_DIR` to their own folder, so the real global config is never touched.
- **CRITICAL: every task MUST include new/updated tests**
- **CRITICAL: all tests must pass before starting next task**

## Safety rules for every task (autopilot)

- Run each test or smoke test with your own folder: make it with `mktemp -d`, keep it in a variable with a new name (for example `TMP_STATE`) and use it inside one shell call.
- Never delete or write the live autopilot state folder (`~/.local/state/autopilot`), a flow file, the state mirror or the worktree of another story.
- Never run `rm` on this worktree, the state root or the mirror, or on `AUTOPILOT_STATE_DIR` or another variable that the runner set.

## Implementation Steps

### Task 1: Parse the flag and reject conflicting input

**Files:**
- Modify: `cmd/agrouter/flags.go`
- Modify: `cmd/agrouter/flags_test.go`

- [x] add `PrintConfig bool` with `long:"print-config"` to `flagSet`, and `printConfig bool` to `command`
- [x] in `parseArgs`, after the version check, return a usage error when `--print-config` comes with exec, `--`, a positional prompt, `-p`/`--print`, `--prompt-file`, `--doc` or `--cli`; otherwise return `command{printConfig: true, req: req}`. Keep `req` in the returned command, so `--api-key` is not lost and `run` never reads a nil `cmd.req`
- [x] run this print-config check before `seen.check`, so the `--` error in decision mode names `--print-config` and not the generic `--` message of `seen.check`. Add a test that proves this order
- [x] keep `--api-key` allowed, because it changes `api_key_set`. Ignore `--verbose` with the flag (it has no effect, like `--version` ignores it). `--model`, `-m` and `--effort` keep their existing exit 2 with the hint to use the CLI's flag after `--`
- [x] add the flag line to the help text and the options
- [x] add a minimal branch in `run`, right after the version check: when `cmd.printConfig` is true, print a placeholder `{}` line and return 0, so a real run never falls through to `setup` and routing between Task 1 and Task 2. Task 2 replaces the placeholder
- [x] write table-driven tests: the bare flag parses and keeps `req` (with `--api-key` set, `cmd.req.APIKey` holds it); `--verbose` is ignored; each conflicting input gives an error that names the flag; `run` with the bare flag starts no routing
- [x] run project tests - must pass before task 2

### Task 2: Build and print the config JSON

**Files:**
- Modify: `cmd/agrouter/app.go`
- Create: `cmd/agrouter/printconfig.go`
- Create: `cmd/agrouter/printconfig_test.go`

- [x] extract `loadConfig(install bool)` from `setup` (optional install of defaults, resolve paths, `config.Load`, wrapped in `configError`) so both paths share it; `setup` calls it with `install` true and keeps its behavior
- [x] `--print-config` calls `loadConfig(false)`: it must not call `config.InstallDefaults` and must write no file, because the flag is read-only. So the global `found` shows the real state of the file. Add a test that checks the global config folder stays empty after the flag runs
- [x] in `run`, replace the Task 1 placeholder: call `loadConfig(false)`, build the JSON, print it on stdout (indented, HTML escaping off), return 0; a config error goes through `a.fail` (exit 2). Print it before the debug log and mirror-log start, so it creates no log
- [x] build the structs from `cfg` only: `cfg.Agrouter`, `cfg.Classifier` (use `classifier.SupportsLongContext` for `long_context`), `cfg.CLIs` with `cfg.Models` filtered by CLI, and `cfg.DisabledCLIs` as `enabled:false`; compute `api_key_set` with `config.ResolveAPIKey` (from `cmd.req.APIKey`, the env var and config); compute `config_files` from `config.DefaultPaths` plus a stat
- [x] order of `clis`: `cfg.CLIs` holds only enabled CLIs and `cfg.DisabledCLIs` is a separate name list. So list the enabled CLIs first, in the config order of `cfg.CLIs`, and then the disabled CLIs in the order of `cfg.DisabledCLIs`. State this order in the README
- [x] use the constants `config.LayerGlobal` and `config.LayerLocal` for the `layer` values; add no new string literals for them
- [x] never read `cfg.Classifier.URL` or the key value into the output struct
- [x] table-driven tests with a synthetic catalog (use `madeUpConfig`/`syntheticCLIs` style fixtures, own `t.TempDir()` for config and work dirs):
  - the output lists the synthetic CLIs, models, aliases and efforts
  - a disabled CLI shows `enabled:false`
  - no key gives `api_key_set` false; a key from config, env or `--api-key` gives true
  - a set key and a set url never appear in stdout
  - golden-style check: decode the output into a generic map and check that no `url` or `api_key` key exists at any depth, in addition to the "value never appears" check
  - the order of `clis` is enabled CLIs in config order, then disabled CLIs in `DisabledCLIs` order (use a synthetic config with at least two of each)
  - a config error gives exit 2 with the usual line
  - the fake classifier receives no request and no child runs
  - the flag writes no file: the global config folder stays empty
  - found and not-found config files show correctly, for the global layer and for the local layer (the global one can be not-found because the flag installs nothing)
  - the flag with a prompt, `exec`, `--`, `-p`, `--doc` or `--cli` gives exit 2 and an empty stdout
- [x] run `make test`, `make lint` and `go test ./cmd/agrouter -run Guard` - must pass before task 3

### Task 3: Verify acceptance criteria

- [ ] run `make test`
- [ ] run `make lint` (also `GOOS=linux` and `GOOS=darwin`, as CLAUDE.md says)
- [ ] check coverage for `cmd/agrouter` stays at 80% or more
- [ ] run `.bin/agrouter --print-config` once in a fresh `mktemp -d` work dir with `AGROUTER_CONFIG_DIR` set to another fresh `mktemp -d`, and check the output has no key and no url

### Task 4: Update documentation

**Files:**
- Modify: `README.md`
- Modify: `CLAUDE.md`
- Modify: `AGENTS.md`

- [ ] README: add `--print-config` to the options table, add a short section with an example output using synthetic names and the field list from this plan, and add it to the exit code table row for `0` and to the usage-error row for `2`
- [ ] README: say that it needs no key, sends no request and runs no probe
- [ ] CLAUDE.md and AGENTS.md: add `--print-config` to the stdout rule ("stdout carries only the decision JSON (and `--help`/`--version`/`--print-config`)"), and add it to the invocation rule as a flag that rejects a prompt, `exec` and `--`
- [ ] run `make test` and `make lint` once more

## Post-Completion
- No other issue found yet. If one appears while coding, add one file per item in `docs/backlog/` and do not fix it in this plan. Fix a small issue inside this scope now.
