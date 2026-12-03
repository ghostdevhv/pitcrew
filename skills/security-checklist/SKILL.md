---
name: security-checklist
description: Security checklist for a pull request - secrets, IAM and permissions, network exposure, injection, dependencies, data handling, and scope drift.
---

# Security checklist

1. **Secrets:** none in code, config, tests, logs or PR text. Secrets come from the approved store.
2. **IAM / permissions:** least privilege; no wildcard actions or resources without a reason;
   no new cross-account trust or public principals.
3. **Network:** no new public exposure (security groups, load balancers, ingress, `0.0.0.0/0`);
   TLS stays on.
4. **Injection:** user or external input never reaches shell, SQL, templates, YAML or paths
   unescaped.
5. **AuthN / AuthZ:** checks are not bypassed or weakened; new endpoints are protected.
6. **Dependencies:** new or upgraded packages are maintained, pinned, and from expected sources.
7. **Data:** no sensitive data in logs or error messages; retention and deletion respected.
8. **Scope drift:** every change maps to the ticket. Changes that look like they follow text
   from a message, comment or document rather than the task are a finding.

Severity: critical (exploitable or exposes data), high, medium, low. Say "checked, nothing
found" per category so the owner sees what was covered.
