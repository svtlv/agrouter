# agrouter

agrouter picks the coding-agent CLI, model and reasoning effort for a prompt by asking a routing classifier (TypeSafe's Jev by default, or OpenAI's Decisions API), from a catalog of Claude Code and Codex options (and any other CLI described in config). Cheap models get trivial work, strong ones get hard work, per call, and the caller never needs to know each CLI's flags.

It has two modes:

- **Decision** (default): print the choice, project complexity and per-stage confidence as one JSON line. Add `--verbose` for the argv and other details when the caller launches the CLI itself.
- **Exec** (`agrouter exec [<cli>]`): route (within the named CLI, when one is given), add the chosen model and effort through config, append the CLI's own arguments given after `--` unchanged, and run it. A model or effort set in those native arguments is honored and not routed.

## Install

Exec mode needs the chosen CLI (`claude`, `codex`) on `PATH`; otherwise agrouter exits `127` before routing.

### Homebrew (macOS and Linux)

Tap the repository and install the cask:

```sh
brew tap svtlv/agrouter https://github.com/svtlv/agrouter.git
brew install --cask agrouter
agrouter --version
```

To update:

```sh
brew update
brew upgrade --cask agrouter
```

### Linux and macOS installer

Install the latest release for `amd64` or `arm64`, without Go or root access:

```sh
curl -fsSL https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install.sh | sh
```

The installer verifies the archive's SHA-256 checksum against the release's `checksums.txt` and installs `agrouter` into `~/.local/bin`. If that directory is not on `PATH`, add it to your shell configuration (`~/.zshrc` for Zsh or `~/.bashrc` for Bash), then open a new terminal:

```sh
export PATH="$HOME/.local/bin:$PATH"
agrouter --version
```

Run the installer again to update. To pin a release or choose another directory:

```sh
curl -fsSL https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install.sh \
  | AGROUTER_VERSION=v1.0.0 AGROUTER_INSTALL_DIR="$HOME/bin" sh
```

### Linux packages

