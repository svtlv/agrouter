# Backlog navigation

The linked records contain the requirements and the `worth` decisions. This list does not set a schedule.

## First: remaining usage evidence (`worth: yes`)

1. [Verify the remaining Claude Ultra usage reply](capture-the-ultra-usage-reply.md).
   This is an optional manual check from the completed probe plan. It does not block the shipped Max fix or the plugin release.

## Next: caller interface (`worth: yes`)

2. [Expose prompt-free quota data to callers](20261206-prompt-free-quota-command.md) (P3).
   Autopilot needs this interface before it can add its own quota-probe step.

## Existing plans

[PR #25](https://github.com/svtlv/agrouter/pull/25) brought the Max-shaped usage fix and marketplace skills into `master`. The [Story 1 plan](../plans/completed/20261217-read-the-usage-reply-of-any-claude-plan.md#settled-open-questions) keeps unproven replies unknown. Do not repeat the completed parser or plugin work. The Ultra evidence and quota-command requirements above remain separate.

