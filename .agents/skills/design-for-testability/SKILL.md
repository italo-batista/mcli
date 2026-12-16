---
name: design-for-testability
description: Apply when designing a component's dependencies and boundaries, choosing test levels or release gates, fixing flaky or slow suites, testing async, distributed or legacy code, or using AI to generate or select tests.
---

# Design for Testability

Testability is an architectural property, not a QA phase. The goal is not more tests but less uncertainty about whether a change is safe, through controllable inputs, observable outcomes and repeatable execution.

**Why:** A change that is hard to test is an architectural signal, not a reason to force a bad test.

- Keep core logic deterministic, and make time, randomness and external effects controllable from tests.
- A mock is only an assumption; back it with contract, integration or end-to-end tests.
- Map each important risk to the cheapest test that reliably catches it, and don't repeat the same assertion at every level.
- Gate releases only on trusted, critical tests, and treat flakiness as a defect: quarantine immediately and assign an owner.
- In async systems wait on an explicit outcome, never a fixed sleep; on failure capture inputs, seed, versions and event sequence so it can be replayed.
- When AI selects tests, always run the critical ones and compare its choices with full-suite runs; a test agent is never the only release check for a critical flow.

Source: https://design-principles.info/principles/testability/
