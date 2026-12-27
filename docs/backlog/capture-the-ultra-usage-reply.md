---
worth: yes
where: pkg/readiness/control.go
added: 2026-12-17
---
# Verify the remaining Claude Ultra usage reply

[PR #25](https://github.com/svtlv/agrouter/pull/25) implemented the measured Max reply and its synthetic fixtures. It removed the former broad usage-probe record. The [completed Story 1 plan](../plans/completed/20261217-read-the-usage-reply-of-any-claude-plan.md#settled-open-questions) keeps the Ultra reply unknown. Its Task 4 and the [design](../designs/completed/20261217-fix-the-claude-usage-probe-and-ship-an-agrouter-skill.md#6-implementation-stories) require this separate record. The record was absent from the default branch at `e95020fee4ff60304f45361d7dbdeda8bc6e0174`. This review restores the missing follow-up, not the completed Max implementation.

The remaining work is an optional manual, prompt-free read of the Ultra `get_usage` reply. It must send no model prompt or classifier request. Keep account data and raw replies out of Git and reports. Record only the sanitized shape and the conclusion.

- Verify which fields prove a quota window, an unknown answer, or the absence of subscription windows.
- Add `no_subscription_windows` only if a real positive signal proves that outcome. Until then, keep a reply with no readable window as `not_reported`; it must not pass `unknown = block` as unlimited.
- If the reply needs a new parser case, use synthetic fixtures with invented values. Preserve the fixed-window precedence, conflict, and unknown-result rules in the completed plan.

This manual check does not block the shipped Max fix or the plugin release. Pro, Team, and Enterprise reply shapes also remain unverified. Do not infer their behavior from the Max fixtures.
