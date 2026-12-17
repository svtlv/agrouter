# Readiness checks and exit codes

Read this file to explain why exec can stop before it starts a child, and what each exit code means.

## Readiness checks

- Readiness checks run only in exec mode. Decision mode never runs them.
- They run before any classifier request.
- They check that the CLI can run now: the executable, authentication, the subscription quota windows and model support.
- They send no prompt and start no inference.
- Without a pinned CLI, exec checks every candidate CLI. A blocked CLI drops out of routing. Exec stops only when every candidate is blocked.
- Native arguments after `--` never change or disable the checks.

## Unknown availability

When a check cannot verify a value, the availability is unknown. The policy `unknown` decides what happens:

| Policy | Result |
|---|---|
| `unknown = allow` (default) | One warning line. Exec goes on. |
| `unknown = block` | Exit `2`. Nothing starts. |

An unknown is never reported as a quota block.

## Exit codes

| Code | Meaning |
|---|---|
| `0` | A decision was printed, or the command was `--help`, `--version` or `--print-config`. |
| `2` | agrouter error before a child starts: a usage error, a config error, a bad file, or no decision with more than one CLI left. Also an unknown availability under `unknown = block`. |
| `127` | The chosen CLI did not start. Or the preflight found the executable missing, the login failed or the subscription quota used up. |
| other | Exec mode: the exit code of the child. |

**Note:** a preflight block prints one line on stderr and nothing on stdout. It makes no classifier request.

## More detail

- [Exec readiness](https://github.com/svtlv/agrouter/blob/master/README.md#exec-readiness)
- [Availability checks](https://github.com/svtlv/agrouter/blob/master/README.md#availability-checks)
- [Exit codes](https://github.com/svtlv/agrouter/blob/master/README.md#exit-codes)
