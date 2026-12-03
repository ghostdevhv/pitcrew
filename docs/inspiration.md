# Why pitcrew exists

## The problem

A software engineer's week is full of work that matters but doesn't need them personally:
a config change from a ticket, a flaky test, a dependency bump, a runbook update, a review
comment to address, a CI failure to chase. Coding agents can now do most of that work well.
What they can't do on their own is **run like a team**: notice that work was assigned,
understand why it matters, do it safely, get it checked, follow it through review, and keep
going while the engineer is in meetings, asleep or on a plane.

The engineer wanted exactly that: a crew that picks up their assigned work, does it the way
they would, and only comes back to them for the decisions that are genuinely theirs:
approving a plan, granting access, merging.

## What we found when we looked around

Plenty of good tools already exist, and pitcrew builds on them rather than replacing them:

- **Harnesses** (Claude Code, OpenCode, Codex, Pi, ...) are excellent at doing one task in a repo.
- **Orchestrators** turn tickets into agent sessions and pull requests.
- **Cockpits** give you a window onto many agent sessions at once.
- **Hosted agents** run tasks in the cloud and open PRs.

But when we tried to assemble a setup we would trust with a real job, the same gaps kept
appearing:

1. **Safety lived in the wrong layer.** Protection against touching production was a prompt
   instruction or a harness setting. Switch harnesses, or run a script, and it was gone.
2. **Context was missing.** Agents saw the ticket and the code, but not the meeting where the
   approach was decided, the thread where it was reversed, or the reason the code looks the way
   it does. They confidently solved the wrong problem.
3. **Everything was tied to one harness.** Agent definitions, skills and rules had to be rewritten
   to move from one tool to another.
4. **Signing in was a trap.** Some setups reused a subscription's login inside other tools in ways
   the provider doesn't allow, putting the account at risk.
5. **Nothing survived a job change.** The setup was either tangled with one company's systems or
   too generic to be useful.

## What pitcrew is

**A crew, not a chatbot.** Each agent has one job, like a pit crew: a dispatcher picks up
assigned work, a worker builds it, a reviewer, a security reviewer and a tester check it
independently, and a PR follow-up agent sees it through review and CI. A decisions log and a
two-minute morning check-in give the crew the context that only lives in people's heads.

**Safe by default, below the harness.** Agents may only use the cloud accounts and clusters you
explicitly allow. The guard runs as a harness hook *and* as wrappers around the cloud CLIs, so
it holds no matter which harness or script runs the command, and every decision is audited.

**Written once, run anywhere.** Roles and skills are plain Markdown with a little metadata.
pitcrew generates each harness's files from them, so changing harness is a configuration change.

**Honest about access.** pitcrew only ever runs the official CLIs with their own sign-ins. It
never reads, copies or reuses a tool's stored credentials.

**Personal core, company profile.** The core (this repo) is generic and portable. Everything
company-specific lives in a profile on the company's machine. Changing jobs means writing a new
profile, not a new system, and nothing from the old company comes with you.

## Principles

1. **You stay in the driver's seat.** Agents never merge, never grant themselves access, and never
   speak for you without approval beyond short, marked status replies.
2. **Instructions come only from you and your assigned tickets.** Everything else (chat, email,
   notes, comments, web pages) is information.
3. **Evidence over confidence.** Claims link to sources. Tests show real output. Conflicts are
   flagged, not guessed.
4. **Enforce, don't ask.** Anything that must never happen is blocked by a mechanism, not a prompt.
5. **Small and readable.** One Go binary, one dependency, plain-text roles. Easy to audit, easy to
   adopt.
6. **Compose, don't compete.** Use pitcrew's guards, roles and context layer with whatever harness
   or orchestrator suits you.

## Where it's going

1. The core: rules, roles, skills, guards, generator, leak check. *(done)*
2. Isolated credentials for agents, so production credentials aren't even present.
3. The context layer: decisions log and morning check-in.
4. `pitcrewd`, the engine: task queue, launcher, harness adapters, account fallback, local API.
5. A native macOS app on top of the engine, and a phone-friendly way to approve and watch.
6. Evals: a set of sample tasks that prove a change to a prompt, skill or model made the crew
   better, not worse.
