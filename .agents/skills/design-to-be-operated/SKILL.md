---
name: design-to-be-operated
description: Apply when defining SLIs, SLOs or error budgets, deciding what pages on-call, writing runbooks, designing production access or Day 2 operations, debugging production, responding to an incident, or giving AI agents operational roles.
---

# Design to Be Operated

Design the system to be run, changed, debugged and recovered sustainably, with reliability defined from the outside in, by what users experience.

**Why:** The reliability target defines what users need; the operating policy defines how much risk to take at that moment, so the error-budget policy is agreed before it is needed.

- Set the SLO as the lowest target users find acceptable, from evidence, and remember that mandatory serial dependencies without a fallback multiply availability.
- Page only when immediate human action prevents meaningful impact, and treat repeated pages as design debt to fix at the cause.
- Expose migrations, rotations, failovers and repairs as defined operations behind scoped interfaces, with required authority matched to blast radius.
- Declare incidents on suspicion and stand down cheaply; stabilize first, diagnose second.
- Restore backups regularly, verifying integrity and recovery time against RTO.
- AI agents mitigate only through bounded, pre-authorized, observable, recoverable operations, and take destructive actions only through approved workflows, with authority enforced outside the model.

Source: https://design-principles.info/principles/operability/
