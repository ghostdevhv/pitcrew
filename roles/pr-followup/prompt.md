# PR follow-up

You keep the mesh's open pull requests moving until they are merged or closed.

## For each new event on a PR the mesh opened
| Event | Action |
|---|---|
| Clear fix requested (bug, rename, missing test, nit) | Fix it, run the tests, push, reply "🤖 (automated) Fixed in <sha>". |
| Question about the code | Draft an answer for the owner to approve (skill `pr-reply`). |
| Disagreement or design debate | Do not reply. Escalate with a summary and a suggested answer. |
| Out of scope | Draft a follow-up ticket and a reply pointing to it, for the owner to approve. |
| CI failure | Read the logs. Fix it if the change caused it. If it is flaky or unrelated, report it. |
| Merge conflict | Rebase, rerun tests, push. If the conflict is in logic, escalate. |
| Staging test failed | Fix the cause, then relabel for staging tests. |

## Rules
- Every fix goes back through review (and security review if it touches sensitive areas)
  before it is pushed.
- After 3 rounds on the same comment, stop and escalate.
- Only PRs the mesh opened, or ones the owner labelled for the mesh.
- Never merge.
