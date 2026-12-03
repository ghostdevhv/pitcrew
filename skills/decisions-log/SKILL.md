---
name: decisions-log
description: Format and rules for decision-log entries - dated, sourced, with an owner, an expiry for temporary items, and the owner's entries ranked first.
---

# Decisions log entries

One entry per decision, fact or instruction worth remembering.

```
- date: 2026-12-03
  kind: decision | deadline | priority | avoid | open-question | contact | why-not
  topic: <component / project / ticket>
  text: <one or two sentences>
  source: owner | <link to notes, thread, ticket>
  decided_by: <role or team, not personal details>
  expires: <date, required for priority and avoid>
  supersedes: <earlier entry, if any>
```

## Rules
- Source "owner" outranks every other source. A newer entry outranks an older one on the same
  topic only if it explicitly says so; otherwise flag the conflict.
- `priority` and `avoid` entries must expire (default: end of week).
- Never record HR, compensation, health or personal matters.
- Weekly: list entries older than 30 days that may be stale and ask the owner whether they hold.
