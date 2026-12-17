---
worth: yes
where: pkg/readiness/control.go
added: 2026-12-17
---
# Capture the Ultra usage reply

The Claude control probe reads the `get_usage` reply of the Max shape (`five_hour` null, `seven_day` set, a `limits` array). The shape of an Ultra reply is unknown. A reply with `rate_limits` null and `rate_limits_available` true stays `not_reported`, so `unknown = block` exits 2 for such an account.

Do a manual, prompt-free read of the Ultra `get_usage` reply with the stream-json requests in the README (no user message, no tokens spent). Compare it with the Max shape. Then:

- Add a synthetic fixture with invented values that follows the real shape. Never commit account data, plan names tied to a person, or real reset times.
- Add the reason `no_subscription_windows` only if the reply holds a real positive signal that the plan has no windows. Without such a signal, the reply stays `not_reported`.
- If the reply uses a `limits` kind or field the probe does not map, map only what the capture shows.

The same read would also settle the Pro, Team and Enterprise shapes, which are unknown today.
