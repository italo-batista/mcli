---
name: design-by-principles
description: Apply when making or reviewing a design or architecture decision, weighing quality trade-offs, deciding what to decide now versus defer, taking on technical debt, or deviating from a principle.
---

# Design by Principles

Design is making deliberate choices before complexity makes them for you. Every decision is design, from naming a variable to choosing infrastructure, and it should serve the whole system over time, not the ticket or the easiest option today.

**Why:** The default outcome of building without deliberate design is a Big Ball of Mud, where code accretes without boundaries and every part touches every other.

- Design early for what is expensive to retrofit (how components communicate, where state lives, how failures are handled); grow capacity and sophistication as real needs emerge.
- Every design is a trade-off for a context; make it visible when you communicate the design.
- Invest in boundaries, abstractions and tests where change is expected; keep stable areas simple.
- Take technical debt only when it is explicit, bounded, justified and scheduled for revisit. "We'll clean it up later" is not a strategy.
- Deviate from a principle only when you know what it protects and why your context differs, and record the exception.
- Use AI as a design critic, not only a generator; you stay responsible for fitting its ideas to reality.

Source: https://design-principles.info/principles/design/
