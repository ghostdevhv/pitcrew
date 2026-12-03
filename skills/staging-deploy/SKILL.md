---
name: staging-deploy
description: Deploy a change to an allowed staging or predeploy environment in an isolated temporary namespace or stack, under an environment lock, and always clean up.
---

# Staging deploy

1. **Lock:** take the lock for the target environment (one deploy per environment at a time).
   If it is held, wait or pick another allowed environment.
2. **Target:** only environments allowed by the profile. Pass the context or profile explicitly
   on every command (`--context`, `--profile`). Never rely on defaults.
3. **Isolate:** create a temporary namespace or stack named `pitcrew-<ticket>-<short-sha>` with a
   label `pitcrew/ttl=<timestamp +4h>` so stale resources can be found and removed.
4. **Deploy** the PR's build using the repo's normal deploy method.
5. **Verify:** smoke checks first, then end-to-end checks for the ticket's behaviour.
   Save commands and output.
6. **Clean up** everything you created, even when tests fail. Confirm it is gone.
7. **Release the lock.**

If a guard blocks a command, stop. Do not change flags or tools to get around it; escalate.
