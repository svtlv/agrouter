# Decision mode, exec mode and staged routing

Read this file to explain how agrouter runs. Run `agrouter --help` for the exact flags.

## Two modes

| Mode | Command | Result |
|---|---|---|
| Decision | `agrouter [options] [prompt]` | Prints the routing decision as JSON. Starts no child. |
| Exec | `agrouter exec [<cli>] [options] [prompt] [-- native args...]` | Routes, then runs the chosen CLI. |

**Note:** decision mode only answers the question "which CLI, model and effort?". Exec mode also does the work.

## The exec operand

- The token right after `exec` is the CLI only when it names a configured CLI.
- If it names no configured CLI, the token is the prompt.
- A disabled CLI as the operand is exit `2`. It is never read as the prompt.
- `--cli` pins the CLI in exec too. A different value than the operand is exit `2`.
- Decision mode rejects `--`. It pins a CLI only through `--cli`.

## Native arguments

- Everything after `--` reaches the child unchanged.
- The child's own model or effort flag there fixes that field. Routing then skips it.
- A native argument is never read as part of the prompt.

## Staged routing

agrouter routes in up to three stages. Each stage narrows the options for the next one.

```text
cli  ->  model  ->  effort
```

**Note:** the classifier chooses the CLI first, then a model of that CLI, then an effort level of that model.

A stage with one candidate is skipped. The classifier is not asked. A value that is already fixed also skips its stage. If one stage fails, the whole routing fails.

## Exec fallback

When the classifier fails in exec and only one CLI is left, the child runs with its own defaults for the fields that are not chosen. With more than one CLI left, exec exits `2` and starts nothing. agrouter prints a warning line and a selection line that names the fallback.

## More detail

- [Usage](https://github.com/svtlv/agrouter/blob/master/README.md#usage)
- [Staged routing](https://github.com/svtlv/agrouter/blob/master/README.md#staged-routing)
- [Exec fallback](https://github.com/svtlv/agrouter/blob/master/README.md#exec-fallback)
