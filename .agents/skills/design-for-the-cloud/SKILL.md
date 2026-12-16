---
name: design-for-the-cloud
description: Apply when choosing cloud service, compute, database, tenancy or region models, writing Infrastructure as Code, designing multi-tenant isolation, or controlling how production changes and network exposure happen.
---

# Design for the Cloud

Treat infrastructure as disposable, declarative code, and choose each model per part of the system rather than one model everywhere.

**Why:** The system that runs production is itself production; if the IaC pipeline is down, you cannot deploy, patch or recover.

- Default to the highest managed abstraction, and drop down only for a real constraint (compliance, custom kernel, sustained cost, specialized hardware).
- Make manual production changes impossible on the normal path.
- Declare the desired end state, not steps, and resolve module dependencies through discovery, never hardcoded IDs.
- Establish tenant identity at the entry point, propagate it immutably, and enforce isolation on every request, query and trust boundary.
- Applications consume only the production of in-house foundational infrastructure, never its dev or staging.
- Private by default, with no "temporarily open"; restart on a planned schedule to clear hidden state and prove recovery.

Source: https://design-principles.info/principles/cloud/
