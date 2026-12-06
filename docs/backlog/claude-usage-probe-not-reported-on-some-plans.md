---
worth: yes
where: pkg/readiness/control.go:309
added: 2026-12-06
---
# Claude usage probe reports nothing on some subscription plans

On 2026-12-06 every `agrouter exec claude` call in the cc-stuff autopilot flow `flow-20261206-085231-4afd` printed `agrouter: warning: claude availability unknown: not_reported`. The user is on a Claude Ultra plan. The reason comes from `usageEvidence`: the `get_usage` reply has a subscription, but `rate_limits` is missing or null, so agrouter reports the whole quota as unknown. With `unknown = allow` the run continues, so the user sees no failure, but agrouter cannot tell a free account from a limited one. Callers that rely on agrouter's quota data then lose it. Examples are autopilot's quota check after a limit or an account switch, and the planned `unknown = block` setups.

The probe logic must work with any Claude plan (Pro, Max, Ultra, Team, Enterprise, and any plan added later):

- Capture the real `get_usage` reply for the Ultra account (with `AGROUTER_DEBUG=1` plus a one-off raw dump, or the CLI's own `/usage` output), and find where it reports its limits. It is not verified that `rate_limits` is null rather than renamed, nested, or replaced by another window shape.
- Read every window shape the Claude CLI reports for any plan, not only `five_hour`, `seven_day` and `model_scoped`. An unknown window name gives an unknown for that window, not for the whole quota.
- When a plan has no subscription windows at all (an unlimited plan, or a plan where only overage applies), report that as its own reason (for example `no_subscription_windows`), not as `not_reported`. The README table must say what each case means for `unknown = allow` and `unknown = block`.
- Keep the probe prompt-free: it must spend no tokens.
- Add test fixtures for each plan's reply shape, including the Ultra reply that gives `not_reported` today.

The probe config is `[cli.claude.availability.usage]` with `transport = sdk-control-usage-v1` in `~/.config/agrouter/config`.
