---
name: design-to-be-built
description: Apply when designing or reviewing a CI pipeline, build configuration, merge policy, artifact publishing and retention, build security or build performance, including CI used by AI agents.
---

# Design to Be Built

Every production change earns trust through one automated, reproducible path that ends in a single traceable, immutable artifact.

**Why:** Master is the shared integration point; when it breaks, it can block the path to production for everyone.

- Build once and promote the same artifact everywhere; supply environment configuration at deploy time, never rebuild per environment.
- Never let master be where a change is tested first; validate against current master, through a merge queue when several changes are ready at once, and when it breaks, fix or revert before other work.
- Keep gates few and explicit: block on missing evidence, leave advisory findings as warnings.
- Derive cache keys from all inputs; clearing the cache must only slow the build.
- Run fork builds without secrets, and in large organizations keep policy checkpoints outside team build files.
- Serve AI agents as build-platform users with scoped permissions, never a way around the trusted path; general agent code review stays advisory and off the critical path; deterministic standards block.

Source: https://design-principles.info/principles/ci/
