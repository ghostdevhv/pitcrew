---
name: task-sizing
description: Decide a task's size (small, medium, large) and whether agents should take it or the owner should, using today's priorities and avoid-list.
---

# Task sizing

## Size
| Size | Typical shape |
|---|---|
| small | One component, clear acceptance criteria, under ~200 lines, no infrastructure or interface changes |
| medium | A few files or components, some design choices, or touches config / CI / deployment |
| large | Cross-cutting, new interfaces, data or schema changes, IAM / network / auth, or unclear requirements |

## Route to the owner (not agents) when any of these hold
- Requirements are ambiguous and the context brief cannot resolve them.
- It needs a judgment call about priorities, people, customers or commitments.
- It is on today's "avoid" list or conflicts with a recent decision.
- It needs access agents do not have (production, other teams' systems, approvals).
- It is mostly communication, not engineering.

## Output
`size: <small|medium|large> · route: <agents|owner> · reason: <one sentence>`
Large tasks routed to agents always need the owner to approve the plan first.
