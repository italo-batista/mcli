---
name: design-by-ai
description: Apply when building or productionizing an LLM agent, exposing capabilities to agents, generating code or tests with AI, or deciding what keeps AI-generated code under control.
---

# Design by AI

The surface changes, the engineering foundations remain. Build reliability around the model, not inside it, and make intent (specs, contracts, schemas, policies) the source of truth rather than the generated code.

**Why:** Agents now produce code faster than humans can read it, so human review of every line can no longer be the foundation of quality.

- Fix broken foundations before adding AI, and use AI to repair them.
- When generated code becomes too complex, inconsistent or hard to maintain, consider refining the spec and regenerating it rather than patching endlessly.
- Promote an agent to domain expert only on evidence at volume, and give every expert a named human owner.
- Services contain only business logic; where platform use is mandatory, specialized compliance agents may block merges that duplicate a platform capability or sit at the wrong architectural level.
- Expose business capabilities through APIs and protocols such as MCP; UI becomes something the agent renders when needed.

Source: https://design-principles.info/principles/ai/
