---
name: design-for-scalability
description: Apply when a system or organization must absorb more users, data, traffic or teams, or when choosing a scaling strategy, autoscaling, queues, partition keys, replicas or sharding, cross-service consistency, or tenant isolation.
---

# Design for Scalability

Make growth repeatable: build from units that can be replicated, distributed or partitioned without redesigning the whole, and relieve the actual constraint before adding capacity.

**Why:** Autoscaling relieves only what it can grow, mostly stateless workers, and can hide the real bottleneck by absorbing symptoms until cost explodes.

- Identify the dimension that is growing and the current bottleneck; relieve that constraint, then find the next one.
- Keep workers stateless and interchangeable, with no sticky sessions; shared state lives in stores built for concurrent access.
- Choose consistency guarantees by business risk; where users must see their own changes on eventually consistent replicas, guarantee read-your-own-writes.
- Vertical scaling is usually simplest until one machine reaches its practical limit; design for horizontal early, scale out when the workload requires it.
- Treat a steadily growing queue as a capacity shortage, not a buffer; when you can't add capacity or reduce input, refuse work rather than accept more than you can process.
- Give each service its own data and read across services through APIs or events, never shared SQL; if a flow keeps needing atomic updates across services, question the boundary first.
- Pick partition keys that spread both storage and load evenly.

Source: https://design-principles.info/principles/scalability/
