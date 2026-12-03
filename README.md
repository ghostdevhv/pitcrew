# pitcrew

**A crew of specialist AI agents that does your software engineering work while you stay in the driver's seat.**

Like a pit crew, each agent does one job well and fast: a dispatcher picks up work assigned to
you, a worker builds it, independent reviewer, security and tester agents check it, and a PR
follow-up agent handles review comments and CI until it is ready. A daily context layer
(decisions log + morning check-in) gives the crew the context only you have. You approve plans,
access and merges.

pitcrew is harness-neutral (Claude Code today; OpenCode and others through adapters) and safe by
default: agents can only touch the cloud accounts and clusters you explicitly allow.

This repo is the **core**. It contains nothing company-specific. Everything about a particular
company (allowed AWS profiles and kube contexts, models, channels, leak-check terms) lives in a
**profile** that stays on that company's laptop.

```
pitcrew/  (this repo)                                pitcrew-profile-<company>/  (laptop only)
  AGENTS.md      global rules for every agent          pitcrew.toml   company config
  roles/         who does the work                     skills/        company-specific skills
  skills/        how recurring jobs are done           build/         generated harness files
  cmd/pitcrew/   CLI + multi-call guard binary
  internal/      config, guards, generator, leak check, audit
  guards/bin/    links: aws, kubectl, ... -> bin/pitcrew   (created by `pitcrew init`)
  hooks/         pre-commit leak check for this repo
  docs/          threat model
```

## Build

Requires Go 1.27+. One dependency (`github.com/BurntSushi/toml`).

```bash
make build      # -> bin/pitcrew
make test
```

## Use

```bash
bin/pitcrew init --profile ~/pitcrew-profile-<company>   # validate, activate, link guards, generate files
bin/pitcrew doctor                                     # check tools, profile, guards, hooks
bin/pitcrew check "kubectl --context production-x get pods"   # dry-run the prod guard
bin/pitcrew generate                                   # regenerate Claude Code files after editing roles/skills
```

Generated Claude Code files land in `<profile>/build/claude-code/` (`.claude/agents`,
`.claude/skills`, `.claude/settings.json` with the guard hook, `AGENTS.md`, `CLAUDE.md`).

## How the prod guard works

One policy, enforced at two layers that do not depend on each other:

| Layer | How | Covers |
|---|---|---|
| Harness hook | `pitcrew hook` as a Claude Code `PreToolUse` hook; exit 2 blocks | Every shell command a Claude Code agent runs |
| Command wrappers | `guards/bin/aws`, `kubectl`, ... are links to `bin/pitcrew`; put first on the agents' `PATH` | Any harness, scripts, nested shells |

Policy is an **allow-list**: agents may use only the AWS profiles and kube contexts the profile
lists. No profile, an unlisted profile, an unknown kube context, or any blocked pattern is refused.
Every decision is written to the audit log.

## Hard rules

1. Allow-list, not deny-list, for cloud and cluster access.
2. The mesh never reads or reuses a harness's stored credentials. It only runs the official CLIs.
3. Company content never enters this repo (the pre-commit hook blocks secrets and profile terms).
4. Merges always need a human.

## Status

| Piece | State |
|---|---|
| Global rules (`AGENTS.md`), 7 roles, 9 skills | v0 written |
| Prod guard: hook + wrappers + audit log | Working, tested |
| Claude Code generator | Working |
| Leak-check pre-commit hook | Working |
| Decisions log + morning check-in | Role and skills written; needs profile values to run |
| Staging-only credential files for laptop agents | Not started |
| `pitcrewd` engine: task queue, launcher, account fallback, local API | Not started |
| OpenCode adapter | Not started |
| macOS app (SwiftUI, talks to `pitcrewd`) | Later |
