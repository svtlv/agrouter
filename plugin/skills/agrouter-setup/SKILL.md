---
name: agrouter-setup
description: Use to install or update agrouter with the user's consent, to configure agrouter for this repository (CLIs, models, classifier provider, request policies) and to tell the user how to place the classifier key outside the chat.
---

# agrouter-setup

This skill installs agrouter and writes the repository config `.agrouter/config`. It holds no catalog names. It reads the lists from `agrouter --print-config`.

Work in this order: install, catalog, key, diff and write, final check. Ask before each step. Skip a step that the user does not need. Use the `agrouter` skill to explain how routing works.

## Install with consent

1. Run `agrouter --version`. If it prints a version, agrouter is installed: do not install it again. Compare the version with `tag_name` of <https://api.github.com/repos/svtlv/agrouter/releases/latest>. If the release is newer, suggest the update and follow [Update](references/install.md#update) after a yes. Do not ask again when the user already said yes to the update. When the user came only for the update, stop after it. In all other cases, go to the next section.
2. Detect the operating system. Windows uses `install-windows.ps1`. macOS or Linux with `brew` on the path uses Homebrew. Other macOS or Linux uses `install.sh`.
3. Print the exact command for that installer from [references/install.md](references/install.md). Show it as it is.
4. Tell the user that they can read the script first. The scripts are `scripts/install.sh` and `scripts/install-windows.ps1` in the repository. Tell the user that they can run the command themselves.
5. Ask. Run the command only after a clear yes. Each command needs its own yes. Never run a command that the user has not seen.
6. Run `agrouter --version` again. If the shell cannot find it, tell the user to open a new terminal or to add the install directory to `PATH`.

Linux packages, release archives and Go are not run by this skill. Link the user to [the install section of the README](https://github.com/svtlv/agrouter/blob/master/README.md#install).

## Catalog from `--print-config`

Run `agrouter --print-config`. It needs no key and sends no request. List the enabled CLIs, their models, their efforts and the selected classifier provider from the JSON. Use only names from the JSON.

If agrouter is already configured (`api_key_set` is `true`), show the current values first. Ask the user what they want to change, and ask only the questions below that fit. Keep all other values. If the user wants no change, write nothing and stop.

Otherwise, ask the user these questions, one at a time:

1. Which CLIs does this repository need?
2. Which models does it need for each CLI? A model keeps the efforts that its `efforts` list names. Efforts are not turned off one by one.
3. Which classifier provider does it use?
4. Does it need other request policies? These are `timeout`, `request_tokens`, `bytes_per_token`, `routing_policy` and `complexity_policy`.

Turn off the CLIs and models that the user does not need with the `enabled` key. Do not add or rename entries. Read [references/config-keys.md](references/config-keys.md) to explain each key. The policy text is in the README sections [Classifier](https://github.com/svtlv/agrouter/blob/master/README.md#classifier), [Request size](https://github.com/svtlv/agrouter/blob/master/README.md#request-size) and [Configuration](https://github.com/svtlv/agrouter/blob/master/README.md#configuration).

## Key placement outside the chat

The classifier key never enters the chat. It never goes into `.agrouter/config`, because that file is committed.

Tell the user to do one of these steps in their own terminal or editor:

- Set `AGROUTER_CLASSIFIER_API_KEY` in the shell.
- Add the key setting of the selected `[classifier.<provider>]` section to the global config `~/.config/agrouter/config`. The README [Classifier](https://github.com/svtlv/agrouter/blob/master/README.md#classifier) section shows the section and the key.

Check only the `api_key_set` field of `agrouter --print-config`. Never ask for the key. Never print it.

If the user pastes a key into the chat, stop. Do not repeat it. Do not store it. Tell the user to rotate that key and to place the new key outside the chat.

## Diff before write

Write only the keys in this allowlist. Each line is a `section.key` entry. The `*` stands for a name that the user chose.

```allowlist
agrouter.classifier_provider
agrouter.timeout
agrouter.routing_policy
agrouter.complexity_policy
classifier.*.model
classifier.*.request_tokens
classifier.*.bytes_per_token
classifier.*.long_context
cli.*.enabled
model.*.enabled
```

The allowlist has no url and no key. Never write them. See [the example config](references/example-config.ini).

Follow these steps:

1. Build the new text of `.agrouter/config` in a temp file made with `mktemp`. Never put the temp file in the repository. Keep the other lines of the user.
2. Run `diff` between the current `.agrouter/config` and the temp file. Use an empty file when `.agrouter/config` does not exist. This step writes nothing to the repository.
3. Show the diff. Ask the user to agree.
4. After a clear yes, write the new text to `.agrouter/config`. Write only to this path. Refuse any other target path.
5. Run `agrouter --print-config` again. Exit `0` shows that the file is valid.

## Final check

Run this step only after the user agrees. It needs the classifier key and sends one classifier request.

1. Check that `api_key_set` is `true`. If not, go back to the key section.
2. Run `agrouter "<short prompt>"` in decision mode. Never use exec mode here.
3. Show the JSON as it is. Explain the chosen CLI, model and effort in plain words.
4. Point the user to the `agrouter` skill for the next steps.
