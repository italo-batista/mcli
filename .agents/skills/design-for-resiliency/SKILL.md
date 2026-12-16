---
name: design-for-resiliency
description: Apply when adding or reviewing timeouts, retries, circuit breakers, fallbacks, bulkheads, rate limits, backpressure, load shedding, health checks or restart behavior, planning chaos experiments, or running an incident review.
---

# Design for Resiliency

Failure is a normal operating condition. The goal is not to prevent every failure but to keep failures contained, recoverable and as invisible to users as possible, using the simplest mechanism that bounds each risk.

**Why:** Every mechanism adds complexity, state and edge cases, and redundancy, retries, hedging and failover all consume capacity when they activate; spend resilience where failure has the greatest business impact.

- Retry only transient failures, only idempotent operations, and only within the remaining deadline; fail deterministic errors immediately.
- Propagate the end-to-end deadline, not a static timeout; under degradation, skip work instead of waiting longer.
- Use one circuit breaker per endpoint, model or instance, never one shared across independent dependencies.
- When recovering from a failure, restart only when the process itself is unhealthy or can't guarantee its invariants, not to repair a down dependency; keep liveness checks shallow and local.
- Under overload, shed low-priority and already-expired requests first.
- Own recovery inside the service boundary and expose only the public failure contract (status codes, deadlines, backoff hints).

Source: https://design-principles.info/principles/resiliency/
