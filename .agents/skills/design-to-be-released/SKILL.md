---
name: design-to-be-released
description: Apply when designing or reviewing deployment, release definitions, rollout strategy, promotion gates, rollback, configuration and secrets delivery, GitOps, or recovery after a bad deploy.
---

# Design to Be Released

A release is a versioned, resolved system state, not a sequence of steps. Define valid states and the rules for promoting between them, and move between them in a controlled, observable and reversible way.

**Why:** A change is not safe because its code looks correct or its tests pass; safety comes from preparing for failure with fast detection, limited impact and a tested recovery path.

- Release immutable artifacts referenced by digest, never floating tags or rebuilt binaries.
- Invest in strong tests before release sophistication; no release architecture saves a project with weak tests.
- Redesign irreversible transitions (schemas, destructive migrations, protocols) into coexisting, reversible steps, prepare then activate, and prove rollback with upgrade-downgrade tests.
- Don't make the release pipeline a courier for application secrets; workloads obtain their own through workload identity wherever possible.
- Judge service health, not deployment status, and roll back to known-good when safe instead of debugging forward.
- Keep Git for reviewable desired state; move frequently changing runtime data elsewhere and question automation that floods it with mechanical pull requests.

Source: https://design-principles.info/principles/cd/
