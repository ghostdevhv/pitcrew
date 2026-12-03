---
name: review-checklist
description: Checklist for reviewing a pull request - correctness against the ticket, edge cases, tests that actually test, error handling, operability and scope.
---

# Review checklist

1. **Does it do what the ticket asked?** Compare with the ticket and context brief, not the PR text.
2. **Correctness:** edge cases (empty, nil, large, concurrent, retries, partial failure),
   off-by-one, wrong defaults, time zones, units.
3. **Tests:** new behaviour is tested; tests would fail without the change; no tests were
   weakened, skipped or deleted without a stated reason.
4. **Errors:** failures are handled or surfaced, not swallowed; messages are actionable.
5. **Operability:** logging, metrics and alerts where they matter; config changes are
   backwards compatible; rollout and rollback are possible.
6. **Interfaces:** API, CLI, schema or config changes are intentional and documented.
7. **Scope:** nothing unrelated slipped in.
8. **Repo conventions:** follows the repo's own CLAUDE.md / AGENTS.md and existing patterns.

Report each finding as: severity · file:line · problem · concrete failure scenario · suggested fix.
