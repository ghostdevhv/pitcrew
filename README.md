<p align="center">
  <img src="assets/logo.svg" alt="pitcrew" width="160">
</p>

<h1 align="center">pitcrew</h1>

<p align="center"><b>A crew of specialist AI agents that does your software engineering work while you stay in the driver's seat.</b></p>

<p align="center">
  <a href="LICENSE">MIT License</a> ·
  <a href="docs/inspiration.md">Why it exists</a> ·
  <a href="docs/threat-model.md">Threat model</a>
</p>

---

Like a pit crew, each agent does one job well and fast: a **dispatcher** picks up work assigned
to you, a **worker** builds it, independent **reviewer**, **security** and **tester** agents check
it, and a **PR follow-up** agent handles review comments and CI until it's ready. A daily context
layer (a **decisions log** and a two-minute **morning check-in**) gives the crew the context only
you have. You approve plans, access and merges.

- **Safe by default.** Agents can only touch the cloud accounts and clusters you explicitly
  allow, enforced below the harness and audited.
- **Harness-neutral.** Write roles and skills once in plain Markdown; pitcrew generates each
  harness's files. Claude Code today, others through adapters.
- **Portable.** A generic core plus a small company profile. Change jobs, write a new profile.

## Why pitcrew, when other tools exist?

There are excellent tools for running coding agents, and pitcrew is meant to work **with** them.
It focuses on the parts we found missing when trying to trust agents with a real engineer's job:

| You want | Typical tools give you | pitcrew adds |
|---|---|---|
| Agents that can't touch production | A prompt rule or a per-harness setting | An **allow-list guard below the harness**: a hook *and* wrappers around `aws`, `kubectl`, `helm`, `terraform`..., so it holds for any harness or script, with an audit log |
| Agents that understand *why* | The ticket and the code | A **context layer**: a sourced decisions log from meeting notes and chat, plus a short morning check-in for what was never written down |
| Freedom to switch harnesses | Agent configs locked to one tool | **Roles and skills written once**, generated for each harness, with model *tiers* instead of model names |
| A setup that's allowed to run | Some setups reuse a subscription login inside other tools | **Official CLIs only.** pitcrew never reads or reuses stored credentials |
| A setup you can take with you | Config tangled with one company | **Core + profile.** Company specifics stay on the company machine; a leak check keeps them out of the core |
| A team, not a single agent | One agent per task | **Specialist roles** with independent review, security and testing, and a PR follow-up agent |

If you already use an orchestrator, cockpit or hosted agent you like, you can still use pitcrew's
guards, roles, skills and context layer with it. See [docs/inspiration.md](docs/inspiration.md)
for the full story.

## Get started

Requires Go 1.27+ (one dependency: `github.com/BurntSushi/toml`) and the harness you use
(Claude Code today).

```bash
git clone https://github.com/ghostdevhv/pitcrew && cd pitcrew
make build                                   # -> bin/pitcrew

bin/pitcrew profile new ~/pitcrew-profile-myco   # 1. starter profile for your company
$EDITOR ~/pitcrew-profile-myco/pitcrew.toml     # 2. allow-list non-prod accounts/clusters, list prod patterns
bin/pitcrew init --profile ~/pitcrew-profile-myco   # 3. validate, activate, link guards, generate files
bin/pitcrew creds                            # 4. agent-only AWS config + kubeconfig (allowed entries only)
bin/pitcrew doctor                           # 5. check everything is in place

bin/pitcrew exec -- claude                   # run an agent with agent-only creds and guards on PATH
```

Then try the guard:

```bash
bin/pitcrew check "kubectl --context production-east delete pod api-0"
# BLOCK: 'kubectl' command matches blocked pattern /production/
```

Generated Claude Code files land in `<profile>/build/claude-code/` (`.claude/agents`,
`.claude/skills`, `.claude/settings.json` with the guard hook, `AGENTS.md`, `CLAUDE.md`). Copy them
into a repo, or point Claude Code at them.

### Make it yours

- **Change how agents work:** edit `roles/<name>/prompt.md` or `skills/<name>/SKILL.md`, then
  `bin/pitcrew generate`.
- **Add company-specific know-how:** put skills in `<profile>/skills/`. A profile skill with the
  same name as a core skill replaces it.
- **Pick models:** map the tiers (`deep`, `strong`, `standard`, `fast`) in `[models.<harness>]`.

## How it fits together

```
pitcrew/  (core, generic)                             pitcrew-profile-<company>/  (company machine only)
  AGENTS.md      global rules for every agent            pitcrew.toml   allow-lists, models, channels
  roles/         who does the work (7 roles)             skills/        company-specific skills
  skills/        how recurring jobs are done (9)         build/         generated harness files
  cmd/pitcrew/   CLI + multi-call guard binary
  internal/      config, guards, generator, leak check, audit
  guards/bin/    aws, kubectl, ... -> bin/pitcrew  (created by `pitcrew init`)
  hooks/         pre-commit leak check
  docs/          inspiration, threat model
```

### The prod guard

One policy, enforced at three layers that don't depend on each other:

| Layer | How | Covers |
|---|---|---|
| Agent-only credentials | `pitcrew creds` writes AWS config and kubeconfig with only allowed entries; `pitcrew exec` runs agents with them and strips ambient AWS keys | Production credentials are not present for agents at all |
| Harness hook | `pitcrew hook` as a Claude Code `PreToolUse` hook; exit 2 blocks | Every shell command the agent runs |
| Command wrappers | `guards/bin/aws`, `kubectl`, ... link to `bin/pitcrew`; put first on the agents' `PATH` | Any harness, scripts, nested shells |

Allow-list policy: agents may use only the AWS profiles and kube contexts the profile lists. No
profile, an unlisted profile, an unknown context, or any blocked pattern is refused. Every decision
goes to the audit log.

## Hard rules

1. Allow-list, not deny-list, for cloud and cluster access.
2. pitcrew never reads or reuses a harness's stored credentials. It only runs the official CLIs.
3. Company content never enters the core repo.
4. Merges always need a human.

## Status

| Piece | State |
|---|---|
| Global rules, 7 roles, 9 skills | v0 |
| Prod guard: hook + wrappers + audit log | Working, tested |
| Claude Code generator, `profile new`, `doctor` | Working |
| Leak-check pre-commit hook | Working |
| Agent-only credentials (`creds`, `exec`, `env`) | Working, tested |
| Decisions log + morning check-in | Role and skills written |
| `pitcrewd` engine: task queue, launcher, account fallback, local API | Planned |
| OpenCode adapter | Planned |
| macOS app | Planned |

## License

[MIT](LICENSE)
