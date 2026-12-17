---
name: agrouter
description: Use to explain how agrouter routes a prompt to a coding CLI, model and effort level, to show the configured routing with `agrouter --print-config`, or to run a routing decision after the user agrees. Suggests an update when a newer release exists. Starts agrouter-setup when agrouter is missing or not configured, or the user wants to install, update or reconfigure it.
---

# agrouter

agrouter asks a routing classifier which CLI, model and effort level should run a prompt. It then prints the decision or runs the chosen CLI.

This skill explains agrouter, shows the configured routing and runs a decision on request. It holds no flag tables and no catalog names. Read the facts from `agrouter --help`, from the config and from the reference files.

## Missing install

Do this check first, before you ask the user anything. Run `agrouter --print-config`. Setup is needed when one of these is true:

- `agrouter` is not on the path.
- `--print-config` fails.
- `api_key_set` is `false`. Without a classifier key, agrouter cannot route.

When none is true, agrouter is installed and configured. A missing config file is no problem then, because the built-in defaults apply. Do not start setup on your own. Start it only when the user wants to reconfigure:

- The request asks to change the configuration: start `agrouter-setup` for that change.
- The request asks for something else: the user does not want to reconfigure. Do not ask about it.
- There is no request: the menu below offers it.

Then do the update check in the next section.

When setup is needed, tell the user the reason in one sentence. Then start the `agrouter-setup` skill at once: load it by name, or read [its SKILL.md](../agrouter-setup/SKILL.md) and follow it. Do not only name it. That skill asks for a clear yes before each install command and each write.

When setup ends, come back and continue with the request of the user. When the user does not want setup, offer only the choices below that work without it, such as choice 1. Do not install or configure agrouter with steps of your own.

## Update check

Do this check once in a session, when agrouter is installed. It must never stop or delay the request of the user.

1. Read the installed version from `agrouter --version`.
2. Read `tag_name` of the newest release from <https://api.github.com/repos/svtlv/agrouter/releases/latest>. Use a short time limit. The request sends no data about the user.
3. Compare the two as version numbers, not as text: `v1.0.10` is newer than `v1.0.9`.

When the release is newer, tell the user both versions and suggest the update. Ask if they want it now. After a yes, start the `agrouter-setup` skill for the update, then continue with the request. After a no, continue and do not ask again in this session.

Say nothing and continue when the versions are equal, when the installed version is not a release (such as `(devel)`) or when the newest release cannot be read.

## When to use

Ask the user what they want. Skip the question when the request already says it. When agrouter is configured, say so in one line before the choices: name the classifier provider, the enabled CLIs and the `config_files` found, from `agrouter --print-config`. Offer these choices:

1. Explain how agrouter works.
2. Show the configured routing.
3. Run a routing decision for a prompt.
4. Run a prompt through exec mode.
5. Reconfigure or update agrouter. Start the `agrouter-setup` skill for this choice.

Then do only the chosen task. Ask again when the answer is unclear.

## Decision mode and exec mode

Decision mode prints the choice as JSON and starts no child. Exec mode routes and then runs the chosen CLI.

For flags, run `agrouter --help`. Do not copy flag tables from memory. For the full text, read [references/modes-and-routing.md](references/modes-and-routing.md).

## Staged routing

Routing picks the CLI first, then the model, then the effort level. A stage with one candidate is skipped. A pin from the user fixes its stage.

Read [references/modes-and-routing.md](references/modes-and-routing.md) for the details. The policy text is in [the README](https://github.com/svtlv/agrouter/blob/master/README.md#staged-routing).

## Readiness

Exec mode checks that the chosen CLI can run now. It checks before it sends any classifier request. Decision mode never runs these checks.

Read [references/readiness-and-exit-codes.md](references/readiness-and-exit-codes.md). The policy text is in [the README](https://github.com/svtlv/agrouter/blob/master/README.md#exec-readiness).

## Exit codes

Exit `0` is success. Exit `2` is a usage, config or routing error. Exit `127` means a child cannot start or a readiness check blocked it. Other codes come from the child.

Read [references/readiness-and-exit-codes.md](references/readiness-and-exit-codes.md). The full table is in [the README](https://github.com/svtlv/agrouter/blob/master/README.md#exit-codes).

## Configured routing

Run `agrouter --print-config` when agrouter is installed. It costs nothing, needs no key and sends no request.

Show the user the enabled CLIs, the models, the effort levels, the policies and whether a key is set. Say clearly that this output is the configuration. It is not a routing decision.

Read [references/configured-routing.md](references/configured-routing.md) to explain each field.

## Run a real decision

Run `agrouter "<prompt>"` or add `--verbose` only when the user asks and agrees.

Before you run it, tell the user:

- The prompt must not be empty.
- A classifier key must be set.
- The run sends one classifier request.

Follow these rules:

- Never run exec mode unless the user asks for it. Exec starts a real CLI that can change files and use quota, so confirm the prompt and the command with the user first.
- Never ask for the key. Never print the key.
- Show the decision JSON as it is, then explain it in plain words.
