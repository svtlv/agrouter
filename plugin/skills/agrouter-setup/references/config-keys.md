# Config keys the setup skill may write

The skill writes only the keys of the allowlist in `SKILL.md`. All of them go to `.agrouter/config` of the repository. See [the example config](example-config.ini) for the shape of the file. The names in the example are synthetic: replace them with names from the output of `agrouter --print-config`.

The file is committed with the repository. It never holds the classifier url or the classifier key.

Read the full text in [the Configuration section of the README](https://github.com/svtlv/agrouter/blob/master/README.md#configuration) and in [the Classifier section](https://github.com/svtlv/agrouter/blob/master/README.md#classifier).

## The agrouter section

| Key | Meaning |
|---|---|
| `classifier_provider` | Which classifier section the repository uses. |
| `timeout` | The time limit of one routing request. |
| `routing_policy` | The cost and quality preference for the routing questions. |
| `complexity_policy` | The cost and quality preference for the complexity stage. |

## A classifier section

The section header holds the provider name. Only the selected provider is checked.

| Key | Meaning |
|---|---|
| `model` | The classifier model. It is not a catalog model. |
| `request_tokens` | The size of one routing request. |
| `bytes_per_token` | The bytes that count as one token when the request is sized. |
| `long_context` | The long input mode. Only some providers have it. For the others it is an unknown key. |

Read [the Request size section](https://github.com/svtlv/agrouter/blob/master/README.md#request-size) before you change `request_tokens` or `bytes_per_token`. A larger request needs a larger `timeout`.

## Turn entries on or off

The `enabled` key exists in two kinds of section: a CLI and a model. It is the only catalog change the skill makes. The skill never adds or renames an entry.

| Section | Example header |
|---|---|
| CLI | `[cli.<name>]` |
| Model | `[model.<name>]` |

Take every name from `agrouter --print-config`. Do not guess a name.

An effort is not turned off with `enabled`. A model offers the efforts in its own `efforts` list, so the skill cannot narrow efforts. Tell the user to edit the list by hand if they need it.

## The key setting

The classifier key is a setting of the selected classifier section. The skill never writes it, never reads it and never asks for it. The user places it outside the chat. See the Key placement section in `SKILL.md`.