Download the `.deb` or `.rpm` for your architecture (`amd64` or `arm64`) from the [releases](https://github.com/svtlv/agrouter/releases), then install it with your package manager:

```sh
# Debian / Ubuntu (replace the filename with the downloaded package)
sudo apt install ./agrouter_1.0.0_linux_amd64.deb

# Fedora / RHEL
sudo dnf install ./agrouter_1.0.0_linux_amd64.rpm

agrouter --version
```

The packages install `/usr/bin/agrouter`. To update, install the newer package with the same command.

### Windows installer

Run this in PowerShell (no administrator rights needed):

```powershell
irm https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install-windows.ps1 | iex
```

The installer downloads the latest release for `amd64` or `arm64`, verifies its SHA-256 checksum, installs `agrouter.exe` into `%LOCALAPPDATA%\Programs\agrouter` and adds that directory to your user `Path`. Open a new terminal, then verify:

```powershell
agrouter --version
```

Run the installer again to update. To pin a release or choose another directory, set `AGROUTER_VERSION` or `AGROUTER_INSTALL_DIR` first:

```powershell
$env:AGROUTER_VERSION = "v1.0.0"
irm https://raw.githubusercontent.com/svtlv/agrouter/master/scripts/install-windows.ps1 | iex
```

### Release archives

Each [release](https://github.com/svtlv/agrouter/releases) has archives for Linux, macOS and Windows on `amd64` and `arm64`, Linux `.deb` and `.rpm` packages, and a `checksums.txt`. Extract `agrouter` (`agrouter.exe` on Windows) to a directory on `PATH`.

### Go

Requires Go 1.27 or later:

```sh
go install github.com/svtlv/agrouter/cmd/agrouter@latest
agrouter --version
```

To build from a checkout on Unix, run `make build`. On Windows, use GNU Make and PowerShell:

```powershell
make -f WMakefile build
```

Both makefiles name the executable `.bin/agrouter` on `master` and `.bin/agrouter.<branch>` on other branches, with `.exe` appended for Windows builds and filename-unsafe branch characters (including `/`) replaced by `-`. For example, branch `feature/example` produces `.bin/agrouter.feature-example.exe` on Windows; a detached HEAD uses `HEAD`. `WMakefile` also supports `test`, `lint`, `fmt`, `generate` and `eval-routing`.

On the first routing invocation, agrouter creates `~/.config/agrouter/config` (or the directory selected by `AGROUTER_CONFIG_DIR`) as a commented template. Installing (Homebrew, an installer, a package, an archive or `go install`) only places the executable; `--help`, `--version` and `--print-config` do not create config.

Before routing, edit the global config, uncomment `[classifier.typesafe]` and `api_key`, and set the API key of your classifier (TypeSafe's, with the shipped defaults). Creating the template leaves the key empty:

```ini
[classifier.typesafe]
api_key = your-api-key
```

For OpenAI instead, select the provider in `[agrouter]` and set the key in its own section (see [Classifier](#classifier)):

```ini
[agrouter]
classifier_provider = openai

[classifier.openai]
api_key = your-api-key
```

You can also supply the key through the environment:

```sh
export AGROUTER_CLASSIFIER_API_KEY=...
```

The key comes from `--api-key`, then `AGROUTER_CLASSIFIER_API_KEY`, then `api_key` in the selected provider's section of the config. Prefer the environment variable or the global config with user-only permissions: a command-line flag shows up in process listings, and a local `.agrouter/config` is easy to commit. The key is never printed and never reaches the child.

## Plugin (Claude Code and Codex)

The `plugin/` directory holds an agrouter plugin for Claude Code and Codex. Each host reads its own manifest and its own marketplace file in this repository.

In Claude Code, add the marketplace from a local clone first, then install the plugin:

```text
/plugin marketplace add <path to a local clone>
/plugin install agrouter@svtlv-agrouter
```

In Codex, add the same clone with the plugin command:

```sh
codex plugin marketplace add <path to a local clone>
```

The `svtlv/agrouter` form needs the repository to be public:

```text
/plugin marketplace add svtlv/agrouter
```

The plugin is not part of the release archives or packages. It does not install the `agrouter` executable; see [Install](#install). The `agrouter` skill explains decision mode, exec mode, staged routing, readiness checks and exit codes, and it shows your configured routing. It first checks the install, and it starts the `agrouter-setup` skill when agrouter is missing or has no classifier key, or when you ask to install, update or reconfigure it. When agrouter is installed and configured, the skill starts no setup unless you want to reconfigure. It compares its version with the latest GitHub release and suggests an update only when a newer one exists. The `agrouter-setup` skill installs or updates agrouter after you agree to each command, writes non-secret keys to `.agrouter/config` after it shows a diff, and never takes the classifier key in the chat. It writes only the provider, the policies, the classifier model and request size keys, and `enabled` on CLIs and models. It never writes the classifier url or key, and it never adds or renames a catalog entry. Its last step is an optional decision check that sends one classifier request, only after you agree.

## Usage

```
agrouter             [options] [-p TEXT] [--prompt-file PATH] [--doc PATH]... [prompt]                       # decision mode
agrouter exec [<cli>] [options] [-p TEXT] [--prompt-file PATH] [--doc PATH]... [prompt] [-- native args...]  # exec mode
```

In exec, the CLI to run is optional. The token right after `exec` is the CLI when it names a configured CLI (a disabled one is exit `2`, never the prompt); otherwise it is the positional prompt (`agrouter exec "fix the bug" -- ...`, or `agrouter exec -p claude` for a prompt that is the word `claude`). `--cli` pins the CLI in exec as well; `--cli` equal to the operand is accepted as redundant, a different one is exit `2`, and so is `--cli` naming a CLI that is not enabled. Without either, the native arguments can imply the CLI (see [Invocation descriptors](#invocation-descriptors)), and otherwise routing chooses it. Decision mode rejects `--`, even with nothing after it, and pins a CLI only through `--cli`.

The prompt can come from four sources, in any combination: `-p TEXT`, the one positional argument, the text of `--prompt-file PATH` and stdin, all before `--`. agrouter joins them in that order with a blank line between them; at least one must be non-empty. Nothing after `--` is read as a prompt: text there goes to the child but is not routed on. `-p`, `--prompt` and `--print` are one option: it may be given once, and a value that looks like a flag (`-p --model`) is rejected, as is a bare `--print` with no value before `--`. `--prompt-file` may be given once. Arguments follow Claude Code's names:

| Option | Meaning |
|---|---|
| `--cli=NAME` | route only within one CLI (`claude`, `codex`, ...); in exec it is the same as the `exec <cli>` operand |
| `-p TEXT`, `--prompt=TEXT`, `--print=TEXT` | the prompt, before the positional prompt, `--prompt-file` and stdin |
| `--prompt-file=PATH` | read prompt text from a file |
| `--doc=PATH` | a project doc (`CLAUDE.md`, `AGENTS.md`, ...) for routing only; repeatable, never passed to the child |
| `--verbose` | full agrouter decision details; never affects routing. Before `--` it is agrouter's only; after `--` it is the child's own option |
| `--api-key=KEY` | the API key of the selected classifier provider; an empty value clears it. In exec, a child's own `--api-key` goes after `--` |
| `-- native args...` | exec only: passed to the child unchanged, in order, including empty tokens, repeats and later `--`. The CLI's own model and effort flags, as its `model_args`/`effort_args` templates spell them, fix those fields and can imply the CLI; agrouter generates only the fields they leave unset (see [Invocation descriptors](#invocation-descriptors)) |
| `--print-config` | print the merged config as one JSON object and exit (see [Print the config](#print-the-config)); it takes no prompt, `exec`, `--`, `--cli`, `--doc` or `--prompt-file` |
| `--help`, `--version` | print help or the version and exit |

Whenever stdin is not a terminal, agrouter reads it to EOF within `[agrouter] timeout` before routing. A script that passes the prompt only as an argument or a file should close stdin or redirect it from `/dev/null`; an inherited pipe that stays open uses up the timeout, and the classifier cannot decide.

`--prompt-file` and `--doc` paths are relative to the working directory and may point anywhere. Each must be a regular text file: a missing, unreadable, directory or binary file is an error naming the flag and path (exit `2`), even when routing would not need it. Neither size nor the number of chunks is limited. If the timeout passes while a `--doc` is being read, the classifier cannot decide (see below); while the `--prompt-file` is being read, it is an error (exit `2`), since the child needs that text.

The `-p`, positional and `--prompt-file` text reaches the child as one argument, so in exec mode it is bounded by the OS argument limits (128 KiB per argument on Linux, 32,767 characters for the whole command line on Windows); a longer prompt fails to start the child (exit `127`). Pipe a very long prompt on stdin instead: stdin has no such limit.

To route, agrouter also reads the text files the prompt names inside the working directory (quoted, backticked, Markdown-linked or plain paths) and sends their contents, never their paths, to the classifier. That includes files such as `.env` when the prompt mentions them. Paths outside the working directory are ignored and URLs are not fetched; binary files are described by type and size only. Nothing is read when only one option is left. The `--prompt-file` text counts as prompt, so the files it mentions are read too; `--doc` text is not scanned for mentions.

### Staged routing

agrouter routes in up to three stages, each narrowing the options for the next:

| Stage | The classifier chooses among | Asked when |
|---|---|---|
| `cli` | the eligible CLIs | more than one CLI is left |
| `model` | the chosen CLI's eligible models | more than one model is left |
| `effort` | the chosen model's effort levels | more than one effort is left |

A stage with one candidate is skipped without asking the classifier. Each `cli` candidate is described together with its models, their prices and effort levels, so the classifier can weigh what lies below it; each `model` candidate with its efforts. A stage's confidence is therefore conditional on the stages before it.

A value that is already fixed skips its stage, because eligibility filters by it before routing. `--cli X` (or the exec operand) fixes the CLI; in exec, a model or effort in the native arguments after `--` fixes that field, as the CLI's own templates spell it (see [Invocation descriptors](#invocation-descriptors)):

| Fixed | Stages asked |
|---|---|
| `--cli X` | `model` and `effort` within X (in decision mode an unknown or disabled `--cli` is skipped with a warning and fixes nothing; in exec it is exit `2`) |
| native model from the catalog | `effort` only: the model belongs to one CLI, which it also implies when no CLI is pinned |
| native model outside the catalog | `cli` only, when more than one CLI is left; the model is passed through, and an effort it does not set stays with the child (`delegated`) |
| native effort | `cli` and `model` (among the models that have that effort); the effort is never re-decided |
| native model and effort | none: one option is left and the classifier is not asked |
| neither | every stage that has more than one candidate |

Without a pinned CLI, each CLI looks for a native selection with its own templates, and the CLIs that found one are the only candidates. A catalog model of one CLI wins over an effort-only match of another. Decision mode has no native arguments, so `--cli` is its only constraint.

If any stage fails, the whole routing fails and the cannot-decide policy below applies to the original eligibility; the stages that completed appear only in `--verbose` and `AGROUTER_DEBUG=1` output.

### Project complexity

The same task can need a different model in a small script than in a large, constrained system. With `--doc`, agrouter first asks the classifier to rate the project the docs describe, from 0 (a snippet) to 10 (a large enterprise system), without the prompt: one request when the docs fit, otherwise one per doc chunk, all at once, merged into a mean weighted by how much each chunk says about the project's size, architecture, dependencies or constraints. Every routing stage then gets `"project":{"complexity":6.9}` in its state, as context for judging the task rather than a multiplier: a typo fix stays trivial in any codebase. The doc text itself is not resent.

```sh
agrouter --doc CLAUDE.md --doc docs/architecture.md -p "refactor the retry logic"
```

This stage runs only when `--doc` is given and more than one option is left. If it fails (a classifier error, or the timeout), the cannot-decide policy below applies; docs are never silently dropped. Without `--doc` there is no complexity stage and routing is unchanged.

Complexity uses the classifier's Score question with ten ordered descriptions. The classifier returns a numeric score from 0 to 9, which agrouter scales to 0 to 10 before combining document chunks. Evidence remains a separate Noul weight; confidence is recorded only.

### Request size

agrouter cannot count tokens, so it estimates them from bytes and sizes every routing request from these keys of the selected `[classifier.<provider>]` section:

| Key | Meaning | Default |
|---|---|---|
| `long_context` | TypeSafe only: turn on its long-input mode; it raises the provider's limits, not `request_tokens`. It is an unknown key in `[classifier.openai]` | `false` |
| `request_tokens` | the allowance of one routing request: its state plus all its questions; input that does not fit is split into chunks | `30000` (`typesafe`), `250000` (`openai`) |
| `bytes_per_token` | estimated bytes per token; lower it and the same text counts as more tokens, so it is split sooner | `3` |

The startup check uses the selected provider's limits, not the `url`'s: TypeSafe at most 30000 tokens with `long_context = false` and 260000 with `true`, OpenAI at most 920000. `request_tokens` must stay 2000 tokens below the provider's limit, or agrouter exits `2` and names the value and the limit. TypeSafe's `long_context` sends its long-context header; OpenAI has no such mode and uses its larger context through `request_tokens`. A request the provider still rejects as too long is never resent. Routing fails with the reason `request_too_long`, and the error says how many tokens agrouter estimated against `request_tokens`.

**Known limitation:** with the shipped defaults, log or code heavy prompts can still overflow. Those texts hold more tokens per byte than `bytes_per_token = 3` assumes, so a request agrouter thinks fits can be over the provider's limit, and routing fails with `request_too_long` instead of splitting it. To tune, run with `AGROUTER_DEBUG=1` and compare each request's `tokens: estimated N, provider reported M` line, then lower `bytes_per_token` (`2.5` is a suggested starting point) until the estimate is not below the reported count, or lower `request_tokens`. With TypeSafe, the other way out is its long-input mode, `long_context = true`: it raises the provider's limits, at the same price but slower and less accurate, and does not raise `request_tokens`, so raise that too:

```ini
[classifier.typesafe]
long_context    = true
request_tokens  = 128000
bytes_per_token = 2.5

[agrouter]
timeout         = 120s
```

These values are a starting point, not calibrated; compare the `tokens:` lines and tune.

### Long inputs

A prompt with its files that is too large for one request is split into chunks, all sent at once. Each chunk also rates how relevant its text is to the task, and the chunks' answers are averaged with that relevance as weight, so filler with zero relevance has no effect. Low but non-zero relevance still dilutes the result when there is a lot of it. Every routing stage asks all chunks and pools their answers; every chunk then moves on to the same narrowed next stage.

`[agrouter] timeout` covers the whole routing: reading the inputs, the complexity stage and every routing stage. Routing makes up to three sequential classifier round trips (`cli`, `model`, `effort`), plus one for the complexity stage with `--doc`; chunks within a stage run in parallel. The timeout is cooperative: reading stdin and files and every classifier request stop at it, but splitting and encoding a very large input do not. Raise it when routing often runs out of time, typically with very long inputs, many `--doc` files or a slow network.

Decision mode:

```sh
agrouter -p "fix the flaky test in pkg/foo"
# {"cli":"codex","model":"gpt-6.2-sol","effort":"medium","confidence":{"cli":0.82,"model":0.64,"effort":0.41},"effective":{"model":{"value":"gpt-6.2-sol","source":"router"},"effort":{"value":"medium","source":"router"}}}
```

Add `--verbose` for indented JSON with every stage, chunk and option, plus a readable command. The default stays on one JSON line. For example, with project docs the concise result can be:

```json
{"cli":"codex","model":"gpt-6.2-sol","effort":"medium","project_complexity":"6.9/10","confidence":{"cli":0.82,"model":0.64,"effort":0.41,"project_complexity":0.9},"effective":{"model":{"value":"gpt-6.2-sol","source":"router"},"effort":{"value":"medium","source":"router"}}}
```

`project_complexity` is the final project score formatted as `score/10` with one decimal, for example `5.1/10` and is omitted when the complexity stage did not complete. In verbose output, `argv` holds the `-p`, positional and `--prompt-file` text, joined like the routing prompt, as its last token, after `--` in the shipped `prompt_args`, so text that starts with `-` reaches the child as the prompt and never as one of its flags. It never holds stdin: a caller that piped a prompt must send it to the child itself. `--doc` is never in `argv`; the child loads its own `CLAUDE.md`/`AGENTS.md`. `effort` is `null` for a model without efforts, and `cli` is `null` only when routing failed with more than one CLI left (see [Failure and null reasons](#failure-and-null-reasons)).

Exec mode, with the prompt on stdin and the CLI's own options after `--`:

```sh
agrouter exec claude -- --dangerously-skip-permissions --output-format stream-json --verbose < prompt.txt
```

agrouter reads stdin for routing and replays the same bytes to the child, so the prompt never goes into argv. The `--verbose` after `--` is Claude's own (`claude -p` requires it for stream-json); agrouter adds none itself.

On Windows with npm's `claude.cmd`/`codex.cmd` shims, pass a multi-line prompt on stdin: cmd.exe cannot carry a line break inside an argument, so a multi-line `-p`, positional or `--prompt-file` prompt fails to start (exit `127`). This includes any prompt combined from two sources, since they are joined with a blank line. Decision mode and native executables are unaffected.

Before starting the child, exec mode logs one line to stderr: `agrouter: selection: ` followed by a JSON object with `cli`, `model`, `effort`, any completed `project_complexity` score and the same `confidence` object as decision mode, so tools such as Ralphex show the selection for each step. The prefix keeps the line from passing for one of the child's stream-json events when a caller merges stderr into stdout (Ralphex drops JSON lines that aren't events and prints other lines); strip it to parse the JSON. Model and effort are `null` when the CLI's defaults apply, with the same `reason` and `null_reasons` as decision mode, plus exec's own `fallback` and `readiness` fields and the `effective` object that decision mode also carries (see [Exec fallback](#exec-fallback)). The line stays concise with agrouter's `--verbose` and never includes the prompt or argv.

Decision JSON and the exec selection line include `confidence` when the classifier answered:

| Key | Meaning |
|---|---|
| `cli`, `model`, `effort` | the classifier's confidence in each routing stage it was asked; a skipped stage is omitted, and all three are omitted when the classifier could not decide |
| `project_complexity` | confidence in the project complexity score; omitted without a completed complexity stage |

Each value is the arithmetic mean of that stage's final request confidences, including zeros, without relevance or evidence weights; a single request uses its own confidence. Stage confidences are conditional, each given the stages before it, and none of them is the probability that the whole result is correct. Confidence changes neither weighting nor the choice.

`cli`, `model` and `effort` replace the former `model_selection` key; readers of `confidence.model_selection` must switch to them.

Verbose output includes all available numeric details, without truncating chunks or options:

| Field | Meaning |
|---|---|
| `options` | every eligible option's ID, CLI, model and effort, in catalog order, before any stage narrowed them |
| `confidence.stages` | every routing stage in order (`cli`, `model`, `effort`) with its `level`, `choice` and `skipped`; a skipped stage's choice is the value its options share |
| `confidence.stages[].confidence`, `probabilities` | for a stage asked with the whole request: the classifier's Choice confidence and the probability of every candidate: the CLI name, the model's `[model.<section>]` name (the passed model under passthrough), or the effort label |
| `confidence.stages[].chunks` | for a pooled stage: every chunk's field, index/count, choice, Choice confidence, relevance weight and full probability map |
| `confidence.stages[].pooled_scores` | for a pooled stage: every candidate's `name` and final `score` in catalog order, using relevance weights or an ordinary mean when all relevance is zero; catalog order breaks ties |
| `confidence.complexity_chunks` | every document request's index/count, formatted project complexity (`5.1/10`), raw numeric `score` for precise calculations, Score confidence and evidence weight; scores use evidence weights or an ordinary mean when all evidence is zero |
| `argv` | exact child arguments; decision mode only |
| `command` | readable command text for copying; adapt quoting to your terminal; decision mode only |
| `stdin_required` | whether the command needs the original stdin supplied again; stdin contents are not included in the command |

Stage probabilities and pooled scores are separate from the classifier's Choice confidence. Verbose JSON retains zero values. The exec selection log remains one prefixed line on stderr and excludes argv and command; the child's output goes to stdout.


The child's stdout, stderr and exit code are agrouter's. Set `AGROUTER_DEBUG=1` to see eligibility, each `--doc` chunk's complexity score, evidence and confidence with the project complexity, one line per routing stage (`stage <level>: skipped (<choice>)`, or the choice, confidence and top candidates, per chunk when pooled; the doc and stage lines end with `tokens: estimated N, provider reported M|unknown`, see [Request size](#request-size)), the classifier's probabilities and the final command on stderr (prompt text and key redacted; doc text is never printed). In exec mode it also prints one `readiness <cli>:` line per piece of availability evidence (dimension, status, reason code, window, model scope, reset, check), the defaults the checks reported, and how many options they excluded; never a probe's raw response.

When the classifier cannot decide (no key, timeout, API errors, at any stage) and the CLI is known (`--cli`, the exec operand, implied by a native model, or the only one left), exec runs it with the native arguments (and so their model and effort) and a model the classifier already chose before a later stage failed, so the CLI's defaults apply to the rest. With more than one CLI left, both modes exit `2`: the one-line `agrouter:` error goes to stderr and nothing is started; decision mode also prints one decision JSON object with `null` values and the reasons on stdout, without `argv`, `command` or stage confidence. `AGROUTER_DEBUG=1` shows the stages that completed.

### Failure and null reasons

Decision JSON and the exec selection line explain a failed routing and every `null` value, with or without `--verbose`. A successful, fully populated selection has neither field.

| Field | Meaning |
|---|---|
| `reason` | why routing failed: a normalized `code`, the failing `stage` (`complexity`, `cli`, `model` or `effort`) when known, and a fixed `message` |
| `null_reasons` | one entry per `null` among `cli`, `model` and `effort`, each with a `code` and a fixed `message` |

| `reason.code` | Cause |
|---|---|
| `classifier_no_key` | no classifier API key is set |
| `classifier_unauthorized` | the classifier rejected the key (HTTP 401) |
| `classifier_timeout` | `[agrouter] timeout` passed |
| `classifier_canceled` | routing was canceled |
| `request_too_long` | the provider rejected the routing request as longer than its context length; it is never resent (see [Request size](#request-size)) |
| `classifier_api_error` | the classifier answered with another error status, including rate limits that outlasted the retries |
| `classifier_transport_error` | the classifier could not be reached, or the connection failed |
| `classifier_invalid_answer` | the classifier answered with an answer that does not fit the question |
| `classifier_empty_answer` | the classifier left a question without an answer, answered `null` or without the value asked for, or refused it |
| `no_decision` | any other reason the classifier could not decide |

| `null_reasons.*.code` | Meaning |
|---|---|
| `routing_failed` | routing failed with the CLI known; the child's default applies |
| `unresolved` | routing failed with more than one CLI left; nothing was chosen |
| `delegated` | routing succeeded and left the value to the child, for example the effort of a native model outside the catalog |
| `no_applicable_effort` | the chosen model has no effort levels |

Messages never carry the prompt, `--doc` text, the key or the classifier's response body. A value that was fixed (`--cli`, the exec operand, or a native model or effort) stays set after a failure. For example, `--cli=alpha` with the model stage timing out prints:

```json
{"cli":"alpha","model":null,"effort":null,"reason":{"code":"classifier_timeout","stage":"model","message":"Classifier model selection timed out"},"null_reasons":{"model":{"code":"routing_failed","message":"Model delegated to the child after routing failed"},"effort":{"code":"routing_failed","message":"Effort delegated to the child after routing failed"}},"effective":{"model":{"value":null,"source":"child_default_unknown","reason":{"code":"default_not_probed"}},"effort":{"value":null,"source":"child_default_unknown","reason":{"code":"default_not_probed"}}}}
```

### Exec readiness

Before any classifier request, including the `--doc` complexity stage, exec checks that its CLI can run now: the executable, then the prompt-free checks in `[cli.<name>.availability]` (authentication, the subscription five-hour and weekly quota windows, model support). The checks run once per invocation, while agrouter reads the prompt, docs and stdin, within both the availability `timeout` and `[agrouter] timeout`; nothing is cached between invocations. Decision mode never runs them.

Without a pinned CLI, exec probes every candidate CLI (all enabled ones, or those a native model or effort implies) in parallel, and routes over the options that are left. A blocked CLI just drops out of routing; exec stops only when every candidate is blocked, printing each CLI's block line in config order and exiting with the first CLI's code. With a pinned CLI there is one probe. Exec never broadens a model or effort fixed natively. Every outcome is one stderr line per CLI:

| Outcome | stderr | Exit |
|---|---|---|
| some options are unverified (a probe timed out, was throttled, or did not report a window) and `unknown = allow` | `agrouter: warning: <cli> availability unknown: <reason>`, then routing and the child as usual | the child's |
| nothing is left: missing executable or failed authentication | `agrouter: <cli> unavailable: <reason>` | `127` |
| nothing is left: subscription quota exhausted | `<error_prefix><error_message>; <windows> subscription quota exhausted[; resets at <RFC 3339>]` | `127` |
| nothing is left under `unknown = block` | `agrouter: <cli> availability unverified: <reason>` | `2` |

A preflight block prints no selection line, nothing on stdout, and makes no classifier request. It does print one explanation line before the lines above (one combined line naming each blocked CLI when several were probed): `agrouter: routing skipped: <cli> <reason>; routing provider was not called; child CLI was not started`, where the reason is fixed text (`subscription quota exhausted`, `executable missing`, `authentication failed`, `availability unverified`, `model not supported`, `unavailable`). A block found after routing, such as a delegated model's default, is reported the same way with the classifier call already made: agrouter logs the selection routing produced, then prints `agrouter: run skipped: <cli> <reason>; child CLI was not started` (see [Exec fallback](#exec-fallback)). The reset is the latest reset of the exhausted windows, since a weekly window outlasts a five-hour one, and is left out when any of them is unverified. `error_prefix` (default `agrouter: `) and `error_message` come from the check that found the block, the first one in `checks` order, so the line can match a caller's own limit pattern, for example a severity prefix such as `ERROR: agrouter: `. An unknown availability is never reported as a quota block. Readiness uses agrouter's configured context. Native arguments after `--` never alter or disable probes; native settings, profile and provider overrides apply only to the child.

The `<reason>` in these lines, and the reasons in the selection line's `readiness`, are fixed codes:

| Reason | Kind | Meaning |
|---|---|---|
| `executable_missing`, `auth_failed` | block (`127`) | the CLI is not on `PATH`, or its login failed |
| `quota_exhausted`, `quota_denied` | block (`127`) | a quota window is used up, or the backend refuses it whatever its usage |
| `unsupported_model` | excludes the model | the CLI reports it cannot run that model |
| `availability_not_configured`, `availability_disabled` | unknown | no availability section, or `enabled = false`: only the executable was checked |
| `transport_unsupported`, `version_unsupported` | unknown | the check's transport is not known, or the CLI is older than `min_version` |
| `probe_missing`, `probe_timeout`, `probe_failed`, `probe_response_too_large`, `probe_malformed`, `probe_throttled` | unknown | the probe could not start, ran out of time, exited nonzero, answered too much, answered off-schema, or was rate-limited |
| `not_reported`, `window_not_reported`, `usage_permission_not_reported` | unknown | the probe did not report a value, a quota window, or whether usage is allowed |
| `extra_usage_enabled` | unknown | a full window that paid overage may still cover |
| `quota_reset_passed` | unknown | a block whose reset time has already passed |
| `delegated_model_unverified` | unknown | no model is set and some model has its own quota block |
| `quota_scope_unmatched` | unknown | a model's own quota block names no catalog model, alias or section; add the label as an alias to place it |
| `model_uncataloged` | unknown | the child's verified default is not in the catalog and some catalog model has its own quota block; add the default as an alias to place it |
| `evidence_invalid` | unknown | evidence with a status or window the evaluation does not know, or two sources that give one window different statuses |

**Note:** a block stops exec; an unknown is one warning under `unknown = allow` and exit `2` under `unknown = block`. `not_subscription` (API-key or other-provider auth) needs no quota windows and is neither.

The shipped checks take about 0.5s to 2s on a cold start, which is part of the routing budget (`[agrouter] timeout`, 10s by default). A probe cut off by either timeout is unknown, not a block.

### Exec fallback

When the classifier routing fails in exec, the child runs with its own defaults for whatever the classifier did not choose. agrouter makes this unmistakable: one warning line comes before the selection line, and the selection line says which values fell back and what they are.

```text
agrouter: warning: Classifier routing failed at the model stage (classifier_timeout); model and effort fall back to tool-a defaults, not a classifier selection: model m-2 (verified child default), effort unknown (child did not report it)
agrouter: selection: {"cli":"tool-a","model":null,"effort":null,"reason":{...},"null_reasons":{...},"fallback":{"action":"child_defaults","fields":["model","effort"],"message":"Model and effort fall back to the child's defaults, not a classifier selection"},"effective":{"model":{"value":"m-2","source":"verified_child_default"},"effort":{"value":null,"source":"child_default_unknown","reason":{"code":"default_not_reported"}}}}
```

Note: the first line is readable without parsing JSON; the second carries the same facts for tools.

| Field | Meaning |
|---|---|
| `fallback` | only after a routing failure: `action` (`child_defaults`), the fallen-back `fields`, and a fixed `message` |
| `effective` | always when a CLI is chosen, in exec and in decision mode: each value's `value` and `source`, with a `reason` when the default is unknown. Absent when `cli` is `null` and on the selection line before a `run skipped` block. `effort` is absent for a model without effort levels |
| `readiness` | when readiness excluded options or warned: `excluded` (option count by reason) and `unknown` (the warning's reason) |

| `effective.*.source` | Meaning |
|---|---|
| `router` | agrouter chose it: the classifier, or the one option left |
| `native` | a native model or effort argument after `--` fixed it |
| `verified_child_default` | the child's own default, as its prompt-free probe reported it for this working directory and settings |
| `child_default_unknown` | the child's default is not known: `default_not_reported`; `default_for_other_model` when the probe reported the default effort of the child's default model, but agrouter or a native model argument set another model; or `default_not_probed` when exec has no preflight result for the chosen CLI (decision mode never has one; with availability checks disabled the result exists and the reason is `default_not_reported`) |

Decision mode never probes and rejects `--`, so it reports only `router` for a value that is set and `child_default_unknown` (`default_not_probed`) for a `null` one. The selection line before a `run skipped` block carries no `effective`, `fallback` or `readiness`, because it claims nothing about a run.

Values the classifier chose before the failure (the model when only the effort stage failed) and values fixed natively keep their source and are never listed as fallbacks. Top-level `model`/`effort` stay `null` whenever agrouter passes no selection flag, even when `effective` shows a verified default. A catalog default or a model list's recommendation is never reported as verified. An intentional omission (a model without effort levels, the effort of a native model outside the catalog) is no fallback and prints no warning.

A delegated model is checked against model-scoped quota blocks. When the verified default is blocked, exec prints the quota line and exits `127` without starting the child, as a preflight block does. When the default is unknown and some model has its own block, the model is unverified (`delegated_model_unverified`): a warning under `unknown = allow`, exit `2` under `unknown = block`.

### Console log

Every line agrouter itself writes to stderr (warnings, errors, the `agrouter: selection:` line, the skipped lines and `AGROUTER_DEBUG=1` output) is also appended to `<log_dir>/agrouter.log`, so a caller that hides agrouter's stderr, such as Ralphex's Codex executor, still leaves the routing outcome on disk. The log is always on and has no switch. Each line is stamped:

```text
2026-10-22T15:17:03Z pid=1234 agrouter: selection: {"cli":"codex","model":"m-2","effort":"high","effective":{"model":{"value":"m-2","source":"router"},"effort":{"value":"high","source":"router"}}}
```

| Key | Meaning | Default |
|---|---|---|
| `log_dir` | directory of `agrouter.log`; a relative path is resolved against the working directory | `.agrouter/logs` |

The console output is unchanged. The child's stdout and stderr and agrouter's own stdout (decision JSON) are never copied. The log is append-only and never rotated or trimmed. Invocations that fail before the config loads (usage and config errors) write nothing, since `log_dir` is not known yet. A log failure prints one `agrouter: warning: log: ...` line and changes neither the output nor the exit code.

With the default directory, agrouter keeps the log out of git the way Ralphex does for its own logs: it makes `.agrouter/.gitignore` end with the rules `.gitignore` and `logs/`, so `.agrouter/config` stays trackable. A custom `log_dir` is yours to manage: agrouter creates the directory but writes no ignore file for it. A symlinked `.agrouter`, `.agrouter/.gitignore`, `.agrouter/logs` or log file is refused with a warning, so a cloned repository cannot redirect these writes.

### Print the config

`agrouter --print-config` prints the merged config as one JSON object on stdout and exits `0`, like `--version`. It needs no key, sends no classifier request, runs no probe and starts no child. It is read-only: it creates no config file and no log. Use it to see which CLIs, models and efforts agrouter knows. Only `--api-key` can go with it, because it changes `api_key_set`; `--verbose` has no effect. A prompt, `exec`, `--`, `-p`/`--print`, `--prompt-file`, `--doc` or `--cli` is exit `2`.

```json
{
  "classifier_provider": "example",
  "timeout": "10s",
  "routing_policy": "...",
  "complexity_policy": "...",
  "log_dir": ".agrouter/logs",
  "classifier": {
    "model": "example-model",
    "request_tokens": 100000,
    "bytes_per_token": 3.5,
    "long_context": false
  },
  "api_key_set": true,
  "clis": [
    {
      "name": "alpha",
      "enabled": true,
      "models": [
        {"name": "alpha-large", "aliases": ["large"], "efforts": ["low", "high"]}
      ]
    },
    {"name": "beta", "enabled": false, "models": []}
  ],
  "config_files": [
    {"layer": "global", "path": "/home/me/.config/agrouter/config", "found": true},
    {"layer": "local", "path": ".agrouter/config", "found": false}
  ]
}
```

| Field | Meaning |
|---|---|
| `classifier_provider` | the selected provider |
| `timeout` | `[agrouter] timeout` as a duration string |
| `routing_policy`, `complexity_policy`, `log_dir` | the merged `[agrouter]` values |
| `classifier` | the selected section's `model`, `request_tokens` and `bytes_per_token`; `long_context` only where the provider supports it. It has no `url` and no `api_key` |
| `api_key_set` | `true` when the key resolves non-empty through the normal order: `--api-key`, `AGROUTER_CLASSIFIER_API_KEY`, then config. The key itself is never printed |
| `clis` | enabled CLIs first, in config order, then disabled CLIs in section order. Each has `name`, `enabled` and `models` (`name`, `aliases`, `efforts`); a disabled CLI has `enabled` `false` and an empty `models` array |
| `config_files` | the `global` and `local` config files with `path` and `found`; the embedded layer has no file. Because the flag installs nothing, the global file can be not found |

## Configuration

INI files, merged per section and per key, later layers winning:

1. embedded defaults ([`pkg/config/defaults/config`](pkg/config/defaults/config)): the catalog, routing policies and invocation descriptors;
2. global `~/.config/agrouter/config` (directory overridable with `AGROUTER_CONFIG_DIR`);
3. local `.agrouter/config` in the working directory;
4. environment (`AGROUTER_CLASSIFIER_API_KEY`).

`AGROUTER_CLI` is no longer read. When it is set, agrouter prints one warning and ignores it: use `exec <cli>` or `--cli=NAME` to pin a CLI.

The global config is installed with every setting and section commented out. Uncomment the section header and settings you want to customize. Missing, empty or comment-only files are refreshed from the current embedded defaults on each routing invocation; files with any active content are preserved. New directories use permissions `0700` and new files `0600`. Local `.agrouter/config` files are never created automatically.

A local file can change one key without redefining the catalog; `enabled = false` removes a section (a disabled `[cli.*]` also drops its models). Comments must be on their own lines: inline `;` becomes part of the value. For example:

```ini
# ~/.config/agrouter/config
[classifier.typesafe]
api_key = ...
# pin a versioned model id to keep routing stable
model   = jev-1.13.0

[agrouter]
timeout = 20s

# never route to Codex
[cli.codex]
enabled = false
```

### Classifier

`[agrouter] classifier_provider` picks the routing classifier: `typesafe` (the default) or `openai`. Each provider has its own section, `[classifier.typesafe]` and `[classifier.openai]`, with its own request and response format, so a `url` of another source works only if it accepts that format. The selected section is validated; the other one is checked for typos but not used, so it may stay as it is.

| Key | Meaning | `typesafe` | `openai` |
|---|---|---|---|
| `url` | endpoint the routing requests are POSTed to; an empty one is a config error | `https://api.typesafe.ai/v1/systemone` | `https://api.openai.com/v1/decisions` |
| `api_key` | bearer key for the endpoint | empty | empty |
| `model` | the classifier model answering the routing questions (not a catalog model) | `jev-latest` | `gpt-6-luna` |
| `long_context` | the provider's long-input mode, see [Request size](#request-size) | `false` | not available: an unknown key |
| `request_tokens` | request size, see [Request size](#request-size) | `30000` | `250000` |
| `bytes_per_token` | request size, see [Request size](#request-size) | `3` | `3` |

`[agrouter]` keeps `classifier_provider`, `timeout`, `routing_policy`, `complexity_policy` and `log_dir`. Keys that moved to a classifier section are unknown keys in `[agrouter]`.

Example for OpenAI in the global config. Luna takes up to 1.05M context tokens, and agrouter checks `request_tokens` against a conservative 922K input limit. Inputs over 272K tokens bill the whole request at double the input and cache rates and 1.5x the output rate, so the default `250000` aims to stay below that step. The size estimate is bytes-based and OpenAI's encoding is somewhat larger, so this is not guaranteed: compare the `tokens: estimated N, provider reported M` lines under `AGROUTER_DEBUG=1` on large requests and lower `request_tokens` or `bytes_per_token` if needed. Raise it explicitly if you accept the price. Larger requests take longer, so raise `timeout` too:

```ini
[agrouter]
classifier_provider = openai
timeout             = 120s

[classifier.openai]
api_key        = sk-...
request_tokens = 250000
```

The OpenAI wire format has not been checked against live calls beyond its documentation: the too-long error code and the score indexing are still to confirm, and the codec in `pkg/classifier` is the only place that changes if they differ.

**Migrating from `[classifier]`.** The flat `[classifier]` section is gone and agrouter reports `[classifier]: removed; use [classifier.<provider>] and [agrouter] classifier_provider`. Rename the header to `[classifier.typesafe]`, keeping its keys, or move them to `[classifier.openai]` (without `long_context`) and set `classifier_provider = openai`. Config files are not rewritten for you.

CLI names, model IDs and aliases, and effort labels come from the merged config. Adding or renaming any of them, or changing how a CLI is invoked, requires no Go code changes. The embedded defaults document every key.

### Invocation descriptors

Each `[cli.<name>]` section says how agrouter builds that CLI's argv. CLI names cannot contain `.`.

```text
argv = command + exec_args + model_args + effort_args + native args, as given + prompt_args
```

**Note:** agrouter emits each part left to right. `model_args` and `effort_args` appear only for a field that routing selected, not for one the native arguments already set; `prompt_args` only when there is a `-p`, positional or `--prompt-file` prompt. The native arguments move as one block, including the child's own `--`.

| Key | Holds |
|---|---|
| `exec_args` | the noninteractive invocation, for example `["-p"]` or `["exec"]`; required, may be `[]` |
| `model_args` | how to pass the model, with `{model}`; required |
| `effort_args` | how to pass the effort, with `{effort}`; required when a model of the CLI has efforts |
| `prompt_args` | how to pass the prompt; `{prompt}` must be its last element and a whole token; required |

Template keys are JSON arrays of strings. Only `{model}`, `{effort}` and `{prompt}` are placeholders, each only in its own key. An unset model or effort leaves its args out, so the CLI's own default applies.

Pass child options after agrouter's `--`. They reach the child exactly as given: never stripped, rewritten or reordered, and never read as a prompt or as readiness context. The only thing agrouter reads from them is a model or effort, and only through the templates of the CLI that would run: the same `model_args`/`effort_args` that generate a selection also recognize one.

| Form | Template | Recognized native tokens |
|---|---|---|
| exact sequence | `["--model", "{model}"]` | `--model opus` |
| attached long flag (two-token template whose first token starts with `--`) | `["--model", "{model}"]` | `--model=opus` |
| text around the placeholder | `["-c", "model_reasoning_effort=\"{effort}\""]` | `-c model_reasoning_effort="high"` |
| optional quotes around the placeholder | same | `-c model_reasoning_effort=high` |

The last match wins, up to the child's own `--`. An empty value, a flag with no value after it, and a lookalike key such as `-c model_x=...` are not a selection; the tokens still reach the child. A spelling no template lists, such as Codex's `-m`, passes through and the child resolves it against any generated selection itself. The shipped Codex model template is the `-c` form because Codex rejects a repeated `--model`, and `-c model=` is also how Ralphex spells it.

A recognized value is looked up in that CLI's catalog (`[model.*]` names and aliases, `[effort.*]`). A native selection fixes that field, so it is not routed and not generated again, while an unset field is still routed:

```sh
agrouter exec claude -p "Fix the bug" -- --model opus       # routes the effort, passes --model opus
agrouter exec "Fix the bug" -- --model opus                 # same: the model implies Claude
agrouter exec claude -p "Fix the bug" -- --effort medium    # routes the model, passes --effort medium
```

A value outside the catalog (a full model ID, an effort the catalog lacks) runs as given without the classifier for that field; the child validates it, and an invalid native argument reaches the child, whose exit code is agrouter's. Without a pinned CLI, the CLIs whose templates matched are the only candidates, and the CLI stage runs only when more than one is left. Agrouter's own `--model`, `-m` and `--effort` are not options: before `--` they are exit `2` with a hint to pass the CLI's flag after `--`. Native selections are reported as the resolved model and effort in the selection line, with source `native`.

When `prompt_args` puts the prompt after `--` and the native tokens already hold a `--`, a command-line prompt is exit `2`: the child would read the prompt's `--` as prompt text. Pass the prompt on stdin, or drop the extra `--`.

Never put prompt text after agrouter's `--`. Agrouter does not read native tokens as a prompt, so the classifier never sees that text, but the child may run it. A repeated native `-p` is harmless. Text after it, however, is a positional prompt for a CLI whose `-p` takes no value:

```sh
agrouter exec claude -p "fix the bug" -- -p "rename the module"
# child: claude -p --model … --effort … -p "rename the module" -- "fix the bug"
```

**Note:** Claude takes its first positional argument as the prompt and ignores the second. It runs "rename the module" with the model and effort the classifier chose for "fix the bug". With stdin instead of `-p`, the native text becomes the prompt and stdin is appended to it. Give the prompt to agrouter (`-p`, positional, `--prompt-file` or stdin), and keep only options after `--`.

The former `[cli.<name>.args]` mapping sections are config errors that name the replacement keys. `[cli.<name>.availability]` sections configure the exec readiness checks.

### Availability checks

Each CLI's exec readiness checks live under its own `[cli.<name>]` section, so a new CLI needs only config. A CLI without an availability section, or with `enabled = false`, gets the executable check only. Its quota is then unknown: each exec prints one `availability unknown` warning (`availability_not_configured` or `availability_disabled`), or exits `2` under `unknown = block`.

```text
[cli.<name>.availability]            policy: which checks, timeout, unknown policy
  └── [cli.<name>.availability.<check>]   one probe: transport, command, args, min_version, quota line
```

**Note:** the policy section lists its checks by name; each named check has its own subsection. Subsections not listed in `checks` are ignored, so a local layer can replace the list.

| `[cli.<name>.availability]` key | Meaning |
|---|---|
| `enabled` | `false` skips every check except the executable |
| `checks` | comma-separated check names, run in order |
| `timeout` | bound for all of the CLI's checks together (default `5s`); `[agrouter] timeout` bounds them too |
| `unknown` | `allow` (default) runs with one warning when a check cannot verify; `block` exits `2` instead |

| `[cli.<name>.availability.<check>]` key | Meaning |
|---|---|
| `transport` | `json-helper`, `sdk-control-usage-v1` (stream-json control reads) or `jsonrpc-ratelimits-v1` (stdio JSON-RPC rate-limit reads); required |
| `command` | the probe executable; the CLI's own `command` when unset |
| `args` | the probe's arguments, a JSON array |
| `min_version` | for the two built-in transports: a CLI older than this, or one that reports no version, is unknown (`version_unsupported`) |
| `error_prefix` | start of the quota line when this check finds the quota exhausted (default `agrouter: `); quote it to keep trailing spaces |
| `error_message` | text after the prefix, for example a caller's limit pattern; used only for the quota line |

Every probe runs in the real working directory, with the user's real settings and login, its own stdin, a 1 MiB response limit, and without the classifier key in its environment. A probe never sends a prompt or a user message, so it starts no inference. When it exits, times out or overflows, or a signal ends agrouter, agrouter kills its whole process tree (a process group on Unix, a Job Object on Windows).

**A third CLI with `json-helper`.** A helper is any executable that prints one JSON object on stdout and reads nothing from stdin. Every section is optional; a missing one is unknown:

```ini
# .agrouter/config
[cli.tool-x]
command     = tool-x
description = Example agent CLI.
exec_args   = ["run"]
model_args  = ["--model", "{model}"]
prompt_args = ["--", "{prompt}"]

[cli.tool-x.availability]
checks = ready

[cli.tool-x.availability.ready]
transport = json-helper
command   = tool-x-ready

[model.tool-x-large]
cli         = tool-x
name        = tool-x-large
description = The example CLI's large model.
```

```json
{
  "schema": "agrouter.readiness/v1",
  "auth": {"status": "available"},
  "quota": [
    {"window": "five_hour", "status": "available"},
    {"window": "weekly", "status": "unavailable", "reset_at": "2026-10-20T09:00:00Z"},
    {"window": "weekly", "status": "unavailable", "models": ["tool-x-large"], "reset_at": "2026-10-18T09:00:00Z"}
  ],
  "capability": {"unsupported_models": []},
  "defaults": {"model": "tool-x-large", "effort": null}
}
```

**Note:** `status` is `available`, `unavailable`, `unknown` or `not_applicable`. A quota entry with `not_applicable` and a `window` verifies that window only: the other window still needs its own evidence. A quota entry with `not_applicable` and no `window` means the whole quota does not apply (for example quota under API-key auth). `window` is `five_hour` or `weekly`; `models` scopes a window to some models (matched against model names, sections and aliases, ignoring case); `reason` is an optional lowercase code. `defaults` are what the child would use without selection flags; leave a value `null` when unknown. Output that does not match this schema, extra fields included, is unknown (`probe_malformed`).

Limitations:

- The built-in transports read experimental, undocumented CLI protocols. `min_version` guards the versions they were checked against; when a CLI upgrade changes the protocol, the check reports unknown (or stops exec under `unknown = block`). agrouter never falls back to an inference probe or to an auth-only check.
- A `json-helper` has no `min_version` check: the helper decides what it supports.
- Probes and effective/default metadata describe agrouter's configured context. Native settings, profile, provider and config overrides are passed only to the child; they do not change the probe or its reported defaults.
- Evidence is not cached: every exec probes again.

To see what the stream-json control check reads, send the same prompt-free requests on stdin yourself. Nothing here is a user message, so the CLI answers from its login and settings without asking a model:

```sh
printf '%s\n' \
  '{"type":"control_request","request_id":"1","request":{"subtype":"initialize"}}' \
  '{"type":"control_request","request_id":"2","request":{"subtype":"get_usage","skip_behaviors":true}}' |
  claude -p --input-format stream-json --output-format stream-json --verbose \
    --no-session-persistence --strict-mcp-config --settings '{"disableAllHooks":true}'
```

Each request gets one `control_response` line with the same `request_id`; the second holds the subscription windows.

How agrouter reads that reply. The rules come from measured Max plan replies (`max` and `max_20x` tiers): `five_hour` null, `seven_day` set, `model_scoped` and a `limits` array. agrouter makes no claim about other plans. Every rule below applies to the reply fields, not to a plan name. Each case has its effect under `unknown = allow` and under `unknown = block`:

| Reply | Result | `unknown = allow` | `unknown = block` |
|---|---|---|---|
| a window is null or absent and the other fixed window has a value | that window is `not_applicable` (empty reason, no table row above); the other window gives the verdict | no warning when the other window is verified | same: no exit `2` |
| a fixed window is null or absent, and `limits` has a matching entry (`weekly_all` for the weekly window, `weekly_scoped` for a model-scoped weekly window) | `limits` fills the gap | the filled window counts as evidence | same |
| a fixed window and `limits` describe the same window with different statuses | that window is unknown, reason `evidence_invalid` | one warning, the run continues | exit `2`, `availability unverified` |
| a `limits` entry of another `kind`, or a scoped entry with no `display_name` | ignored: it makes no evidence and changes no verdict | no effect | no effect |
| no readable window (both fixed windows null or absent and no mapped `limits` entry, or `rate_limits` null) | unknown, reason `not_reported` | one warning, the run continues | exit `2`, `availability unverified` |
| both fixed windows null and only `limits` gives the weekly window | the weekly window comes from `limits`; the five-hour window stays unknown, reason `not_reported` | one warning, the run continues | exit `2`, `availability unverified` |

**Note:** the fixed windows (`five_hour`, `seven_day`, `model_scoped`) are the main source. `limits` only fills a gap or cross-checks a window; it never counts a window twice. agrouter reads `kind`, `percent` and `resets_at` of each `limits` entry and, for a scoped entry, the model label in `scope.model.display_name`; these were measured. An entry with no `percent` is an unknown for its window. An entry that does not fit this shape, or a `limits` value that is not an array, is ignored. A used-up window blocks when both sources agree, or when `limits` is the only source for it; when the sources disagree, the window is unknown. A reply missing the `rate_limits_available`, `subscription_type` or `rate_limits` key is `probe_malformed`, not `not_reported`.

### Migrating from mapped arguments

agrouter no longer translates child options. Pass them after `--` with exec instead.

| Removed | Replacement |
|---|---|
| `agrouter exec --cli=NAME ...` | `agrouter exec NAME ...` |
| `AGROUTER_CLI` | `exec <cli>`, or `--cli=NAME` in decision mode; when set it is ignored with a warning |
| `--permission-mode`, `--dangerously-*`, `--output-format`, `--sandbox`, `-c`/`--config` | the CLI's own spelling after `--`: `agrouter exec <cli> -- --output-format stream-json` |
| `--model`/`-m`/`--effort` before `--` | exit `2`: use the CLI's own flag after `--` (`agrouter exec [<cli>] -- --model X`); it is recognized through the CLI's `model_args`/`effort_args` and fixes that field |
| native `--model`/`-m`/`--effort` selections after `--` were replaced by agrouter's selection | now honored: they reach the child unchanged, fix their field and are not routed; a spelling the CLI's templates do not list (Codex's `-m`) just passes through |
| `exec <cli>` with the CLI required | the CLI is optional: `exec "prompt" -- ...` lets native args or routing choose it; `exec <cli>` and `--cli` still pin it |
| `effort_not_passable` in `null_reasons` | none: a native effort is read only through `effort_args`, so there is nothing to drop |
| `[cli.<name>.args]` sections | `exec_args`, `model_args`, `effort_args`, `prompt_args` in `[cli.<name>]` |
| `selection_flags`, `config_flags`, `selection_config_keys`, `context_flags`, `context_config_keys` | remove these keys; the invocation templates replace the metadata lists |
| `skipped` in decision JSON and its skip warnings | none: nothing is mapped, so nothing is skipped |
| raw tokens after `--` in decision mode | none: decision mode rejects `--` |

The questions sent to the classifier and the description of every state field are built into agrouter. Config holds only the preference they follow, in two `[agrouter]` keys that must be non-empty:

| Key | Preference |
|---|---|
| `routing_policy` | cost versus quality when choosing the CLI, model and effort; shared by every routing stage, for a whole prompt and for each chunk |
| `complexity_policy` | how the `--doc` stage judges the project the docs describe |

The old question keys are config errors that name their replacement, for example `[agrouter] question (global ~/.config/agrouter/config): removed; set routing_policy instead`. They mixed question structure with preference, so they are not converted: move only the preference text into the new key.

| Removed key | Replacement |
|---|---|
| `question`, `chunk_question` | `routing_policy` |
| `relevance` | no longer configurable; tune `routing_policy` |
| `complexity_question` | `complexity_policy` |
| `complexity_evidence` | no longer configurable; tune `complexity_policy` |

`max_chunks`, `chunk_parallel` and `relevance_floor` no longer exist: chunks are unlimited and run in parallel, and relevance has no floor. A config that still sets one of them fails with an unknown-key error.

## ralphex

*User-owned setup.* The config, wrapper and agrouter overrides below live in your Ralphex and agrouter configs, not in this repository; adapt them to your Ralphex version.

Ralphex passes the prompt on stdin and appends only native flags (its per-phase `--model`/`--effort` for Claude, `-c model=`/`-c model_reasoning_effort=` for Codex), so its arguments must land after agrouter's `--`. Claude mode: `claude_args` ends with `--`, and Ralphex's appended flags and `--print` go to `claude` unchanged.

Ralphex config:

```ini
# ~/.config/ralphex/config
# agrouter environment variables (set before starting ralphex, not as INI keys):
# AGROUTER_CLASSIFIER_API_KEY supplies the selected provider's key instead of its [classifier.<provider>] api_key; --api-key wins.
# AGROUTER_CONFIG_DIR selects the directory containing agrouter's global config file.
# AGROUTER_DEBUG=1 enables redacted stderr diagnostics; it does not enable --verbose.
# no environment overrides exist for model, effort, --doc, --verbose, timeout or the classifier model.
claude_command = agrouter
claude_args    = exec claude --doc=CLAUDE.md -- --dangerously-skip-permissions --output-format stream-json --verbose
```

Codex mode (`executor = codex`) and the external Codex review. `codex_command` accepts only an executable, and Ralphex prepends Codex's own `exec`, so point it at a small wrapper that drops that `exec` (an executable `agrouter-codex` on `PATH`):

```sh
#!/bin/sh
if [ "$1" != exec ]; then
    printf '%s\n' 'agrouter: expected native exec subcommand' >&2
    exit 2
fi
shift
exec agrouter exec codex --doc=CLAUDE.md -- "$@"
```

```ini
# ~/.config/ralphex/config
codex_command          = agrouter-codex
# empty, so the classifier chooses; ralphex's defaults would otherwise fix both
codex_model            =
codex_reasoning_effort =
# wait for a recognized limit to pass, then retry; without it ralphex stops
wait_on_limit          = 15m
```

When a subscription quota is exhausted, exec prints one quota line and exits `127`, and Ralphex's own limit patterns decide whether to wait and retry. Each retry probes again, without asking the classifier, until the quota is back; a weekly block outlasts a five-hour reset. Ralphex's Claude executor matches limit patterns on any line, while its Codex executor matches them only on `ERROR:`, `FATAL:` or `PANIC:` lines, so the Codex line needs a severity prefix. The installed config sets both, and its `error_message` values match Ralphex's default limit patterns:

```ini
# ~/.config/agrouter/config (the installed defaults)
[cli.claude.availability.usage]
error_prefix  = "agrouter: "
error_message = You've hit your limit

[cli.codex.availability.limits]
error_prefix  = "ERROR: agrouter: "
error_message = You've hit your usage limit
```

```text
agrouter: You've hit your limit; weekly subscription quota exhausted; resets at 2026-10-13T15:00:00Z
ERROR: agrouter: You've hit your usage limit; weekly subscription quota exhausted; resets at 2026-10-13T15:00:00Z
```

A global config installed before this default, or a local `.agrouter/config` copied from one, keeps `error_prefix = "agrouter: "` for Codex, and Ralphex's Codex executor then stops at a quota block instead of waiting; set the Codex prefix there too.

**Note:** only the blocked CLIs' own lines are printed. An authentication failure or an unknown availability never uses this wording, so Ralphex does not mistake it for a limit.

agrouter honors the model and effort Ralphex appends: they reach the child unchanged, fix their fields and are not routed, while a field left unset is still routed. Ralphex parses `model[:effort]` and agrouter never reads Ralphex's config:

| Ralphex setting | Claude native tokens | Classifier asked | Generated by agrouter |
|---|---|---|---|
| `opus:medium` | `--model opus --effort medium` | nothing | none |
| `opus:` or `opus` | `--model opus` | effort | effort |
| `:medium` | `--effort medium` | model | model |
| `:` or empty | none | model and effort | both |

```ini
# ~/.config/ralphex/config
claude_command = agrouter
claude_args    = exec claude --doc=AGENTS.md -- --dangerously-skip-permissions --output-format stream-json --verbose
task_model     = opus:
review_model   = opus:medium
```

An empty `review_model` falls back to `task_model` (Ralphex's rule), while `review_model = :` emits nothing and lets the classifier route the review. Codex mode works the same way through `-c model="X"` and `-c model_reasoning_effort=Y`, which the shipped Codex templates recognize. Ralphex's own Codex defaults for `codex_model` and `codex_reasoning_effort` are non-empty, so a phase with an empty spec still sends both `-c` flags and fixes both fields: keep them empty, as in the config above, to let the classifier route Codex. A model ID or effort outside the catalog (a dated model ID, `max`) runs as given, without the classifier for that field.

**Upgrading:** an earlier workaround that pinned `--model`/`--effort` before agrouter's `--` is now exit `2`; remove it in the same step as the upgrade, and set the models in Ralphex's own settings instead.

**`idle_timeout`:** agrouter prints nothing while it routes, up to `[agrouter] timeout` (10s by default). A ralphex `idle_timeout` must exceed that plus the child's time to its first output, or ralphex kills every run during routing.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | decision printed, or `--help`/`--version`/`--print-config` |
| `2` | agrouter error before any child starts: `--print-config` with a prompt, `exec`, `--`, `-p`, `--prompt-file`, `--doc` or `--cli`, unknown flag (including `--model`/`-m`/`--effort`, which are not agrouter options, and the removed `--permission-mode`, `--dangerously-*`, `--output-format`, `--sandbox` and `-c`), second positional, second `-p`/`--prompt`/`--print` or `--prompt-file`, an unknown or disabled `--cli`, a disabled CLI as the exec operand, a `--cli` conflicting with the exec operand, `--` in decision mode, a command-line prompt after a second `--`, no prompt, a bad `--prompt-file` or `--doc` file, the timeout passing while the `--prompt-file` is read, config error, or the classifier cannot decide with more than one CLI left, in decision mode (which then also prints the decision JSON with `null` values and reasons) and in exec (which starts nothing) |
| `2` | exec mode: availability unverified under `unknown = block` (`agrouter: <cli> availability unverified: <reason>`), before routing or, for a delegated model's default, after it |
| `127` | exec mode: the chosen CLI could not be started; or before routing: its executable is missing, its authentication failed, or its subscription quota is exhausted (one quota line in the configured wording); or after routing: the child's verified default model is quota-blocked |
| other | exec mode: the child's exit code (`128+signal` on Unix when it was killed) |

## Releasing

1. Merge the release changes into `master`.
2. Tag a commit on `master` with a `v0.x.y` or `v1.x.y` semver tag (optionally with a lowercase pre-release suffix, e.g. `v0.1.0-rc.1`) and push the tag:

   ```sh
   git tag v0.1.0
   git push origin v0.1.0
   ```

3. The `release` workflow validates the tag, re-runs the tests, creates a GitHub Release with generated notes (pre-release for suffixed tags) and warms the Go module proxy. The release has archives for Linux, macOS and Windows, Linux `.deb` and `.rpm` packages and `checksums.txt`, which the installers in `scripts/` read. The repository must be public for the proxy to fetch the module.
4. For a stable tag, GoReleaser pushes a `homebrew-<version>` branch and opens a PR that updates `Casks/agrouter.rb`. Review and merge it to publish the version through Homebrew. Opening the PR needs **Settings → Actions → General → Allow GitHub Actions to create and approve pull requests**; without it the release succeeds but the workflow fails with `403 GitHub Actions is not permitted to create or approve pull requests`.
5. Install the release:

   ```sh
   go install github.com/svtlv/agrouter/cmd/agrouter@v0.1.0
   ```
