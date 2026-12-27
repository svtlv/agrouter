---
worth: yes
added: 2026-12-06
finding_key: agrouter-prompt-free-quota-command
priority: P3
---
# Expose prompt-free quota data to callers

The existing [Autopilot requirement](https://github.com/svtlv/autopilot/blob/4a92e3c15b22700cfd9a8d2d5993b1f800c09a1d/docs/backlog/20261206-agrouter-prompt-free-quota-command.md) defines the required agrouter interface. It refers to an agrouter item, but no such item exists on the default branch at `e95020fee4ff60304f45361d7dbdeda8bc6e0174`. This record retains the original date and P3 priority. The caller step remains in Autopilot; it is a dependency, not a duplicate.

Current readiness checks run in `exec` mode. Decision mode does not run them. `--print-config` reports configuration only; it does not provide a quota result. The Max reply fix in [PR #25](https://github.com/svtlv/agrouter/pull/25) does not add a quota command.

## Acceptance criteria

- [ ] `agrouter quota --cli claude --json` and `--cli codex` return account availability without a model call or classifier call.
- [ ] Return `status` (`available`, `limited`, or `unknown`), the reset time of a limited window, and the reason for an unknown answer.
- [ ] The plain decision JSON carries the same `readiness` object for callers that already use routing.
- [ ] Honor the caller's `CLAUDE_CONFIG_DIR` and `CODEX_HOME`. Do not read another account or print credentials or raw usage replies.
- [ ] Reuse the existing bounded readiness transports. Keep unproven replies unknown; the [Ultra evidence follow-up](capture-the-ultra-usage-reply.md) is not proof of an unlimited account.
- [ ] Synthetic fixtures verify both CLI paths, reset times, unknown replies, missing or failed probes, account selection, and the absence of model or classifier calls.

After this interface ships, Autopilot can add its separate caller step. A passing agrouter test does not complete that integration.
