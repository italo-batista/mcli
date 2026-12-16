---
name: design-for-simplicity
description: Apply when deciding whether a problem or requirement is worth solving, choosing technology or managed services, naming things, simplifying a live system, or when a simple change needs many parts, approvals or teams.
---

# Design for Simplicity

Accept the complexity the problem requires and remove the complexity the solution adds. Measure complexity by friction (teams per change, components touched, time to a safe change), not by code size alone.

**Why:** Complexity accumulates through requirements, dependencies and exceptions that each seem reasonable on their own.

- Validate the problem first, and challenge requirements whose complexity costs more than their value; they are design inputs, not fixed constraints.
- Don't simplify past usefulness: hiding essential details or failing the real problem is as bad as covering every possibility.
- Spend novelty only on what is unique to your system, and move complexity you need not own to someone who specializes in it.
- Standardize what does not need to differ, so attention stays on what does.
- If you cannot name it clearly, you do not understand it yet.
- Design teams so most work completes without cross-team coordination, and give every service, module and workflow one unmistakable owner.

Source: https://design-principles.info/principles/simplicity/
