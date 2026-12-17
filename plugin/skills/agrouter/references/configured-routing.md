# Configured routing

Run `agrouter --print-config` to see what agrouter knows. It prints the merged config as one JSON object and exits `0`.

## What the command does and does not do

- It needs no key.
- It sends no classifier request, runs no probe and starts no child.
- It writes no config file and no log.
- It takes no prompt, `exec`, `--`, `--cli`, `--doc` or `--prompt-file`. These are exit `2`.
- It shows what is configured. It is not a routing decision.

## Fields

| Field | Meaning |
|---|---|
| `classifier_provider` | The selected classifier provider. |
| `timeout` | The routing time limit. |
| `routing_policy`, `complexity_policy`, `log_dir` | The merged policy text and the log folder. |
| `classifier` | The model and the request size settings of the selected provider. It has no url and no key. |
| `api_key_set` | `true` when a key resolves. The key itself is never printed. |
| `clis` | Enabled CLIs first, then disabled ones. Each CLI lists its models, their aliases and their efforts. |
| `config_files` | The global and local config files, with a `found` flag. |

## How to report it

1. List the enabled CLIs. For each one, list the models and the efforts.
2. State the two policies in short words.
3. State whether a key is set. Never ask for the key and never print it.
4. Say that this is the configuration and not a routing decision.

## More detail

- [Print the config](https://github.com/svtlv/agrouter/blob/master/README.md#print-the-config)
