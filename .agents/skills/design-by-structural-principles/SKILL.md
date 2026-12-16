---
name: design-by-structural-principles
description: Apply when deciding where code belongs or which component owns a requirement, splitting or merging modules, designing a plugin or extension mechanism, or deciding where contracts live and where implementations are constructed.
---

# Design by Structural Principles

Good structure limits the impact of change. Things that change for different reasons evolve independently, and new behavior mostly ships as modules against contracts the core owns, rather than as edits to the core.

**Why:** A system can work perfectly today and still be poorly designed for tomorrow; the real test comes when something changes.

- Give each component one reason to change, tied to one group of stakeholders; split it when unrelated stakeholders' requests change it.
- Where variation is real, add extension points; at system scale, plugins on predefined extension points keep new behavior mostly in the new module.
- Each extension describes its own capabilities and requirements instead of forcing the framework to handle every special case.
- Extend by composing replaceable components rather than deepening class hierarchies; composition is often the more flexible of the two.
- Keep the framework generic (discovery, schema validation, policy enforcement) with a thin registry for wiring and no extension-specific logic in the center.
- The core defines the contracts it needs, in business terms rather than technology terms; details implement them, so source dependencies point toward the core.
- Assemble implementations in a composition root and inject them; never construct them inside business logic.

Source: https://design-principles.info/principles/structure/
